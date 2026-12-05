# Arsitektur Hangar

Dokumen ini menjelaskan cara kerja Hangar: komponen, alur permintaan, siklus hidup server, model keamanan, dan struktur data. Untuk instalasi dan penggunaan, lihat [README](../README.md).

---

## Gambaran umum

Hangar adalah satu binary Go yang menyajikan UI React hasil build (di-embed dengan `go:embed`) sekaligus API HTTP dan WebSocket. Panel tidak menjalankan container sendiri di dalam container; ia memakai Docker Engine milik host melalui socket. Setiap server pengguna menjadi container terpisah yang dibatasi resource dan jaringannya.

```mermaid
flowchart LR
    U[Browser<br/>React + Vite] -->|HTTP /api| API[API Go<br/>chi + middleware]
    U <-->|WebSocket<br/>console, stats| API
    API --> STORE[(SQLite<br/>hangar.db)]
    API --> FS[(DATA_DIR<br/>volumes, backups, templates)]
    API -->|Docker Engine API| DOCKER[Docker daemon host]
    DOCKER --> S1[hangar-srv_a<br/>container terisolasi]
    DOCKER --> S2[hangar-srv_b<br/>container terisolasi]
    DOCKER --> NET[bridge privat per server]
    S1 --> V1[(volume server a)]
    S2 --> V2[(volume server b)]
```

Prinsip utama:

- **Satu proses, satu binary.** Tidak ada worker, queue, Redis, atau database eksternal.
- **Host Docker adalah satu-satunya dependensi runtime** selain filesystem.
- **Data pengguna tidak pernah masuk ke image.** Semua state berada di `DATA_DIR`.
- **Container server tidak pernah menerima socket Docker** atau akses ke volume server lain.

---

## Komponen

| Paket | Tanggung jawab |
|---|---|
| `cmd/hangar` | Entry point, parsing flag/env, tuning memori, graceful shutdown. |
| `internal/config` | Konfigurasi dari env/flag dan penentuan path di `DATA_DIR`. |
| `internal/db` | SQLite pure-Go (`modernc.org/sqlite`), migrasi, dan query. |
| `internal/auth` | Hash argon2id, pembuatan/validasi sesi, peran admin/user. |
| `internal/host` | Pembacaan CPU, RAM, dan disk host via `gopsutil/v4`. |
| `internal/templatelib` | Template YAML bawaan (embed) + override dari `DATA_DIR/templates`. |
| `internal/engine` | Klien Docker Engine resmi: container, network, stats, logs, attach. |
| `internal/fsmgr` | File manager yang dikurung pada satu volume, aman dari traversal/symlink. |
| `internal/backup` | Pembuatan dan ekstraksi arsip `tar.gz` dengan validasi path. |
| `internal/api` | Router chi, handler HTTP/WebSocket, validasi, middleware keamanan. |
| `web` | UI React + TypeScript + Tailwind; build di-embed ke binary. |

---

## Alur permintaan

### HTTP

1. Request masuk melalui middleware: security headers, pemeriksaan origin untuk metode yang mengubah state, lalu routing.
2. Endpoint publik: `/api/health`, `/api/setup`, `/api/login`, `/api/logout`.
3. Endpoint terautentikasi memakai cookie sesi `hangar_session` (HttpOnly, SameSite=Lax). Sesi disimpan di SQLite dengan masa berlaku 7 hari.
4. Endpoint admin (manajemen pengguna) memakai middleware tambahan `requireAdmin`.
5. Respons JSON; error memakai status HTTP yang sesuai dan pesan berbahasa Indonesia.

### WebSocket

- `/api/servers/{id}/console` — mengirim tail log (300 baris), lalu attach ke stdin/stdout/stderr container.
- `/api/servers/{id}/stats` — mengirim snapshot statistik setiap ±1,5 detik hingga klien terputus.

Keduanya memeriksa origin, sesi, dan kepemilikan server sebelum upgrade. Setelah koneksi ditutup, panel menjadwalkan `debug.FreeOSMemory()` (debounce 2 detik) agar memori kembali rendah.

---

## Siklus hidup server

```mermaid
stateDiagram-v2
    [*] --> stopped: dibuat dari template
    stopped --> running: start
    running --> stopped: stop
    running --> running: restart
    running --> stopped: kill
    stopped --> [*]: hapus
    running --> [*]: hapus (container dihentikan)
```

Saat `start`:

1. Validasi resource: total CPU/RAM yang dialokasikan semua server tidak boleh melebihi kapasitas host.
2. Pastikan network privat `hangar-<id>` dan volume `DATA_DIR/volumes/<id>` ada.
3. Buat container dengan spec keamanan (lihat di bawah).
4. Jalankan container dan simpan status di SQLite.

Saat `stop`/`kill`, panel menghentikan container tetapi mempertahankan volume. Saat `delete`, container, network, volume, dan data backup terkait dibersihkan sesuai alur handler.

---

## Isolasi container

Setiap container server dibuat dengan:

| Kontrol | Nilai |
|---|---|
| User | `1000:1000` (non-root) |
| Capabilities | `drop: ALL` |
| Privilege | `no-new-privileges:true` |
| CPU | batas per server (mis. `0.5` core) |
| Memori | batas per server, swap dimatikan |
| PID | batas per server (mis. `64`) |
| Jaringan | bridge privat per server |
| Mount | hanya volume milik server itu |
| Docker socket | tidak pernah di-mount |
| Root filesystem | writable, atau read-only bila template memintanya |

Panel hanya memberi label internal (`hangar.managed=true`, ID server) untuk memudahkan pembersihan. Container pengguna tidak memiliki akses ke API panel, database, atau data server lain.

---

## Data dan konfigurasi

```
DATA_DIR/
├── hangar.db              # user, sesi, server, backup, aktivitas
├── volumes/<server-id>/   # satu-satunya mount container
├── backups/<server-id>/   # arsip tar.gz
└── templates/*.yaml       # template kustom (opsional)
```

Konfigurasi hanya melalui environment variable atau flag:

| Env | Flag | Default |
|---|---|---|
| `HANGAR_ADDR` | `--addr` | `:8080` |
| `HANGAR_DATA_DIR` | `--data-dir` | `./data` |
| `DOCKER_HOST` | `--docker-host` | otomatis |
| `HANGAR_SECURE_COOKIE` | `--secure-cookie` | `false` |
| `HANGAR_ADMIN_USER` | — | — |
| `HANGAR_ADMIN_PASSWORD` | — | — |

Tidak ada file konfigurasi wajib dan tidak ada state di luar `DATA_DIR`.

---

## Keamanan

- **Autentikasi:** argon2id, sesi 256-bit acak, cookie HttpOnly + SameSite=Lax, opsi Secure.
- **Otorisasi:** peran admin/user; endpoint pengguna dibatasi untuk admin.
- **CSRF:** pemeriksaan header `Origin` untuk request non-GET dan WebSocket.
- **Path traversal:** file manager dan ekstraksi backup menolak segmen `..`, path absolut, serta symlink yang keluar dari root volume.
- **Validasi input:** nama server, username, password, env, port, CPU, RAM, dan PID dibatasi sebelum menyentuh Docker.
- **Resource exhaustion:** permintaan alokasi melebihi sisa CPU/RAM host ditolak.
- **Headers:** CSP, `X-Content-Type-Options`, `X-Frame-Options: DENY`, `Referrer-Policy`, dan `Cross-Origin-Opener-Policy`.

---

## Memori dan performa

- Target RAM idle < 100 MB.
- `debug.SetGCPercent(40)` dan `debug.SetMemoryLimit(96 MB)` dipakai bila `GOGC`/`GOMEMLIMIT` tidak diset.
- `FreeOSMemory()` dipanggil setelah sesi WebSocket terakhir ditutup (debounce 2 detik).
- Statistik host dibaca dari `gopsutil`; statistik container dari Docker stats satu kali per permintaan/poll.

---

## Pengujian

| Berkas | Cakupan |
|---|---|
| `internal/api/api_test.go` | Setup/login, CRUD server, validasi resource, traversal API, akses admin. |
| `internal/fsmgr/fsmgr_test.go` | Traversal, symlink escape, operasi file aman. |
| `internal/backup/backup_test.go` | Ekstraksi arsip berbahaya dan path traversal. |

Verifikasi end-to-end yang pernah dijalankan: setup → buat server → start → console echo → live stats → tulis/baca file → traversal ditolak → backup → restore → unduh → hapus. Alur yang sama juga diuji di dalam image Docker dengan healthcheck aktif.
