package orchestrator

import (
	"context"
	"database/sql"
	"fmt"

	"go-redis-cinema/config"

	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
)

type CinemaOrchestrator struct {
	db  *sql.DB
	rdb *redis.Client
}

// New connects to Postgres and Redis, initializes the schema and returns the orchestrator.
func New(ctx context.Context, cfg config.Config) (*CinemaOrchestrator, error) {
	db, err := sql.Open("postgres", cfg.PostgresDSN())
	if err != nil {
		return nil, fmt.Errorf("open postgres: %w", err)
	}

	rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
	if err := rdb.Ping(ctx).Err(); err != nil {
		db.Close()
		return nil, fmt.Errorf("connect redis: %w", err)
	}

	o := &CinemaOrchestrator{db: db, rdb: rdb}
	if err := o.initDatabase(ctx); err != nil {
		o.Close()
		return nil, fmt.Errorf("init database: %w", err)
	}

	fmt.Println("Successful connect to Postgres and Redis!")
	return o, nil
}

func (o *CinemaOrchestrator) Close() {
	o.rdb.Close()
	o.db.Close()
}

func (o *CinemaOrchestrator) initDatabase(ctx context.Context) error {
	query := `
		CREATE TABLE IF NOT EXISTS movies (
			id SERIAL PRIMARY KEY,
			title VARCHAR(100),
			views BIGINT DEFAULT 0
		);
		INSERT INTO movies (id, title, views) VALUES
			(1, 'Avengers: Endgame', 1000),
			(2, 'Interstellar', 850)
		ON CONFLICT (id) DO NOTHING;`
	_, err := o.db.ExecContext(ctx, query)
	return err
}
