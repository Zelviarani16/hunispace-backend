package route

import (
	"os"
	"time"

	"github.com/gofiber/fiber/v2"

	"hunispace/app/service"
	"hunispace/config"
	"hunispace/middleware"
)

// uploadDir adl folder penyimpanan berkas unggahan (UPLOAD_DIR)
func uploadDir() string {
	return config.GetEnv("UPLOAD_DIR", "./uploads")
}

func init() {
	register(func(api fiber.Router, d Deps) {
		svc := service.NewUploadService(uploadDir())

		uploads := api.Group("/uploads", d.Auth)
		// Maksimal 30 unggahan per jam per IP (bila Redis aktif).
		uploads.Post("/proofs", d.Tenant, middleware.RateLimit(d.Redis, "upload", 30, time.Hour), svc.Proof)
	})
}

// SetupUploads menyajikan berkas unggahan di /uploads/proofs/<nama>
// Nama berkas acak 128-bit, jadi tautan tidak dapat ditebak.
func SetupUploads(app *fiber.App) {
	root := uploadDir() + "/proofs"
	_ = os.MkdirAll(root, 0o750)

	app.Use("/uploads", func(c *fiber.Ctx) error {
		c.Set("X-Content-Type-Options", "nosniff")
		return c.Next()
	})
	app.Static("/uploads/proofs", root, fiber.Static{Browse: false, MaxAge: 3600})
}