package route

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"hunispace/app/repository"
	"hunispace/helper"
	"github.com/redis/go-redis/v9"
)

type Deps struct {
	Pool *pgxpool.Pool
	Tx   *repository.TxManager
	Redis      *redis.Client           
	LoginLimit func(*fiber.Ctx) error  


	Auth   func(*fiber.Ctx) error
	Owner  func(*fiber.Ctx) error
	Tenant func(*fiber.Ctx) error

	JWT *helper.JWTManager
}

type registrar func(api fiber.Router, d Deps)

var registrars []registrar

func register(r registrar) {
	registrars = append(registrars, r)
}

func Setup(app *fiber.App, d Deps) {
	if d.LoginLimit == nil {
		d.LoginLimit = func(c *fiber.Ctx) error { return c.Next() }
	}

	app.Get("/health", func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()
		if err := d.Pool.Ping(ctx); err != nil {
			return helper.NewError(fiber.StatusServiceUnavailable,
				helper.CodeServiceUnavailable, "database tidak dapat dihubungi")
		}
		redisStatus := "disabled"
		if d.Redis != nil {
			if err := d.Redis.Ping(ctx).Err(); err != nil {
				redisStatus = "down"
			} else {
				redisStatus = "ok"
			}
		}
		return helper.Success(c, fiber.StatusOK, "HuniSpace berjalan",
			fiber.Map{"database": "ok", "redis": redisStatus})
	})

	SetupSwagger(app)
	SetupUploads(app)

	api := app.Group("/api/v1")
	for _, r := range registrars {
		r(api, d)
	}
}
