package cache

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/redis/go-redis/v9"
)

func New(ctx context.Context, addr, password string, db int) *redis.Client {
	if addr == "" {
		log.Println("redis: REDIS_ADDR kosong, cache dan rate limit dimatikan")
		return nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  time.Second,
		ReadTimeout:  500 * time.Millisecond,
		WriteTimeout: 500 * time.Millisecond,
	})
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		log.Printf("redis: tidak terjangkau (%v), cache dan rate limit dimatikan", err)
		_ = rdb.Close()
		return nil
	}
	log.Printf("redis: terhubung ke %s", addr)
	return rdb
}

func GetOrLoad[T any](ctx context.Context, rdb *redis.Client, key string, ttl time.Duration, load func() (T, error)) (T, error) {
	if rdb != nil {
		raw, err := rdb.Get(ctx, key).Bytes()
		switch {
		case err == nil:
			var cached T
			if json.Unmarshal(raw, &cached) == nil {
				return cached, nil
			}
		case !errors.Is(err, redis.Nil):
			log.Printf("redis: get %s: %v", key, err)
		}
	}

	value, err := load()
	if err != nil {
		var zero T
		return zero, err
	}

	if rdb != nil {
		if raw, err := json.Marshal(value); err == nil {
			if err := rdb.Set(ctx, key, raw, ttl).Err(); err != nil {
				log.Printf("redis: set %s: %v", key, err)
			}
		}
	}
	return value, nil
}