package service

import (
	"context"
	"errors"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"

	"hunispace/app/model"
	"hunispace/app/repository"
	"hunispace/helper"
)

type UserService struct {
	pool  *pgxpool.Pool
	users repository.UserRepository
	jwt   *helper.JWTManager
}

func NewUserService(pool *pgxpool.Pool, users repository.UserRepository, jwt *helper.JWTManager) *UserService {
	return &UserService{pool: pool, users: users, jwt: jwt}
}

// Register: POST /api/v1/auth/register. Akun baru SELALU berperan tenant.
//
// @Summary      Mendaftarkan akun baru
// @Description  Role akun baru selalu tenant. Password minimal 8 karakter.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body body model.RegisterRequest true "Data akun baru"
// @Success      201 {object} model.WebResponse{data=model.User}
// @Failure      409 {object} model.ErrorResponse "EMAIL_TAKEN: email sudah dipakai"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /auth/register [post]
func (s *UserService) Register(c *fiber.Ctx) error {
	var req model.RegisterRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.FullName = strings.TrimSpace(req.FullName)

	if fields := ValidateRegister(req); len(fields) > 0 {
		return helper.Validation(fields)
	}

	hash, err := helper.HashPassword(req.Password)
	if err != nil {
		return helper.Internal(err)
	}

	user, err := s.users.Create(c.UserContext(), s.pool, model.User{
		FullName:     req.FullName,
		Email:        req.Email,
		PasswordHash: hash,
		PhoneNumber:  req.PhoneNumber,
		Role:         model.RoleTenant,
	})
	if err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return helper.Conflict("EMAIL_TAKEN", "email sudah terdaftar")
		}
		return helper.Internal(err)
	}
	return helper.Created(c, "registrasi berhasil", user)
}

// Login: POST /api/v1/auth/login.
//
// @Summary      Login dan mendapatkan access token
// @Description  Email tidak ditemukan dan password salah dijawab sama (401).
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body body model.LoginRequest true "Email dan password"
// @Success      200 {object} model.WebResponse{data=model.LoginResponse}
// @Failure      401 {object} model.ErrorResponse "Email atau password salah"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /auth/login [post]
func (s *UserService) Login(c *fiber.Ctx) error {
	var req model.LoginRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if req.Email == "" || req.Password == "" {
		return helper.Validation(map[string]string{"email": "wajib diisi", "password": "wajib diisi"})
	}

	// Email tidak ditemukan dan password salah dijawab sama persis,
	// agar penyerang tidak dapat menebak email mana yang terdaftar.
	user, err := s.users.FindByEmail(c.UserContext(), s.pool, req.Email)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return helper.Unauthorized("email atau password salah")
		}
		return helper.Internal(err)
	}
	if !helper.VerifyPassword(user.PasswordHash, req.Password) {
		return helper.Unauthorized("email atau password salah")
	}

	token, err := s.jwt.GenerateAccess(user)
	if err != nil {
		return helper.Internal(err)
	}
	return helper.Success(c, fiber.StatusOK, "login berhasil", model.LoginResponse{
		AccessToken: token,
		TokenType:   "Bearer",
		ExpiresIn:   int(s.jwt.AccessTTL().Seconds()),
		User:        user,
	})
}

// Me: GET /api/v1/auth/me.
//
// @Summary      Profil pengguna yang login
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Success      200 {object} model.WebResponse{data=model.User}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Router       /auth/me [get]
func (s *UserService) Me(c *fiber.Ctx) error {
	auth := helper.CurrentUser(c)
	user, err := s.users.FindByID(c.UserContext(), s.pool, auth.UserID)
	if err != nil {
		return lookupError(err, "pengguna")
	}
	return helper.Success(c, fiber.StatusOK, "profil berhasil diambil", user)
}

// EnsureOwner membuat akun owner awal bila belum ada. Dipanggil sekali saat
// server menyala (lihat main.go), bukan lewat endpoint.
func (s *UserService) EnsureOwner(ctx context.Context, name, email, password string) error {
	hash, err := helper.HashPassword(password)
	if err != nil {
		return err
	}
	return s.users.EnsureOwner(ctx, s.pool, model.User{
		FullName:     name,
		Email:        strings.ToLower(strings.TrimSpace(email)),
		PasswordHash: hash,
	})
}

// UpdateMe: PATCH /api/v1/auth/me. Hanya nama dan telepon; role dan email tidak dapat diubah.
//
// @Summary      Mengubah nama dan telepon
// @Description  Hanya nama dan telepon; field yang tidak dikirim tidak berubah.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.UpdateProfileRequest true "Field yang diubah"
// @Success      200 {object} model.WebResponse{data=model.User}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /auth/me [patch]
func (s *UserService) UpdateMe(c *fiber.Ctx) error {
	var req model.UpdateProfileRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateProfileUpdate(req); len(fields) > 0 {
		return helper.Validation(fields)
	}
	ctx := c.UserContext()
	auth := helper.CurrentUser(c)
	current, err := s.users.FindByID(ctx, s.pool, auth.UserID)
	if err != nil {
		return lookupError(err, "pengguna")
	}
	name, phone := current.FullName, current.PhoneNumber
	if req.FullName != nil {
		name = strings.TrimSpace(*req.FullName)
	}
	if req.PhoneNumber != nil {
		phone = *req.PhoneNumber
	}
	user, err := s.users.UpdateProfile(ctx, s.pool, auth.UserID, name, phone)
	if err != nil {
		return lookupError(err, "pengguna")
	}
	return helper.Success(c, fiber.StatusOK, "profil berhasil diperbarui", user)
}

// ChangePassword: POST /api/v1/auth/change-password.
//
// @Summary      Mengganti password
// @Description  Password lama harus benar; password baru minimal 8 karakter dan berbeda.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        body body model.ChangePasswordRequest true "Password lama dan baru"
// @Success      200 {object} model.WebResponse "Password berhasil diubah"
// @Failure      401 {object} model.ErrorResponse "Token salah atau password lama salah"
// @Failure      422 {object} model.ErrorResponse "Validasi gagal; detail per field ada di error.fields"
// @Router       /auth/change-password [post]
func (s *UserService) ChangePassword(c *fiber.Ctx) error {
	var req model.ChangePasswordRequest
	if err := helper.ParseBody(c, &req); err != nil {
		return err
	}
	if fields := ValidateChangePassword(req); len(fields) > 0 {
		return helper.Validation(fields)
	}
	ctx := c.UserContext()
	auth := helper.CurrentUser(c)
	user, err := s.users.FindByID(ctx, s.pool, auth.UserID)
	if err != nil {
		return lookupError(err, "pengguna")
	}
	if !helper.VerifyPassword(user.PasswordHash, req.OldPassword) {
		return helper.Unauthorized("password lama salah")
	}
	hash, err := helper.HashPassword(req.NewPassword)
	if err != nil {
		return helper.Internal(err)
	}
	if err := s.users.UpdatePassword(ctx, s.pool, auth.UserID, hash); err != nil {
		return lookupError(err, "pengguna")
	}
	return helper.Success(c, fiber.StatusOK, "password berhasil diubah", nil)
}

// List: GET /api/v1/users?role=tenant (owner). Dipakai owner memilih penghuni saat membuat kontrak.
//
// @Summary      Daftar pengguna (owner)
// @Description  Dipakai owner memilih penghuni saat membuat kontrak.
// @Tags         users
// @Accept       json
// @Produce      json
// @Security      BearerAuth
// @Param        role query string false "Filter: owner atau tenant"
// @Param        page query int false "Halaman, mulai dari 1" default(1)
// @Param        per_page query int false "Jumlah per halaman (1-100)" default(20)
// @Success      200 {object} model.WebResponse{data=[]model.User}
// @Failure      400 {object} model.ErrorResponse "Parameter page, per_page, atau status tidak valid"
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Router       /users [get]
func (s *UserService) List(c *fiber.Ctx) error {
	role := c.Query("role")
	if role != "" && role != model.RoleOwner && role != model.RoleTenant {
		return helper.BadRequest("role harus owner atau tenant")
	}
	page, err := helper.ParsePage(c)
	if err != nil {
		return err
	}
	users, err := s.users.FindAll(c.UserContext(), s.pool, role)
	if err != nil {
		return helper.Internal(err)
	}
	items, meta := model.Paginate(users, page)
	return helper.SuccessPaged(c, fiber.StatusOK, "daftar pengguna berhasil diambil", items, meta)
}
