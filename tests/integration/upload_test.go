//go:build integration

package integration

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func init() {
	// Folder unggahan sementara; harus diatur sebelum route.Setup di TestMain.
	dir, err := os.MkdirTemp("", "hunispace-uploads-")
	if err == nil {
		os.Setenv("UPLOAD_DIR", dir)
	}
}

// png1x1 adalah gambar PNG valid berukuran 1x1 piksel.
const png1x1 = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNkYPhfDwAChwGA60e6kgAAAABJRU5ErkJggg=="

func upload(t *testing.T, token, filename string, content []byte) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	part.Write(content)
	mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads/proofs", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return res.StatusCode, out
}

func TestUploadProof(t *testing.T) {
	reset(t)
	owner := login(t, ownerEmail, ownerPassword)
	_, tenant := registerTenant(t, "budi@test.local")
	png, _ := base64.StdEncoding.DecodeString(png1x1)

	if code, _ := upload(t, "", "bukti.png", png); code != http.StatusUnauthorized {
		t.Errorf("tanpa token: want 401, got %d", code)
	}
	if code, _ := upload(t, owner, "bukti.png", png); code != http.StatusForbidden {
		t.Errorf("owner: want 403, got %d", code)
	}

	code, res := upload(t, tenant, "bukti.png", png)
	if code != http.StatusCreated {
		t.Fatalf("unggah png: want 201, got %d %v", code, res)
	}
	url, _ := data(res)["url"].(string)
	if !strings.HasPrefix(url, "/uploads/proofs/") || !strings.HasSuffix(url, ".png") {
		t.Fatalf("url tidak sesuai: %q", url)
	}

	// Berkas yang sudah diunggah dapat diunduh dari tautannya.
	got, err := app.Test(httptest.NewRequest(http.MethodGet, url, nil), -1)
	if err != nil || got.StatusCode != http.StatusOK {
		t.Fatalf("unduh %s: %v status=%v", url, err, got)
	}

	// Isi bukan gambar ditolak walau namanya .png (jenis dicek dari isi berkas).
	if code, _ := upload(t, tenant, "palsu.png", []byte("ini bukan gambar")); code != http.StatusUnprocessableEntity {
		t.Errorf("berkas palsu: want 422, got %d", code)
	}
	// Terlalu besar (> 2 MB) ditolak.
	big := append(append([]byte{}, png...), bytes.Repeat([]byte{0}, 3<<20)...)
	if code, _ := upload(t, tenant, "besar.png", big); code != http.StatusUnprocessableEntity {
		t.Errorf("terlalu besar: want 422, got %d", code)
	}
}

func TestInvoicePagination(t *testing.T) {
	reset(t)
	owner := login(t, ownerEmail, ownerPassword)
	tenantID, _ := registerTenant(t, "budi@test.local")
	roomID := createRoom(t, owner, "A1")
	_, res := createLease(t, owner, tenantID, roomID)
	leaseID := id(res)

	for _, p := range []string{"2026-02", "2026-03", "2026-04"} {
		code, r := call(t, http.MethodPost, "/api/v1/invoices", owner, map[string]any{
			"lease_id": leaseID, "billing_period": p, "amount": 1000000, "due_date": p + "-10"})
		if code != http.StatusCreated {
			t.Fatalf("invoice %s: %d %v", p, code, r)
		}
	}

	code, res := call(t, http.MethodGet, "/api/v1/invoices?per_page=2", owner, nil)
	if code != http.StatusOK {
		t.Fatalf("halaman 1: %d %v", code, res)
	}
	items, _ := res["data"].([]any)
	meta, _ := res["meta"].(map[string]any)
	if len(items) != 2 || meta["total"].(float64) != 3 || meta["total_pages"].(float64) != 2 {
		t.Fatalf("halaman 1 salah: data=%d meta=%v", len(items), meta)
	}

	_, res = call(t, http.MethodGet, "/api/v1/invoices?per_page=2&page=2", owner, nil)
	if items, _ := res["data"].([]any); len(items) != 1 {
		t.Errorf("halaman 2: want 1 item, got %d", len(items))
	}
	_, res = call(t, http.MethodGet, "/api/v1/invoices?per_page=2&page=9", owner, nil)
	if items, ok := res["data"].([]any); !ok || len(items) != 0 {
		t.Errorf("halaman kosong harus [] bukan null: %v", res["data"])
	}

	for _, q := range []string{"page=0", "page=abc", "per_page=0", "per_page=101"} {
		if code, _ := call(t, http.MethodGet, "/api/v1/invoices?"+q, owner, nil); code != http.StatusBadRequest {
			t.Errorf("%s: want 400, got %d", q, code)
		}
	}
}