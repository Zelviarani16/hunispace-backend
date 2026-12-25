package cache

import (
	"context"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func TryLock(ctx context.Context, rdb *redis.Client, key string, ttl time.Duration) bool {
	if rdb == nil {
		return true
	}
	ok, err := rdb.SetNX(ctx, key, time.Now().Format(time.RFC3339), ttl).Result()
	if err != nil {
		log.Printf("redis: lock %s: %v (pekerjaan tetap dijalankan)", key, err)
		return true
	}
	return ok
}