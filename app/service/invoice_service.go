package service

import (
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"hunispace/app/model"
	"hunispace/app/repository"
	"hunispace/helper"
)

type InvoiceService struct {
	pool     *pgxpool.Pool
	leases   repository.LeaseRepository
	invoices repository.InvoiceRepository
}

func NewInvoiceService(
	pool *pgxpool.Pool,
	leases repository.LeaseRepository,
	invoices repository.InvoiceRepository,
) *InvoiceService {
	return &InvoiceService{pool: pool, leases: leases, invoices: invoices}
}

// Create: POST /api/v1/invoices (owner). Tagihan ganda untuk periode yang
// sama ditolak oleh UNIQUE (lease_id, billing_period) di database.
//
// @Summary      Menerbitkan tagihan (owner)
// @Description  Satu tagihan per kontrak per periode (YYYY-MM). Status awal unpaid.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.InvoiceCreateRequest true "Data tagihan"
// @Success      201 {object} model.WebResponse{data=model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "LEASE_NOT_ACTIVE atau INVOICE_ALREADY_EXISTS"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /invoices [post]
func (s *InvoiceService) Create(c *fiber.Ctx) error {
	var req model.InvoiceCreateRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	due, fields := ValidateInvoiceRequest(req)
	if len(fields) > 0 {
		return helper.Validation(fields)
	}

	ctx := c.UserContext()
	lease, err := s.leases.FindByID(ctx, s.pool, req.LeaseID)
	if err != nil {
		return lookupError(err, "kontrak")
	}
	if lease.Status != model.LeaseActive {
		return helper.Conflict("LEASE_NOT_ACTIVE", "tagihan hanya dapat dibuat untuk kontrak aktif")
	}

	suffix, err := helper.RandomHex(3)
	if err != nil {
		return helper.Internal(err)
	}

	invoice, err := s.invoices.Create(ctx, s.pool, model.Invoice{
		LeaseID:       req.LeaseID,
		InvoiceNumber: BuildInvoiceNumber(req.BillingPeriod, req.LeaseID, suffix),
		BillingPeriod: req.BillingPeriod,
		Amount:        req.Amount,
		DueDate:       due,
	})
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return helper.Conflict("INVOICE_ALREADY_EXISTS", "tagihan untuk periode ini sudah ada")
		}
		return helper.Internal(err)
	}
	return helper.Created(c, "tagihan berhasil dibuat", invoice)
}

// List: GET /api/v1/invoices?status=unpaid (owner)
//
// @Summary      Semua tagihan (owner)
// @Description  Jatuh tempo terbaru lebih dulu.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        status query string false "Filter: unpaid, pending_verification, paid, overdue"
// @Param        page query int false "Halaman, mulai dari 1" default(1)
// @Param        per_page query int false "Jumlah per halaman (1-100)" default(20)
// @Success      200 {object} model.WebResponse{data=[]model.Invoice}
// @Failure      400 {object} model.ErrorResponse "Parameter page, per_page, atau status tidak valid"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /invoices [get]
func (s *InvoiceService) List(c *fiber.Ctx) error {
	status := c.Query("status")
	switch status {
	case "", model.InvoiceUnpaid, model.InvoicePendingVerification, model.InvoicePaid, model.InvoiceOverdue:
	default:
		return helper.BadRequest("status harus unpaid, pending_verification, paid, atau overdue")
	}
	page, err := helper.ParsePage(c)
	if err != nil {
		return err
	}
	invoices, total, err := s.invoices.FindPage(c.UserContext(), s.pool, status, page.PerPage, page.Offset())
	if err != nil {
		return helper.Internal(err)
	}
	if invoices == nil {
		invoices = []model.Invoice{}
	}
	return helper.SuccessPaged(c, fiber.StatusOK, "daftar tagihan berhasil diambil", 
	    invoices, model.NewPageMeta(page, total))
}

// Mine: GET /api/v1/invoices/mine (tenant)
//
// @Summary      Tagihan milik sendiri (tenant)
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200 {object} model.WebResponse{data=[]model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /invoices/mine [get]
func (s *InvoiceService) Mine(c *fiber.Ctx) error {
	auth := helper.CurrentUser(c)
	invoices, err := s.invoices.FindByTenant(c.UserContext(), s.pool, auth.UserID)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "tagihan saya berhasil diambil", invoices)
}

// Pay: POST /api/v1/invoices/:id/pay (tenant). Penghuni mengonfirmasi
// pembayaran; status menjadi pending_verification.
//
// Pemeriksaan status dan perubahannya terjadi dalam satu UPDATE bersyarat,
// jadi double-submit (klik dua kali) hanya berhasil sekali.
//
// @Summary      Konfirmasi pembayaran (tenant)
// @Description  Tagihan unpaid atau overdue menjadi pending_verification.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.InvoicePayRequest true "Metode dan bukti pembayaran"
// @Param        id path int true "ID tagihan"
// @Success      200 {object} model.WebResponse{data=model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "INVOICE_NOT_PAYABLE: tagihan tidak dapat dibayar"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /invoices/{id}/pay [post]
func (s *InvoiceService) Pay(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	var req model.InvoicePayRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateInvoicePay(req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	auth := helper.CurrentUser(c)
	ok, err := s.invoices.MarkPendingVerification(
		c.UserContext(), s.pool, id, auth.UserID,
		strings.TrimSpace(req.PaymentMethod), strings.TrimSpace(req.ProofURL))
	if err != nil {
		return helper.Internal(err)
	}
	if !ok {
		return helper.Conflict("INVOICE_NOT_PAYABLE",
			"tagihan tidak ditemukan, bukan milik anda, atau sudah dibayar / menunggu verifikasi")
	}

	invoice, err := s.invoices.FindByID(c.UserContext(), s.pool, id)
	if err != nil {
		return lookupError(err, "tagihan")
	}
	return helper.Success(c, fiber.StatusOK, "konfirmasi pembayaran diterima, menunggu verifikasi owner", invoice)
}

// Verify: POST /api/v1/invoices/:id/verify (owner). pending_verification -> paid.
//
// @Summary      Verifikasi pembayaran (owner)
// @Description  pending_verification menjadi paid.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID tagihan"
// @Success      200 {object} model.WebResponse{data=model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "INVOICE_NOT_PENDING: tagihan tidak menunggu verifikasi"
// @Router       /invoices/{id}/verify [post]
func (s *InvoiceService) Verify(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()

	ok, err := s.invoices.MarkPaid(ctx, s.pool, id)
	if err != nil {
		return helper.Internal(err)
	}
	if !ok {
		return helper.Conflict("INVOICE_NOT_PENDING", "tagihan tidak ditemukan atau tidak sedang menunggu verifikasi")
	}

	invoice, err := s.invoices.FindByID(ctx, s.pool, id)
	if err != nil {
		return lookupError(err, "tagihan")
	}
	return helper.Success(c, fiber.StatusOK, "pembayaran terverifikasi", invoice)
}

// Get: GET /api/v1/invoices/:id. Owner boleh melihat semua; tenant hanya
// tagihan dari kontraknya sendiri.
//
// @Summary      Detail tagihan
// @Description  Owner melihat semua; tenant hanya miliknya, milik orang lain dijawab 404.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID tagihan"
// @Success      200 {object} model.WebResponse{data=model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Router       /invoices/{id} [get]
func (s *InvoiceService) Get(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()
	invoice, err := s.invoices.FindByID(ctx, s.pool, id)
	if err != nil {
		return lookupError(err, "tagihan")
	}
	auth := helper.CurrentUser(c)
	if auth.Role != model.RoleOwner {
		lease, err := s.leases.FindByID(ctx, s.pool, invoice.LeaseID)
		if err != nil {
			return lookupError(err, "kontrak")
		}
		if lease.TenantID != auth.UserID {
			// 404, bukan 403, agar keberadaan tagihan milik orang lain tidak terbocor.
			return helper.NotFound("tagihan tidak ditemukan")
		}
	}
	return helper.Success(c, fiber.StatusOK, "tagihan berhasil diambil", invoice)
}

// Reject: POST /api/v1/invoices/:id/reject (owner). pending_verification -> unpaid
// dengan alasan; penghuni dapat mengirim bukti yang baru.
//
// @Summary      Menolak bukti bayar (owner)
// @Description  Alasan wajib. Tagihan kembali unpaid dan alasan disimpan di rejection_note.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.InvoiceRejectRequest true "Alasan penolakan"
// @Param        id path int true "ID tagihan"
// @Success      200 {object} model.WebResponse{data=model.Invoice}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "INVOICE_NOT_PENDING: tagihan tidak menunggu verifikasi"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /invoices/{id}/reject [post]
func (s *InvoiceService) Reject(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	var req model.InvoiceRejectRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateInvoiceReject(req); len(fields) > 0 {
		return helper.Validation(fields)
	}
	ctx := c.UserContext()
	ok, err := s.invoices.Reject(ctx, s.pool, id, strings.TrimSpace(req.Note))
	if err != nil {
		return helper.Internal(err)
	}
	if !ok {
		return helper.Conflict("INVOICE_NOT_PENDING", "tagihan tidak ditemukan atau tidak sedang menunggu verifikasi")
	}
	invoice, err := s.invoices.FindByID(ctx, s.pool, id)
	if err != nil {
		return lookupError(err, "tagihan")
	}
	return helper.Success(c, fiber.StatusOK, "bukti pembayaran ditolak", invoice)
}

// MarkOverdue: POST /api/v1/invoices/mark-overdue (owner). Menandai semua
// tagihan unpaid yang lewat jatuh tempo; aman dipanggil berulang.
//
// @Summary      Menandai tagihan lewat jatuh tempo (owner)
// @Description  Semua tagihan unpaid dengan due_date lampau menjadi overdue. Aman dipanggil berulang.
// @Tags         invoices
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Success      200 {object} model.WebResponse{data=model.OverdueResult}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /invoices/mark-overdue [post]
func (s *InvoiceService) MarkOverdue(c *fiber.Ctx) error {
	n, err := s.invoices.MarkOverdue(c.UserContext(), s.pool)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "tagihan jatuh tempo diperbarui", model.OverdueResult{Updated: n})
}
