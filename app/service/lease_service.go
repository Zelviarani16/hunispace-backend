package service

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"hunispace/app/model"
	"hunispace/app/repository"
	"hunispace/helper"
)

// LeaseService menangani kontrak sewa, termasuk pencegahan double booking kamar.
type LeaseService struct {
	pool   *pgxpool.Pool
	tx     *repository.TxManager
	users  repository.UserRepository
	rooms  repository.RoomRepository
	leases repository.LeaseRepository
}

func NewLeaseService(
	pool *pgxpool.Pool,
	tx *repository.TxManager,
	users repository.UserRepository,
	rooms repository.RoomRepository,
	leases repository.LeaseRepository,
) *LeaseService {
	return &LeaseService{pool: pool, tx: tx, users: users, rooms: rooms, leases: leases}
}

// Create: POST /api/v1/leases (owner).
//
// Pencegahan double booking, tiga lapis:
//  1. SELECT ... FOR UPDATE pada baris kamar: request kedua menunggu sampai
//     request pertama selesai, lalu membaca status terbaru (occupied).
//  2. Pemeriksaan status 'available' di kode.
//  3. Indeks unik parsial leases_one_active_per_room di database.
//
// @Summary      Membuat kontrak sewa (owner)
// @Description  Dalam satu transaksi: kontrak dibuat dan kamar menjadi occupied.
// @Tags         leases
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.LeaseCreateRequest true "Data kontrak"
// @Success      201 {object} model.WebResponse{data=model.Lease}
// @Failure      400 {object} model.ErrorResponse "Pengguna bukan tenant"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "ROOM_NOT_AVAILABLE: kamar tidak tersedia"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /leases [post]
func (s *LeaseService) Create(c *fiber.Ctx) error {
	var req model.LeaseCreateRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	start, end, fields := ValidateLeaseRequest(req)
	if len(fields) > 0 {
		return helper.Validation(fields)
	}

	ctx := c.UserContext()

	tenant, err := s.users.FindByID(ctx, s.pool, req.TenantID)
	if err != nil {
		return lookupError(err, "penghuni")
	}
	if tenant.Role != model.RoleTenant {
		return helper.BadRequest("kontrak hanya dapat dibuat untuk akun berperan tenant")
	}

	var lease model.Lease
	err = s.tx.WithTx(ctx, func(tx repository.DBTX) error {
		room, err := s.rooms.FindByIDForUpdate(ctx, tx, req.RoomID)
		if err != nil {
			return lookupError(err, "kamar")
		}
		if room.Status != model.RoomAvailable {
			return helper.Conflict("ROOM_NOT_AVAILABLE", "kamar tidak tersedia (status: "+room.Status+")")
		}

		lease, err = s.leases.Create(ctx, tx, model.Lease{
			TenantID: req.TenantID, RoomID: req.RoomID, StartDate: start, EndDate: end,
		})
		if err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return helper.Conflict("ROOM_NOT_AVAILABLE", "kamar sudah memiliki kontrak aktif")
			}
			return helper.Internal(err)
		}

		if err := s.rooms.UpdateStatus(ctx, tx, req.RoomID, model.RoomOccupied); err != nil {
			return helper.Internal(err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	return helper.Created(c, "kontrak sewa berhasil dibuat", lease)
}

// End: POST /api/v1/leases/:id/end (owner). Kamar kembali available.
//
// @Summary      Mengakhiri kontrak (owner)
// @Description  Kontrak menjadi ended dan kamar kembali available.
// @Tags         leases
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID kontrak"
// @Success      200 {object} model.WebResponse{data=model.Lease}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "LEASE_ALREADY_ENDED: kontrak sudah berakhir"
// @Router       /leases/{id}/end [post]
func (s *LeaseService) End(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	ctx := c.UserContext()

	var lease model.Lease
	err = s.tx.WithTx(ctx, func(tx repository.DBTX) error {
		current, err := s.leases.FindByIDForUpdate(ctx, tx, id)
		if err != nil {
			return lookupError(err, "kontrak")
		}
		if current.Status != model.LeaseActive {
			return helper.Conflict("LEASE_ALREADY_ENDED", "kontrak sudah berakhir")
		}

		if err := s.leases.SetStatus(ctx, tx, id, model.LeaseEnded); err != nil {
			return helper.Internal(err)
		}
		if err := s.rooms.UpdateStatus(ctx, tx, current.RoomID, model.RoomAvailable); err != nil {
			return helper.Internal(err)
		}

		current.Status = model.LeaseEnded
		lease = current
		return nil
	})
	if err != nil {
		return err
	}
	return helper.Success(c, fiber.StatusOK, "kontrak sewa berhasil diakhiri", lease)
}

// List: GET /api/v1/leases?status=active (owner)
//
// @Summary      Semua kontrak (owner)
// @Description  Terbaru lebih dulu.
// @Tags         leases
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        status query string false "Filter: active atau ended"
// @Success      200 {object} model.WebResponse{data=[]model.Lease}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /leases [get]
func (s *LeaseService) List(c *fiber.Ctx) error {
	status := c.Query("status")
	if status != "" && status != model.LeaseActive && status != model.LeaseEnded {
		return helper.BadRequest("status harus active atau ended")
	}
	leases, err := s.leases.FindAll(c.UserContext(), s.pool, status)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "daftar kontrak berhasil diambil", leases)
}

// Mine: GET /api/v1/leases/mine (tenant). Hanya kontrak milik pengguna yang login.
//
// @Summary      Kontrak milik sendiri (tenant)
// @Tags         leases
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Success      200 {object} model.WebResponse{data=[]model.Lease}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /leases/mine [get]
func (s *LeaseService) Mine(c *fiber.Ctx) error {
	auth := helper.CurrentUser(c)
	leases, err := s.leases.FindByTenant(c.UserContext(), s.pool, auth.UserID)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "kontrak saya berhasil diambil", leases)
}

// Get: GET /api/v1/leases/:id. Owner melihat semua; tenant hanya kontraknya sendiri.
//
// @Summary      Detail kontrak
// @Description  Owner melihat semua; tenant hanya miliknya, milik orang lain dijawab 404.
// @Tags         leases
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID kontrak"
// @Success      200 {object} model.WebResponse{data=model.Lease}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Router       /leases/{id} [get]
func (s *LeaseService) Get(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	lease, err := s.leases.FindByID(c.UserContext(), s.pool, id)
	if err != nil {
		return lookupError(err, "kontrak")
	}
	auth := helper.CurrentUser(c)
	if auth.Role != model.RoleOwner && lease.TenantID != auth.UserID {
		return helper.NotFound("kontrak tidak ditemukan")
	}
	return helper.Success(c, fiber.StatusOK, "kontrak berhasil diambil", lease)
}
