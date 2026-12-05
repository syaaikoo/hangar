# Hangar

[![CI](https://github.com/syaaikoo/hangar/actions/workflows/ci.yml/badge.svg)](https://github.com/syaaikoo/hangar/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

Panel kontrol server game & aplikasi **open-source (MIT)** dan **gratis**. Kelola Minecraft, CS2, Valheim, bot Node.js, dan lainnya lewat antarmuka web. Setiap server berjalan di **kontainer Docker terisolasi**, dikelola langsung melalui Docker Engine milik host.

- Satu binary Go (UI React di-embed) dan satu image Docker.
- Tanpa Redis, Postgres, atau layanan cloud. Database SQLite pure-Go (tanpa cgo).
- Desain dark monochrome premium, responsif.
- Hemat: penggunaan RAM idle di bawah 100 MB.

![Dashboard Hangar](docs/dashboard.png)

---

## Fitur

- **Setup awal** & login aman (argon2id, cookie HttpOnly, peran admin/user).
- **Server**: buat dari template YAML, start / stop / restart / kill / hapus.
- **Konsol live**: streaming log + kolom perintah (stdin) via WebSocket.
- **Statistik live**: CPU, RAM, jaringan, dan PID dari Docker stats.
- **File manager** terbatas pada volume server, aman terhadap path traversal; edit teks, unggah, unduh.
- **Backup & restore** (tar.gz) dan **log aktivitas**.
- **Template bawaan**: Minecraft (Paper), Node.js, Valheim, CS2.
- **Node lokal** sekarang, arsitektur siap multi-node.

## Dokumentasi

- [Arsitektur & model keamanan](docs/architecture.md) — komponen, alur permintaan, isolasi container, dan struktur data.
- [Instalasi cepat](#instalasi-cepat-docker), [konfigurasi](#konfigurasi), dan [template](#template) di dokumen ini.
- [Ringkasan API](#api-ringkas).

---

## Instalasi cepat (Docker)

Prasyarat: Docker Engine 24+ dan Docker Compose v2.

```bash
git clone https://github.com/syaaikoo/hangar.git hangar && cd hangar
docker compose up -d --build
```

Buka `http://localhost:8080`, lalu buat akun admin pertama.

Data tersimpan di `./data` (database, volume server, cadangan, template kustom).

> Panel membutuhkan akses ke `/var/run/docker.sock`. Socket ini **hanya** dipasang ke kontainer panel, tidak pernah ke kontainer server.

### Bootstrap admin non-interaktif (opsional)

```bash
HANGAR_ADMIN_USER=admin HANGAR_ADMIN_PASSWORD=rahasia-sekali docker compose up -d
```

atau set variabel di `docker-compose.yml`.

---

## Build manual (binary tunggal)

Prasyarat: Go 1.26+, Node.js 22+.

```bash
make build          # build frontend + binary ./hangar
./hangar            # default :8080, data di ./data
```

Atau tanpa Make:

```bash
cd web && npm ci && npm run build && cd ..
CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o hangar ./cmd/hangar
./hangar --addr :8080 --data-dir ./data
```

Binary statis, UI sudah ter-embed. Docker daemon terdeteksi otomatis (`/var/run/docker.sock`, Windows: named pipe).

---

## Konfigurasi

Semua lewat environment variable atau flag. Tidak ada file konfigurasi wajib.

| Env | Flag | Default | Keterangan |
|-----|------|---------|------------|
| `HANGAR_ADDR` | `--addr` | `:8080` | Alamat listen HTTP |
| `HANGAR_DATA_DIR` | `--data-dir` | `./data` | Folder data tunggal |
| `DOCKER_HOST` | `--docker-host` | otomatis | Endpoint Docker daemon |
| `HANGAR_SECURE_COOKIE` | `--secure-cookie` | `false` | Tandai cookie Secure (di balik HTTPS) |
| `HANGAR_ADMIN_USER` | — | — | Bootstrap admin (hanya saat belum ada user) |
| `HANGAR_ADMIN_PASSWORD` | — | — | Sandi admin bootstrap (min. 8 karakter) |

### Struktur `DATA_DIR`

```
data/
├── hangar.db            # SQLite (user, sesi, server, backup, aktivitas)
├── volumes/<server-id>/ # Volume data tiap server (satu-satunya mount)
├── backups/<server-id>/ # Arsip tar.gz
└── templates/*.yaml     # Template kustom (opsional)
```

---

## Template

Template adalah berkas YAML. Template bawaan tertanam di binary; template kustom diletakkan di `DATA_DIR/templates/*.yaml`. Template dengan `id` sama akan menimpa bawaan.

Contoh `DATA_DIR/templates/bot.yaml`:

```yaml
id: my-bot
name: Bot Node.js
description: Bot Discord sederhana.
category: Aplikasi
image: node:lts-alpine
port:
  container: 3000
  protocol: tcp
cpu: 1
memory_mb: 512
pids_limit: 256
mount_path: /app
user: "1000:1000"
tty: false
command:
  - sh
  - -c
  - "exec node /app/index.js"
env:
  NODE_ENV: "production"
```

Field penting:

| Field | Keterangan |
|-------|------------|
| `image` | Image dari registry publik |
| `port.container` / `port.protocol` | Port dalam kontainer (`tcp`/`udp`); port host diisi saat membuat server |
| `cpu`, `memory_mb`, `pids_limit` | Batas default (divalidasi terhadap sisa resource host) |
| `mount_path` | Tujuan mount volume server di dalam kontainer |
| `user` | User kontainer, default `1000:1000` (non-root) |
| `command` | Override command image (opsional) |
| `env` | Environment default |

---

## Keamanan

Setiap kontainer server dibuat dengan:

- **Non-root** (`uid 1000`), `CapDrop: ALL`, `no-new-privileges:true`.
- Batas **CPU**, **memori** (swap dimatikan), dan **PID**.
- **Jaringan bridge privat** per server.
- **Hanya** volume server miliknya yang di-mount; rootfs tidak menerima socket Docker.
- `docker.sock` **tidak pernah** dipasang ke kontainer server.

Aplikasi:

- Sandi argon2id, sesi acak 256-bit, cookie `HttpOnly` + `SameSite=Lax`.
- Cek origin untuk request yang mengubah state (CSRF) dan WebSocket.
- Path traversal diblokir pada file manager dan ekstraksi backup (termasuk symlink).
- Validasi input (nama, env, port, resource) dan penolakan alokasi melebihi kapasitas host.
- Security headers (CSP, nosniff, frame deny).

> Catatan: sebagian image game resmi mungkin memerlukan penyesuaian izin volume. Hangar membuat volume dapat ditulis (mode 0777 di dalam `DATA_DIR`) agar berjalan sebagai uid 1000.

---

## API ringkas

| Method | Path | Fungsi |
|--------|------|--------|
| `POST` | `/api/setup` | Buat admin pertama |
| `POST` | `/api/login` / `/api/logout` | Sesi |
| `GET` | `/api/servers` | Daftar server (`?usage=1` untuk statistik live) |
| `POST` | `/api/servers` | Buat server dari template |
| `POST` | `/api/servers/{id}/{start,stop,restart,kill}` | Lifecycle |
| `WS` | `/api/servers/{id}/console` | Konsol live + stdin |
| `WS` | `/api/servers/{id}/stats` | Statistik live |
| `GET/PUT/DELETE` | `/api/servers/{id}/files` | File manager |
| `POST` | `/api/servers/{id}/backups` | Buat cadangan |
| `POST` | `/api/backups/{id}/restore` | Pulihkan |
| `GET` | `/api/host/resources` | Resource host nyata |

---

## Pengembangan

```bash
# Terminal 1 - backend
go run ./cmd/hangar

# Terminal 2 - frontend (proxy /api + WS ke :8080)
cd web && npm install && npm run dev
```

Jalankan tes:

```bash
go test ./...
```

Tes mencakup alur auth/setup, validasi server/resource, file manager (path traversal), dan keamanan ekstraksi backup.

---

## Verifikasi alur

1. Jalankan panel, buka web, buat admin.
2. Buat server dari template.
3. Mulai server, lihat status berjalan + statistik.
4. Buka konsol, kirim perintah.
5. Buat cadangan, lihat daftar, unduh/pulihkan.

---

## Lisensi

MIT — lihat [LICENSE](./LICENSE).
