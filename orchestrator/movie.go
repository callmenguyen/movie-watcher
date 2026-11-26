package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"
)

type Movie struct {
	ID    int    `json:"id"`
	Title string `json:"title"`
	Views int64  `json:"views"`
}

// GetMovies uses Read-Aside caching: Redis first, Postgres on miss.
func (o *CinemaOrchestrator) GetMovies(ctx context.Context) ([]Movie, error) {
	cacheKey := "movies:all"

	// 1. Check Redis
	val, err := o.rdb.Get(ctx, cacheKey).Result()
	if err == nil {
		fmt.Println("[CACHE HIT] Got data from Redis!")
		var movies []Movie
		if err := json.Unmarshal([]byte(val), &movies); err == nil {
			return movies, nil
		}
	}

	// 2. Cache miss -> Query PostgreSQL
	fmt.Println("[CACHE MISS] Querying PostgreSQL...")
	rows, err := o.db.QueryContext(ctx, "SELECT id, title, views FROM movies ORDER BY views DESC")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var movies []Movie
	for rows.Next() {
		var m Movie
		if err := rows.Scan(&m.ID, &m.Title, &m.Views); err != nil {
			return nil, err
		}
		movies = append(movies, m)
	}

	// 3. Save to Redis with TTL = 60s
	data, _ := json.Marshal(movies)
	o.rdb.Set(ctx, cacheKey, data, 60*time.Second)

	return movies, nil
}

// IncrementMovieViews atomically increments views (HINCRBY) and updates the
// trending leaderboard (ZINCRBY) in a single pipeline round-trip.
func (o *CinemaOrchestrator) IncrementMovieViews(ctx context.Context, movieID int) (int64, error) {
	hashKey := fmt.Sprintf("movie:%d", movieID)

	var incr *redis.IntCmd
	_, err := o.rdb.Pipelined(ctx, func(pipe redis.Pipeliner) error {
		incr = pipe.HIncrBy(ctx, hashKey, "views", 1)
		pipe.ZIncrBy(ctx, trendingKey, 1, fmt.Sprintf("Movie_%d", movieID))
		return nil
	})
	if err != nil {
		return 0, err
	}

	newViews := incr.Val()
	fmt.Printf("[ATOMIC INCR] Movie %d Views = %d\n", movieID, newViews)
	return newViews, nil
}
