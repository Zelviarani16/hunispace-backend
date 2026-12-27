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

type MaintenanceService struct {
	pool    *pgxpool.Pool
	leases  repository.LeaseRepository
	tickets repository.MaintenanceRepository
}

func NewMaintenanceService(
	pool *pgxpool.Pool,
	leases repository.LeaseRepository,
	tickets repository.MaintenanceRepository,
) *MaintenanceService {
	return &MaintenanceService{pool: pool, leases: leases, tickets: tickets}
}

// Create: POST /api/v1/tickets (tenant). Kamar diambil dari kontrak aktif
// penghuni, bukan dari body, sehingga tidak dapat melapor atas kamar orang lain.
//
// @Summary      Membuat tiket keluhan (tenant)
// @Description  Kamar diambil dari kontrak aktif penghuni.
// @Tags         tickets
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.TicketCreateRequest true "Data keluhan"
// @Success      201 {object} model.WebResponse{data=model.Ticket}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      409 {object} model.ErrorResponse "NO_ACTIVE_LEASE: penghuni tidak punya kontrak aktif"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /tickets [post]
func (s *MaintenanceService) Create(c *fiber.Ctx) error {
	var req model.TicketCreateRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateTicketCreate(&req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	ctx := c.UserContext()
	auth := helper.CurrentUser(c)

	lease, err := s.leases.FindActiveByTenant(ctx, s.pool, auth.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.Conflict("NO_ACTIVE_LEASE", "anda tidak memiliki kontrak sewa aktif")
		}
		return helper.Internal(err)
	}

	ticket, err := s.tickets.Create(ctx, s.pool, model.Ticket{
		TenantID:    auth.UserID,
		RoomID:      lease.RoomID,
		Title:       strings.TrimSpace(req.Title),
		Description: strings.TrimSpace(req.Description),
		Priority:    req.Priority,
	})
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Created(c, "keluhan berhasil dicatat", ticket)
}

// Mine: GET /api/v1/tickets/mine (tenant)
//
// @Summary      Tiket milik sendiri (tenant)
// @Tags         tickets
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Success      200 {object} model.WebResponse{data=[]model.Ticket}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /tickets/mine [get]
func (s *MaintenanceService) Mine(c *fiber.Ctx) error {
	auth := helper.CurrentUser(c)
	tickets, err := s.tickets.FindByTenant(c.UserContext(), s.pool, auth.UserID)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "keluhan saya berhasil diambil", tickets)
}

// List: GET /api/v1/tickets?status=open (owner)
//
// @Summary      Semua tiket (owner)
// @Tags         tickets
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        status query string false "Filter: open, in_progress, resolved"
// @Param        page query int false "Halaman, mulai dari 1" default(1)
// @Param        per_page query int false "Jumlah per halaman (1-100)" default(20)
// @Success      200 {object} model.WebResponse{data=[]model.Ticket}
// @Failure      400 {object} model.ErrorResponse "Parameter page, per_page, atau status tidak valid"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /tickets [get]
func (s *MaintenanceService) List(c *fiber.Ctx) error {
	status := c.Query("status")
	if status != "" && !validTicketStatus(status) {
		return helper.BadRequest("status harus open, in_progress, atau resolved")
	}
	page, err := helper.ParsePage(c)
	if err != nil {
		return err
	}
	tickets, err := s.tickets.FindAll(c.UserContext(), s.pool, status)
	if err != nil {
		return helper.Internal(err)
	}
	items, meta := model.Paginate(tickets, page)
	return helper.SuccessPaged(c, fiber.StatusOK, "daftar keluhan berhasil diambil", items, meta)
}

// UpdateStatus: PATCH /api/v1/tickets/:id/status (owner).
//
// Optimistic locking: klien mengirim version yang terakhir ia baca. Bila
// pengelola lain sudah mengubah tiket itu, version di database lebih baru,
// update tidak mengenai baris mana pun, dan klien menerima 409.
//
// @Summary      Mengubah status tiket (owner)
// @Description  Wajib menyertakan version terakhir (optimistic locking).
// @Tags         tickets
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.TicketStatusRequest true "Status baru dan version"
// @Param        id path int true "ID tiket"
// @Success      200 {object} model.WebResponse{data=model.Ticket}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "VERSION_CONFLICT: version sudah usang"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /tickets/{id}/status [patch]
func (s *MaintenanceService) UpdateStatus(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	var req model.TicketStatusRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateTicketStatus(req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	ctx := c.UserContext()
	ticket, err := s.tickets.UpdateStatus(ctx, s.pool, id, req.Status, req.Version)
	if err != nil {
		if !errors.Is(err, repository.ErrNotFound) {
			return helper.Internal(err)
		}
		if _, findErr := s.tickets.FindByID(ctx, s.pool, id); findErr != nil {
			return lookupError(findErr, "tiket")
		}
		return helper.Conflict("VERSION_CONFLICT",
			"tiket sudah diubah pihak lain; muat ulang tiket lalu coba lagi")
	}
	return helper.Success(c, fiber.StatusOK, "status tiket berhasil diperbarui", ticket)
}

// Get: GET /api/v1/tickets/:id. Owner melihat semua; tenant hanya tiket miliknya.
//
// @Summary      Detail tiket
// @Description  Owner melihat semua; tenant hanya miliknya, milik orang lain dijawab 404.
// @Tags         tickets
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID tiket"
// @Success      200 {object} model.WebResponse{data=model.Ticket}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Router       /tickets/{id} [get]
func (s *MaintenanceService) Get(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	ticket, err := s.tickets.FindByID(c.UserContext(), s.pool, id)
	if err != nil {
		return lookupError(err, "tiket")
	}
	auth := helper.CurrentUser(c)
	if auth.Role != model.RoleOwner && ticket.TenantID != auth.UserID {
		return helper.NotFound("tiket tidak ditemukan")
	}
	return helper.Success(c, fiber.StatusOK, "tiket berhasil diambil", ticket)
}
