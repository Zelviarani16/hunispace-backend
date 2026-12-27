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

type RoomService struct {
	pool  *pgxpool.Pool
	rooms repository.RoomRepository
}

func NewRoomService(pool *pgxpool.Pool, rooms repository.RoomRepository) *RoomService {
	return &RoomService{pool: pool, rooms: rooms}
}

// List: GET /api/v1/rooms?status=available
//
// @Summary      Daftar kamar
// @Description  Diurutkan menurut nomor kamar.
// @Tags         rooms
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        status query string false "Filter: available, occupied, maintenance"
// @Param        page query int false "Halaman, mulai dari 1" default(1)
// @Param        per_page query int false "Jumlah per halaman (1-100)" default(20)
// @Success      200 {object} model.WebResponse{data=[]model.Room}
// @Failure      400 {object} model.ErrorResponse "Parameter page, per_page, atau status tidak valid"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Router       /rooms [get]
func (s *RoomService) List(c *fiber.Ctx) error {
	status := c.Query("status")
	if status != "" && !validRoomStatus(status) {
		return helper.BadRequest("status harus available, occupied, atau maintenance")
	}
	page, err := helper.ParsePage(c)
	if err != nil {
		return err
	}
	rooms, err := s.rooms.FindAll(c.UserContext(), s.pool, status)
	if err != nil {
		return helper.Internal(err)
	}
	items, meta := model.Paginate(rooms, page)
	return helper.SuccessPaged(c, fiber.StatusOK, "daftar kamar berhasil diambil", items, meta)
}

// Get: GET /api/v1/rooms/:id
//
// @Summary      Detail kamar
// @Tags         rooms
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID kamar"
// @Success      200 {object} model.WebResponse{data=model.Room}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Router       /rooms/{id} [get]
func (s *RoomService) Get(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	room, err := s.rooms.FindByID(c.UserContext(), s.pool, id)
	if err != nil {
		return lookupError(err, "kamar")
	}
	return helper.Success(c, fiber.StatusOK, "kamar berhasil diambil", room)
}

// Create: POST /api/v1/rooms (owner)
//
// @Summary      Menambah kamar (owner)
// @Description  Status awal available. Harga harus lebih dari 0.
// @Tags         rooms
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.RoomCreateRequest true "Data kamar"
// @Success      201 {object} model.WebResponse{data=model.Room}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      409 {object} model.ErrorResponse "ROOM_NUMBER_TAKEN: nomor kamar sudah ada"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /rooms [post]
func (s *RoomService) Create(c *fiber.Ctx) error {
	var req model.RoomCreateRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateRoomCreate(req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	room, err := s.rooms.Create(c.UserContext(), s.pool, model.Room{
		RoomNumber:   strings.TrimSpace(req.RoomNumber),
		RoomType:     strings.TrimSpace(req.RoomType),
		MonthlyPrice: req.MonthlyPrice,
		Facilities:   req.Facilities,
	})
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return helper.Conflict("ROOM_NUMBER_TAKEN", "nomor kamar sudah dipakai")
		}
		return helper.Internal(err)
	}
	return helper.Created(c, "kamar berhasil dibuat", room)
}

// Update: PATCH /api/v1/rooms/:id (owner)
//
// @Summary      Mengubah kamar secara parsial (owner)
// @Description  Status hanya boleh available atau maintenance; kamar occupied tidak boleh diubah statusnya.
// @Tags         rooms
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.RoomUpdateRequest true "Field yang diubah"
// @Param        id path int true "ID kamar"
// @Success      200 {object} model.WebResponse{data=model.Room}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /rooms/{id} [patch]
func (s *RoomService) Update(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	var req model.RoomUpdateRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}

	ctx := c.UserContext()
	room, err := s.rooms.FindByID(ctx, s.pool, id)
	if err != nil {
		return lookupError(err, "kamar")
	}
	if fields := ApplyRoomUpdate(&room, req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	updated, err := s.rooms.Update(ctx, s.pool, room)
	if err != nil {
		return lookupError(err, "kamar")
	}
	return helper.Success(c, fiber.StatusOK, "kamar berhasil diperbarui", updated)
}

// Delete: DELETE /api/v1/rooms/:id (owner)
//
// @Summary      Menghapus kamar (owner)
// @Tags         rooms
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        id path int true "ID kamar"
// @Success      200 {object} model.WebResponse "Kamar berhasil dihapus"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      404 {object} model.ErrorResponse "Data tidak ditemukan"
// @Failure      409 {object} model.ErrorResponse "ROOM_IN_USE: kamar pernah dirujuk kontrak atau tiket"
// @Router       /rooms/{id} [delete]
func (s *RoomService) Delete(c *fiber.Ctx) error {
	id, err := helper.ParseID(c, "id")
	if err != nil {
		return err
	}
	if err := s.rooms.Delete(c.UserContext(), s.pool, id); err != nil {
		if errors.Is(err, repository.ErrInUse) {
			return helper.Conflict("ROOM_IN_USE", "kamar masih punya kontrak sewa sehingga tidak dapat dihapus")
		}
		return lookupError(err, "kamar")
	}
	return helper.Success(c, fiber.StatusOK, "kamar berhasil dihapus", nil)
}
