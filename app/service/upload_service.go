package service

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gofiber/fiber/v2"

	"hunispace/app/model"
	"hunispace/helper"
)

const maxProofSize = 2 << 20 // 2 MB

var allowedProofTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

type UploadService struct{
	dir string
}

func NewUploadService(dir string) *UploadService {
	return &UploadService{dir: dir}
}

// Proof: POST  /api/v1/uploads/proofs (tenant). Form multipart, field "file".
// Tautan hasilnya dipakai sebagai proof_url pada POST /invoices/{id}/pay.
// 
// @Summary	  	 Unggah bukti pembayaran (tenant)
// @Description  Form multipart dengan field file (JPG, PNG, atau WEBP, maksimal 2 MB). Mengembalikan url yang dipakai sebagai proof_url saat membayar tagihan.
// @Tags 	 	 uploads
// @Accept 	 	 mpfd
// @Produce 	 json
// @Security 	 BearerAuth
// @Param        file formData file true "Gambar bukti pembayaran"
// @Success      201 {object} model.WebResponse{data=model.UploadResult}
// @Failure      401 {object} model.ErrorResponse "Token tidak ada, salah, atau kedaluwarsa"
// @Failure      403 {object} model.ErrorResponse "Role tidak berhak mengakses endpoint ini"
// @Failure      422 {object} model.ErrorResponse "Berkas tidak ada, terlalu besar, atau bukan gambar"
// @Router       /uploads/proofs [post]
func (s *UploadService) Proof(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return helper.Validation(map[string]string{"file": "wajib diunggah (form field bernama file)"})
	}
	if fh.Size > maxProofSize {
		return helper.Validation(map[string]string{"file": "ukuran maksimal 2 MB"})
	}

	src, err := fh.Open()
	if err != nil {
		return helper.Internal(err)
	}
	defer src.Close()

	head := make([]byte, 512)
	n, err := io.ReadFull(src, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return helper.Internal(err)
	}
	contentType := http.DetectContentType(head[:n])
	ext, ok := allowedProofTypes[contentType]
	if !ok {
		return helper.Validation(map[string]string{"file": "hanya gambar JPG, PNG, atau WebP"})
	}
	if _, err := src.Seek(0, io.SeekStart); err != nil {
		return helper.Internal(err)
	}

	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return helper.Internal(err)
	}
	name := hex.EncodeToString(raw) + ext

	dir := filepath.Join(s.dir, "proofs")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return helper.Internal(err)
	}
	dst, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o640)
	if err != nil {
		return helper.Internal(err)
	}
	defer dst.Close()

	written, err := io.Copy(dst, io.LimitReader(src, maxProofSize+1))
	if err != nil {
		return helper.Internal(err)
	}
	if written > maxProofSize {
		dst.Close()
		_ = os.Remove(filepath.Join(dir, name))
		return helper.Validation(map[string]string{"file": "ukuran maksimal 2 MB"})
	}

	return helper.Created(c, "bukti pembayaran berhasil diunggah", model.UploadResult{
		URL:         "/uploads/proofs/" + name,
		ContentType: contentType,
		Size:        written,
	})
}