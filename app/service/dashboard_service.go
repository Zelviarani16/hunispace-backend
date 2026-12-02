package service

import (
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"hunispace/app/repository"
	"hunispace/helper"
)

type DashboardService struct {
	pool      *pgxpool.Pool
	dashboard repository.DashboardRepository
}

func NewDashboardService(pool *pgxpool.Pool, dashboard repository.DashboardRepository) *DashboardService {
	return &DashboardService{pool: pool, dashboard: dashboard}
}

// Summary: GET /api/v1/dashboard/summary (owner).
//
// @Summary      Ringkasan untuk owner
// @Description  Jumlah kamar per status, kontrak aktif, tagihan, pendapatan bulan ini, dan tiket belum selesai.
// @Tags         dashboard
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Success      200 {object} model.WebResponse{data=model.DashboardSummary}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /dashboard/summary [get]
func (s *DashboardService) Summary(c *fiber.Ctx) error {
	summary, err := s.dashboard.Summary(c.UserContext(), s.pool)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "ringkasan berhasil diambil", summary)
}
