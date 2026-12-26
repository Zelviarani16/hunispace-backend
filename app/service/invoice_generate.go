package service

import (
	"context"
	"time"

	"github.com/gofiber/fiber/v2"

	"hunispace/app/model"
	"hunispace/config"
	"hunispace/helper"
)

func (s *InvoiceService) GenerateMonthly(ctx context.Context, month time.Time, dueDay int) (int64, error) {
	if dueDay < 1 || dueDay > 28 {
		dueDay = 10
	}
	start := time.Date(month.Year(), month.Month(), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	due := start.AddDate(0, 0, dueDay-1)
	return s.invoices.GenerateForPeriod(ctx, s.pool, start.Format("2006-01"), start, end, due)
}

// RunMarkOverdue dipakai scheduler (handler HTTP MarkOverdue tetap ada).
func (s *InvoiceService) RunMarkOverdue(ctx context.Context) (int64, error) {
	return s.invoices.MarkOverdue(ctx, s.pool)
}

// Generate: POST /api/v1/invoices/generate (owner).
//
// @Summary      Menerbitkan tagihan bulanan otomatis (owner)
// @Description  Membuat tagihan untuk semua kontrak aktif pada satu periode (nilai = harga kamar). Body boleh kosong (bulan ini). Aman dipanggil berulang: tagihan yang sudah ada dilewati.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.InvoiceGenerateRequest false "Periode (opsional)"
// @Success      200 {object} model.WebResponse{data=model.GenerateResult}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /invoices/generate [post]
func (s *InvoiceService) Generate(c *fiber.Ctx) error {
	var req model.InvoiceGenerateRequest
	if len(c.Body()) > 0 {
		if err := helper.ParseBody(c, &req); err != nil {
			return err
		}
	}
	month := time.Now()
	if req.BillingPeriod != "" {
		parsed, err := time.Parse("2006-01", req.BillingPeriod)
		if err != nil {
			return helper.Validation(map[string]string{"billing_period": "format harus YYYY-MM, mis. 2026-12"})
		}
		month = parsed
	}
	n, err := s.GenerateMonthly(c.UserContext(), month, config.GetEnvInt("BILLING_DUE_DAY", 10))
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "penerbitan tagihan selesai", model.GenerateResult{Created: n})
}