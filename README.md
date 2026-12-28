# HuniSpace: Smart Boarding House & Tenant Management Backend

> Go • Fiber v2 • PostgreSQL • Redis • JWT • Clean Architecture • Docker • Swagger

**HuniSpace** adalah sistem backend REST API yang mendigitalisasi operasional rumah kos secara terpusat: ketersediaan kamar, kontrak sewa, tagihan dan pembayaran bulanan, serta laporan keluhan fasilitas. Sistem menghubungkan **pemilik kos (owner)** dengan **penghuni (tenant)**.

Repository: `https://github.com/Zelviarani16/hunispace-backend`

---

## Tim

| Anggota | Peran | Modul / Tanggung Jawab |
|---|---|---|
| Zelvia Rani F.D.S. | **Git Master**, review & merge | Fondasi (`config`, `database`, `cache`, `scheduler`, `helper`, `middleware`, `route`, `main`), `users`, `uploads`, pagination, Docker, pemasangan Swagger, dokumen perancangan |
| Drefita Putri C. | Developer | `rooms`, `leases`, `dashboard`, beserta anotasi Swagger modulnya |
| Putri Apriliana | Developer | `invoices`, `maintenance_tickets`, beserta anotasi Swagger modulnya |

---

## Latar Belakang

Pengelolaan rumah kos umumnya masih manual: ketersediaan kamar dicatat di buku atau pesan singkat, tagihan bulanan ditagih satu per satu, bukti pembayaran dikirim lewat chat, dan keluhan kerusakan fasilitas mudah terlewat. Akibatnya data tidak terpusat, kamar dapat tersewa ganda, tagihan dapat tercatat dua kali, dan progres perbaikan sulit dipantau oleh penghuni maupun pemilik.

HuniSpace mendigitalisasi proses tersebut lewat REST API yang dapat diintegrasikan ke aplikasi web.

---

## Role dan Hak Akses

| Role | Hak akses |
|---|---|
| **owner** | Mengelola kamar (CRUD), membuat dan mengakhiri kontrak sewa, menerbitkan tagihan, memverifikasi atau menolak pembayaran, memproses tiket keluhan, melihat daftar pengguna dan ringkasan dashboard |
| **tenant** | Melihat kamar, melihat kontrak dan tagihan miliknya, mengunggah bukti pembayaran, mengonfirmasi pembayaran, membuat dan memantau tiket keluhan |

> Registrasi publik selalu menghasilkan akun **tenant**. Akun **owner** pertama dibuat lewat konfigurasi (`SEED_OWNER_EMAIL` dan `SEED_OWNER_PASSWORD`), bukan lewat endpoint, agar tidak ada yang dapat mendaftarkan diri sebagai owner.

---

## Fitur

| No | Modul | Fitur | Role |
|---|---|---|---|
| 1 | Auth & RBAC | Registrasi, login JWT, profil, ubah nama dan telepon, ganti password (butuh password lama), daftar pengguna, rate limit login berbasis Redis (`LOGIN_RATE_LIMIT`), pembatasan endpoint berdasarkan role | Semua (daftar pengguna: Owner) |
| 2 | Kamar | Tambah, lihat (filter status & pagination), ubah sebagian, hapus; status `available` / `occupied` / `maintenance` | Owner (kelola), Tenant (lihat) |
| 3 | Kontrak sewa | Menetapkan penghuni ke kamar dengan rentang tanggal; status kamar berubah otomatis; mengakhiri kontrak; detail kontrak | Owner, Tenant |
| 4 | Tagihan | Menerbitkan tagihan per periode (manual maupun generate bulanan idempoten via `POST /invoices/generate` & scheduler harian + penandaan `overdue` otomatis); penghuni mengonfirmasi pembayaran dengan `proof_url`; owner memverifikasi atau menolak bukti dengan alasan | Owner, Tenant |
| 5 | Upload bukti bayar | Unggah gambar bukti pembayaran (`JPG`, `PNG`, `WEBP`, maks. 2 MB) dengan validasi isi berkas (`http.DetectContentType`), rate limit 30/jam per IP, nama berkas acak 128-bit, serta penyajian statis di `/uploads/proofs` | Tenant (unggah), Publik (akses tautan) |
| 6 | Tiket keluhan | Penghuni melapor kerusakan fasilitas; owner mengubah status `open` → `in_progress` → `resolved` | Tenant (lapor), Owner (proses) |
| 7 | Dashboard | Ringkasan kamar, kontrak, tagihan, pendapatan bulan ini, dan tiket; di-cache di Redis selama 15 detik (fail-open) | Owner |
| 8 | Pagination & CORS | Parameter `?page=` & `?per_page=` (`1`–`100`, bawaan `20`) dengan objek `meta` pada endpoint list, serta konfigurasi `CORS_ALLOW_ORIGINS` | Semua |
| 9 | Dokumentasi API | Swagger UI (swaggo, code-first), aktif lewat `SWAGGER_ENABLED=true` | Semua |

---

## Arsitektur

Proyek menerapkan **Clean Architecture** (mengikuti `latihan-fiber` di modul perkuliahan). **Tidak ada lapisan controller maupun handler**: fungsi penanganan HTTP berada di dalam `service`, sedangkan `route` hanya mendaftarkan path dan middleware.

```text
route → service → repository → database
           │            │
           └─── model ──┘
```

Aturan arah ketergantungan: **lapisan atas memanggil lapisan bawah, tidak pernah sebaliknya.**
`route → service → repository → model`

| Lapisan | Istilah umum | Folder | Tugas | Tidak boleh |
|---|---|---|---|---|
| Entity | entity | `app/model` | Struct domain, request, konstanta | Logika bisnis |
| Repository | repository | `app/repository` | Interface (kontrak) + implementasi query pgx | Aturan bisnis, mengenal Fiber |
| Service | usecase + delivery | `app/service` | Validasi, aturan bisnis, membaca input, membungkus response, fungsi penanganan Fiber | Menulis SQL langsung |
| Route | routing | `route` | Mendaftarkan path dan middleware per modul | Logika bisnis |

### Struktur Folder

```text
hunispace/
├── main.go                 # bootstrap server, migration, CORS, scheduler, graceful shutdown, info umum Swagger
├── config/                 # pemuat environment (.env via godotenv)
├── database/               # koneksi pgxpool dan migration runner
├── cache/                  # klien Redis (fail-open), helper cache-aside (GetOrLoad), dan distributed lock (TryLock)
├── scheduler/              # cron job tagihan harian (robfig/cron/v3) yang dijaga Redis lock
├── helper/                 # AppError, response, pagination (ParsePage, SuccessPaged), JWT, bcrypt, parser request
├── middleware/             # RequireAuth, RequireRole, ErrorResponse, RateLimit (berbasis Redis)
├── migrations/             # 001_users … 005_maintenance_tickets, 006_invoice_rejection, embed.go
├── route/                  # route.go + satu berkas route per modul (termasuk upload_route.go, swagger_route.go)
├── app/
│   ├── model/              # user, room, lease, invoice, maintenance, dashboard, pagination, upload, common
│   ├── repository/         # kontrak (interface) dan implementasi per modul
│   └── service/            # service, *_rules.go, invoice_generate.go, upload_service.go, anotasi Swagger
├── tests/                  # unit test aturan murni (package tests) dan tests/integration/ (api_test, upload_test)
├── Dockerfile              # image aplikasi (termasuk direktori /app/uploads)
├── docker-compose.yml      # container aplikasi + PostgreSQL + Redis beserta volume data & uploads
└── docs/                   # workflow, SOP modul, skema database, dokumentasi API, hasil swag init
```

> **Pendaftaran route otomatis.** Setiap `*_route.go` mendaftarkan dirinya lewat `init()` ke `route.register`. Menambah modul tidak perlu mengubah `main.go` maupun `route.go`, anggota tim tidak saling bentrok di berkas bersama.

---

## Rancangan Database

Lima tabel: dua master (`users`, `rooms`) dan tiga transaksi (`leases`, `invoices`, `maintenance_tickets`). Semua migration idempotent (`IF NOT EXISTS`) dan dijalankan otomatis saat server menyala. Rincian kolom dan constraint ada di [docs/database-schema.md](docs/database-schema.md).

```mermaid
erDiagram
    users ||--o{ leases : "menyewa"
    rooms ||--o{ leases : "disewa"
    leases ||--o{ invoices : "ditagih"
    users ||--o{ maintenance_tickets : "melapor"
    rooms ||--o{ maintenance_tickets : "dilaporkan"

    users {
        bigint id PK
        string full_name
        string email UK
        string password_hash
        string phone_number
        string role "owner | tenant"
        timestamptz created_at
    }
    rooms {
        bigint id PK
        string room_number UK
        string room_type
        numeric monthly_price
        text facilities
        string status "available | occupied | maintenance"
        timestamptz created_at
    }
    leases {
        bigint id PK
        bigint tenant_id FK
        bigint room_id FK
        date start_date
        date end_date
        string status "active | ended"
        timestamptz created_at
    }
    invoices {
        bigint id PK
        bigint lease_id FK
        string invoice_number UK
        string billing_period "YYYY-MM, UK+lease_id"
        numeric amount
        date due_date
        string status "unpaid | pending_verification | paid | overdue"
        text rejection_note "alasan penolakan bukti bayar (migrasi 006)"
        timestamptz paid_at
        timestamptz created_at
    }
    maintenance_tickets {
        bigint id PK
        bigint tenant_id FK
        bigint room_id FK
        string title
        text description
        string priority "low | medium | high"
        string status "open | in_progress | resolved"
        int version "optimistic lock"
        timestamptz created_at
        timestamptz updated_at
        timestamptz resolved_at
    }
```

---

## Pencegahan Race Condition

| Risiko | Skenario | Mitigasi | Letak |
|---|---|---|---|
| **Double booking** kamar | Dua request menetapkan kamar `available` yang sama bersamaan | Transaction + `SELECT ... FOR UPDATE` pada baris kamar; cadangan: indeks unik parsial `leases_one_active_per_room` | `lease_service.go`, `003_leases.sql` |
| **Tagihan ganda** per periode | Owner menerbitkan tagihan periode yang sama dua kali | `UNIQUE (lease_id, billing_period)` → 409 `INVOICE_ALREADY_EXISTS` | `004_invoices.sql` |
| **Generate tagihan serentak** | `POST /invoices/generate` dipanggil bersamaan atau scheduler berjalan di beberapa instance | `INSERT ... ON CONFLICT DO NOTHING` pada SQL serta Redis distributed lock (`lock:job:billing-daily`) di scheduler | `invoice_repository.go`, `scheduler.go` |
| **Double submit** pembayaran | Penghuni klik konfirmasi bayar dua kali | `UPDATE ... WHERE status IN ('unpaid','overdue')` — hanya satu request yang mengenai baris | `invoice_repository.go` |
| **Lost update** tiket | Dua pengelola mengubah status tiket yang sama bersamaan | Optimistic locking: `UPDATE ... WHERE id=$1 AND version=$3`; versi basi → 409 `VERSION_CONFLICT` | `maintenance_repository.go` |

---

## Daftar Endpoint

Awalan `/api/v1` kecuali `/health`, `/uploads/proofs/*`, dan `/swagger/*`. Semua response berbentuk `{"success": bool, "message": "...", "data": ..., "meta": {...}, "error": {...}}` (`meta` muncul pada endpoint list yang memakai pagination `?page=&per_page=`).

| Method | Path | Akses | Keterangan |
|---|---|---|---|
| GET | `/health` | Publik | Cek server, database, dan status Redis (`ok` / `disabled` / `down`), di luar `/api/v1` |
| POST | `/auth/register` | Publik | Registrasi (selalu tenant) |
| POST | `/auth/login` | Publik | Login, mengembalikan JWT (access token); dilindungi rate limit IP |
| GET | `/auth/me` | Login | Profil pengguna |
| PATCH | `/auth/me` | Login | Ubah nama dan telepon |
| POST | `/auth/change-password` | Login | Ganti password (butuh password lama) |
| GET | `/users` | Owner | Daftar pengguna (`?role=tenant`, `?page=&per_page=`) |
| GET | `/rooms` | Login | Daftar kamar (`?status=`, `?page=&per_page=`) |
| GET | `/rooms/:id` | Login | Detail kamar |
| POST | `/rooms` | Owner | Tambah kamar |
| PATCH | `/rooms/:id` | Owner | Ubah kamar (parsial) |
| DELETE | `/rooms/:id` | Owner | Hapus kamar (ditolak bila ada kontrak) |
| POST | `/leases` | Owner | Buat kontrak (transaction + row lock) |
| POST | `/leases/:id/end` | Owner | Akhiri kontrak; kamar kembali `available` |
| GET | `/leases/:id` | Owner / pemilik | Detail kontrak |
| GET | `/leases` | Owner | Semua kontrak (`?status=`, `?page=&per_page=`) |
| GET | `/leases/mine` | Tenant | Kontrak milik sendiri |
| POST | `/invoices` | Owner | Terbitkan tagihan |
| POST | `/invoices/generate` | Owner | Terbitkan tagihan bulanan otomatis untuk semua kontrak aktif (idempoten) |
| GET | `/invoices` | Owner | Semua tagihan (`?status=`, `?page=&per_page=`, pagination SQL) |
| GET | `/invoices/mine` | Tenant | Tagihan milik sendiri |
| GET | `/invoices/:id` | Owner / pemilik | Detail tagihan |
| POST | `/invoices/:id/pay` | Tenant | Konfirmasi pembayaran → `pending_verification` |
| POST | `/invoices/:id/verify` | Owner | Verifikasi pembayaran → `paid` |
| POST | `/invoices/:id/reject` | Owner | Tolak bukti bayar dengan alasan → `unpaid` |
| POST | `/invoices/mark-overdue` | Owner | Tandai tagihan lewat jatuh tempo → `overdue` |
| POST | `/uploads/proofs` | Tenant | Unggah bukti pembayaran (`file` multipart JPG/PNG/WebP, maks. 2 MB, rate limit 30/jam per IP) |
| GET | `/uploads/proofs/:file` | Publik | Mengakses berkas bukti pembayaran yang sudah diunggah (di luar `/api/v1`, header `X-Content-Type-Options: nosniff`) |
| POST | `/tickets` | Tenant | Buat keluhan (kamar diambil dari kontrak aktif) |
| GET | `/tickets/mine` | Tenant | Keluhan milik sendiri |
| GET | `/tickets` | Owner | Semua keluhan (`?status=`, `?page=&per_page=`) |
| GET | `/tickets/:id` | Owner / pemilik | Detail tiket |
| PATCH | `/tickets/:id/status` | Owner | Ubah status; wajib sertakan `version` |
| GET | `/dashboard/summary` | Owner | Ringkasan kamar, kontrak, tagihan, pendapatan bulan ini, tiket (cache Redis 15 detik) |
| GET | `/swagger/index.html` | Publik* | Swagger UI (*hanya bila `SWAGGER_ENABLED=true`, selain itu 404; di luar `/api/v1`) |

---

## Stack Teknologi

| Kebutuhan | Teknologi |
|---|---|
| Bahasa | Go 1.26 |
| HTTP | Fiber v2 |
| Database | PostgreSQL via pgx v5 (`pgxpool`) |
| Cache & Rate Limit | Redis (`redis:7-alpine`) via `go-redis/v9` (mode fail-open) |
| Scheduler | `robfig/cron/v3` |
| Autentikasi | JWT HS256 + bcrypt |
| Konfigurasi | godotenv |
| Container | Docker + Docker Compose |
| Dokumentasi API | swaggo (`swag` v1.16.6) + `gofiber/swagger` v1.1.1 |

---

## Cara Menjalankan

Prasyarat: **Go** dan **PostgreSQL** (lokal atau Supabase).

```powershell
# 1. Salin file konfigurasi
Copy-Item .env.example .env

# 2. Isi .env — wajib diisi:
#    DB_HOST, DB_PORT, DB_USER, DB_PASSWORD, DB_NAME (atau DATABASE_URL)
#    JWT_SECRET (minimal 32 karakter)
#    SEED_OWNER_EMAIL, SEED_OWNER_PASSWORD (untuk akun owner pertama)
#    Opsional: REDIS_ADDR (kosong = cache & rate limit nonaktif),
#    SCHEDULER_ENABLED, SCHEDULER_CRON, BILLING_DUE_DAY, CORS_ALLOW_ORIGINS, UPLOAD_DIR
notepad .env

# 3. Buat database
psql -U postgres -c "CREATE DATABASE hunispace;"

# 4. Jalankan (migration otomatis saat AUTO_MIGRATE=true)
go mod tidy
go test ./...
go run .
```

Migration dijalankan otomatis saat server menyala (`AUTO_MIGRATE=true`). Untuk membuat akun owner pertama, isi `SEED_OWNER_EMAIL` dan `SEED_OWNER_PASSWORD` di `.env`. Bila `REDIS_ADDR` dikosongkan, aplikasi tetap berjalan tanpa cache dashboard dan rate limit (*fail-open*). Secara lokal berkas unggahan disimpan di `./uploads` (dapat diatur lewat `UPLOAD_DIR`).

### Dengan Docker (database & Redis ikut dijalankan)

Prasyarat: Docker Desktop. Di `.env` isi `DB_PASSWORD` (wajib), `JWT_SECRET` (minimal 32 karakter), `SEED_OWNER_EMAIL`, dan `SEED_OWNER_PASSWORD`. Opsional: `SWAGGER_ENABLED=true`, `CORS_ALLOW_ORIGINS`, dan `HOST_PORT` (bawaan 8080).

```powershell
Copy-Item .env.example .env
docker compose up -d --build
```

Aplikasi berjalan di `http://localhost:8080` (port 8080 di host diteruskan ke port 3000 di container; cek `http://localhost:8080/health`; Swagger di `/swagger/index.html` bila diaktifkan). PostgreSQL berjalan di container `db` (data tersimpan di volume `hunispace-data`), Redis berjalan di container `redis`, dan berkas bukti pembayaran tersimpan persisten di volume `hunispace-uploads` (`/app/uploads`). Berhenti: `docker compose down` (jangan pakai `-v` jika tidak ingin menghapus volume data dan unggahan).

### Swagger UI

Dokumentasi dibuat dengan swaggo (code-first): anotasi `@Summary`, `@Router`, dan seterusnya ditulis di atas method di `app/service/`, informasi umum di `main.go`. Hasil generate ada di folder `docs/` (`docs.go`, `swagger.json`, `swagger.yaml`).

Pasang sekali (butuh internet):

```powershell
go get -tool github.com/swaggo/swag/cmd/swag@v1.16.6
go get github.com/gofiber/swagger@v1.1.1
go mod tidy
```

Hasilkan dokumentasi, ulangi setiap kali anotasi berubah:

```powershell
go tool swag init
```

Swagger UI hanya menyala bila `SWAGGER_ENABLED=true` di `.env` (bawaan `false`, hasilnya 404). Setelah server berjalan, buka `http://localhost:3000/swagger/index.html`, klik **Authorize**, isi `Bearer <access_token>` (kata `Bearer`, satu spasi, lalu token dari `POST /auth/login`), lalu coba endpoint dari halaman. Penjelasan lengkap ada di [docs/api-documentation.md](docs/api-documentation.md).

### Uji Cepat

Cek server berjalan:

```powershell
Invoke-RestMethod http://localhost:3000/health
```

Uji registrasi dan login:

```powershell
$body = @{ full_name = "Budi"; email = "budi@example.com"; password = "rahasia123" } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri http://localhost:3000/api/v1/auth/register -ContentType "application/json" -Body $body

$login = @{ email = "budi@example.com"; password = "rahasia123" } | ConvertTo-Json
$res = Invoke-RestMethod -Method Post -Uri http://localhost:3000/api/v1/auth/login -ContentType "application/json" -Body $login

# Akses endpoint dengan token
Invoke-RestMethod -Uri http://localhost:3000/api/v1/rooms -Headers @{ Authorization = "Bearer $($res.data.access_token)" }
```

### Pengujian (Unit Test, Integration Test & Postman)

1. **Unit test aturan bisnis murni** (tanpa database, memakai *table-driven test* di `tests/`):

```powershell
go test ./...
```

2. **Integration test HTTP hingga PostgreSQL asli** (tag `integration`, termasuk simulasi *concurrent double booking*, tagihan ganda, generate tagihan bulanan, upload bukti bayar, dan pagination di `tests/integration/api_test.go` dan `tests/integration/upload_test.go`; wajib memakai database berakhiran `_test` karena tabel akan dikosongkan):

```powershell
$env:TEST_DATABASE_URL="postgres://postgres:PASSWORD@localhost:5432/hunispace_test?sslmode=disable"
go test -tags integration -shuffle=on -count=1 ./tests/integration/...
```

*(Flag `-race` dapat ditambahkan di lingkungan Linux/macOS atau Windows yang memiliki compiler C/`gcc` dengan `CGO_ENABLED=1`.)*

3. **Koleksi Postman:** Menggunakan 95 skenario positif & negatif dan menjalankan melalui **Collection Runner** terhadap server yang sedang berjalan.

---

## Dokumentasi Tim

| Dokumen | Isi |
|---|---|
| [docs/development-workflow.md](docs/development-workflow.md) | Setup, alur request, aturan Git dan branch, konvensi commit |
| [docs/sop-create-module.md](docs/sop-create-module.md) | Langkah baku membuat modul baru |
| [docs/database-schema.md](docs/database-schema.md) | Skema database dan constraint |
| [docs/api-documentation.md](docs/api-documentation.md) | Dokumentasi API dan penggunaan Swagger |

---

## Alur Git & Kebijakan Branch

Proyek ini menerapkan kebijakan **1 Anggota = 1 Branch Permanen** dari awal hingga akhir pengembangan untuk memantau kontribusi individual secara transparan dan berkelanjutan.

### Pemetaan Branch Anggota:

| Anggota | Nama Branch | Modul Tanggung Jawab |
|---|---|---|
| Zelvia Rani F.D.S. | `zelvia` | Fondasi (`config`, `database`, `helper`, `middleware`, `route`, `main`), Modul `users`, Docker, pemasangan Swagger, review & merge, Integrasi |
| Drefita Putri C. | `drefita` | Modul `rooms`, `leases`, `dashboard`, beserta anotasi Swagger modulnya |
| Putri Apriliana | `putri` | Modul `invoices`, `maintenance_tickets`, anotasi Swagger modulnya, dan dokumentasi API Markdown |

### Siklus Integrasi Branch:

```text
main (baseline) ──┬──> zelvia  ──(PR)──> main (merged)
                  ├──> drefita ──(PR)──> main (merged)
                  └──> putri   ──(PR)──> main (merged)
```

> **Catatan Riwayat:** Pull Request #1 s.d. #4 di tahap awal proyek sempat menggunakan penamaan branch berbasis fitur (`feat/core-auth`, `feat/room-lease`, `feat/invoice-maintenance`, `docs/project-docs`). Seluruh riwayat commit tersebut telah dipetakan dan dilanjutkan secara permanen ke branch masing-masing anggota.

### Aturan Kolaborasi Tim:
1. **Branch Terisolasi:** Setiap anggota hanya membuat commit pada branch miliknya sendiri (`zelvia`, `drefita`, atau `putri`).
2. **Micro Commit:** Setiap commit mencakup 1 perubahan logis dengan format Conventional Commits (`feat`, `refactor`, `chore`, `docs`, `test`).
3. **Pull Request & Code Review:** Semua penggabungan ke `main` wajib melalui Pull Request dan direview oleh Git Master (`go build`, `go vet`, `go test`).
4. **Create a Merge Commit:** Git Master melakukan merge dengan opsi **Create a merge commit** (bukan *Squash* atau *Rebase*), sehingga seluruh riwayat commit individu tetap utuh dan tercatat di `main`.
5. **Branch Permanen:** Setelah merge, branch anggota **tidak pernah dihapus**, melainkan terus digunakan untuk iterasi pekerjaan berikutnya dengan menyelaraskan `main` (`git merge origin/main`).
