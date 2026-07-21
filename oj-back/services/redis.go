package services

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

var RedisClient *redis.Client

// InitRedis connects to the Redis instance and pings it to verify the connection.
func InitRedis(addr string) error {
	var opt *redis.Options
	var err error

	if len(addr) > 8 && (addr[:8] == "redis://" || addr[:9] == "rediss://") {
		opt, err = redis.ParseURL(addr)
		if err != nil {
			return fmt.Errorf("failed to parse Redis URL: %w", err)
		}
	} else {
		opt = &redis.Options{
			Addr:     addr,
			Password: "",
			DB:       0,
		}
	}

	opt.DialTimeout = 5 * time.Second
	opt.ReadTimeout = 3 * time.Second
	opt.WriteTimeout = 3 * time.Second

	rdb := redis.NewClient(opt)

	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := rdb.Ping(ctx).Err(); err != nil {
		return fmt.Errorf("failed to ping Redis at %s: %w", addr, err)
	}

	RedisClient = rdb
	slog.Info("Successfully connected to Redis", "addr", addr)
	return nil
}
