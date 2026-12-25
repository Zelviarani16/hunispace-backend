package middleware

import (
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/redis/go-redis/v9"

	"hunispace/helper"
)

func RateLimit(rdb *redis.Client, name string, limit int, window time.Duration) fiber.Handler {
	if rdb == nil {
		return func(c *fiber.Ctx) error { return c.Next() }
	}
	return func(c *fiber.Ctx) error {
		ctx := c.UserContext()
		key := fmt.Sprintf("rl:%s:%s", name, c.IP())

		pipe := rdb.TxPipeline()
		incr := pipe.Incr(ctx, key)
		pipe.ExpireNX(ctx, key, window)
		if _, err := pipe.Exec(ctx); err != nil {
			log.Printf("redis: rate limit %s: %v", key, err)
			return c.Next()
		}

		count := int(incr.Val())
		remaining := limit - count
		if remaining < 0 {
			remaining = 0
		}
		c.Set("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Set("X-RateLimit-Remaining", strconv.Itoa(remaining))

		if count > limit {
			retry := int(window.Seconds())
			if ttl, err := rdb.TTL(ctx, key).Result(); err == nil && ttl > 0 {
				retry = int(ttl.Seconds())
			}
			c.Set("Retry-After", strconv.Itoa(retry))
			return helper.NewError(fiber.StatusTooManyRequests, "TOO_MANY_REQUESTS",
				"terlalu banyak percobaan, coba lagi beberapa saat lagi")
		}
		return c.Next()
	}
}