package orchestrator

import (
	"context"

	"github.com/redis/go-redis/v9"
)

const trendingKey = "trending_movies"

// GetTrendingMovies returns the top 5 movies from the Sorted Set leaderboard.
func (o *CinemaOrchestrator) GetTrendingMovies(ctx context.Context) ([]redis.Z, error) {
	return o.rdb.ZRevRangeWithScores(ctx, trendingKey, 0, 4).Result()
}
