<div align="center">

# Gowa

Modular and high-performance WhatsApp bot written in Go.

[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)
[![Library](https://img.shields.io/badge/Library-whatsmeow-25D366?style=flat-square&logo=whatsapp&logoColor=white)](https://github.com/tulir/whatsmeow)
[![Database](https://img.shields.io/badge/Database-SQLite%20(Pure%20Go)-003B57?style=flat-square&logo=sqlite&logoColor=white)](https://modernc.org/sqlite)
[![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20macOS%20%7C%20Windows-555555?style=flat-square&logo=linux&logoColor=white)](https://golang.org)
[![License](https://img.shields.io/badge/License-MIT-blue?style=flat-square)](LICENSE)

</div>

---

## Daftar Isi

- [Tentang Proyek](#tentang-proyek)
- [Fitur Utama](#fitur-utama)
- [Struktur Direktori](#struktur-direktori)
- [Daftar Perintah](#daftar-perintah)
- [Panduan Instalasi](#panduan-instalasi)
- [Konfigurasi](#konfigurasi)
- [Pengembangan](#pengembangan)
- [Lisensi](#lisensi)

---

## Tentang Proyek

**Gowa** adalah bot WhatsApp berbasis Go yang dirancang dengan fokus pada efisiensi resource, stabilitas eksekusi di grup dengan volume chat tinggi, serta kemudahan modularitas kode. Menggunakan library [whatsmeow](https://github.com/tulir/whatsmeow) sebagai antarmuka protokol WhatsApp dan driver SQLite murni (`modernc.org/sqlite`) yang tidak memerlukan toolchain CGO.

Respon perintah menggunakan format teks minimalis tanpa dekorasi berlebihan, memudahkan pembacaan pesan dan meminimalkan ukuran payload jaringan.

---

## Fitur Utama

- **Autentikasi Pairing Code**: Mendukung login akun menggunakan kode pairing 8-digit ke nomor telepon tanpa memerlukan pemindaian QR code.
- **Arsitektur Modular**: Perintah diorganisir dalam paket-paket terpisah (`cmd/<kategori>/`) dan didaftarkan otomatis melalui mekanisme `init()`.
- **Manajemen Beban & Concurrency**:
  - Filter prefix berbasis byte check untuk mengabaikan chat non-perintah secara instan.
  - Bounded worker pool untuk membatasi jumlah goroutine konkruen saat lalu lintas pesan tinggi.
  - Pre-warming cache informasi grup dan daftar anggota saat inisialisasi awal.
- **Penyimpanan SQLite Pure-Go**: Berjalan tanpa dependensi CGO dengan konfigurasi Write-Ahead Logging (WAL) dan in-memory page cache.
- **Mode Operasi (Self / Public)**: Bot dapat diatur untuk melayani publik atau hanya merespon nomor pemilik (owner).
- **Eksekusi Perintah Shell**: Mendukung eksekusi perintah terminal sistem secara langsung oleh owner terotorisasi.
- **Diagnostik Sistem**: Menyediakan pemantauan real-time status memori proses (RSS, Go Alloc, GC) dan informasi perangkat server.

---

## Struktur Direktori

```text
.
├── cmd/                          # Modul perintah aplikasi
│   ├── general/                  # Perintah umum (get, getpp, ip, menu, ping, stalk, tourl)
│   ├── group/                    # Perintah manajemen grup (hidetag, tagall, kick, add, promote, demote, group, linkgc, infogc, welcome)
│   ├── jadibot/                  # Perintah sub-bot multi-sesi (jadibot, stopjadibot, listjadibot)
│   ├── media/                    # Perintah pengolahan media (play, sticker, wm, toimg/tovid)
│   ├── owner/                    # Perintah khusus owner (exec, mode, vacuum)
│   ├── system/                   # Perintah diagnosa sistem (os, rss)
│   ├── loader.go                 # Loader registrasi paket perintah
│   └── version.go                # Definisi versi aplikasi
├── internal/                     # Komponen internal bot
│   ├── bot/                      # Engine bot, event handler, dan worker pool
│   ├── command/                  # Struct context, cache, dan command registry
│   ├── storage/                  # Konfigurasi JSON dan database SQLite
│   └── util/                     # Logger, HTTP anti-SSRF, dan diagnostik sistem
├── config.example.json           # Template konfigurasi utama
├── go.mod                        # Definisi modul Go
├── go.sum                        # Checksum dependensi
└── main.go                       # Entry point aplikasi
```

---

## Daftar Perintah

| Kategori | Perintah | Alias | Akses | Deskripsi |
| :--- | :--- | :--- | :---: | :--- |
| **Media** | `.play` | `.song`, `.ytplay` | Publik | Mencari dan memutar audio / lagu dari YouTube |
| **Media** | `.sticker` | `.s`, `.stiker` | Publik | Mengubah foto, video singkat, GIF, atau stiker menjadi stiker WhatsApp |
| **Media** | `.wm` | `.take` | Publik | Mengubah watermark / metadata (pack & author) stiker WhatsApp |
| **Media** | `.toimg/tovid` | `.toimg`, `.tovid`, `.tovideo`, `.toimage` | Publik | Mengubah stiker statis menjadi gambar atau stiker animasi menjadi video |
| **Media** | `.sw` | `.upsw`, `.story`, `.status` | Owner / Sub-Bot Owner | Upload Status WhatsApp HD (anti-burik) via foto, video, dokumen foto/video, audio, atau teks |
| **General** | `.tourl` | `.upload`, `.up`, `.tolunee` | Publik | Upload media WhatsApp atau URL file langsung ke direct.lunee.lol |
| **General** | `.stalk` | `.infor`, `.whois`, `.profile` | Publik | Stalk profil WhatsApp lengkap (Info, LID, Bio, Devices, Bisnis) via reply, tag, atau nomor |
| **General** | `.get` | `.fetch` | Publik | HTTP downloader & media converter via URL langsung atau reply |
| **General** | `.ip` | `.geoip`, `.whoisip` | Publik | Pelacakan informasi lokasi, ISP, dan tipe jaringan IP/domain via argumen atau reply |
| **General** | `.getpp` | `.pp`, `.avatar` | Publik | Mengambil foto profil WhatsApp via reply, tag, nomor, atau profil sendiri |
| **General** | `.menu` | `.help` | Publik | Menampilkan daftar seluruh perintah yang tersedia |
| **General** | `.ping` | `.p` | Publik | Menampilkan latensi dan durasi aktif bot |
| **General** | Reaksi `❌` | `delete_reaction` | Publik / Admin | Menghapus pesan bot atau pesan grup (admin/owner) via reaksi emoji |
| **Group** | `.hidetag` | `.ht`, `.h` | Admin / Owner | Mention seluruh anggota grup secara tersembunyi |
| **Group** | `.tagall` | `.everyone`, `.all` | Admin / Owner | Mention seluruh anggota grup dengan daftar bernomor |
| **Group** | `.kick` | `.remove` | Admin / Owner | Mengeluarkan anggota dari grup via reply, tag, atau nomor |
| **Group** | `.add` | - | Admin / Owner | Menambahkan anggota ke grup via nomor HP |
| **Group** | `.promote` | `.jadiadmin` | Admin / Owner | Menaikkan anggota menjadi admin grup |
| **Group** | `.demote` | `.unadmin` | Admin / Owner | Menurunkan admin menjadi anggota biasa |
| **Group** | `.group` | `.gc`, `.grup` | Admin / Owner | Atur grup: `open`, `close`, `lock`, `unlock`, `name`, `desc`, `pp` |
| **Group** | `.linkgc` | `.linkgrup`, `.invite`, `.revoke` | Admin / Owner | Ambil atau reset link undangan grup |
| **Group** | `.infogc` | `.groupinfo`, `.gcinfo` | Publik | Menampilkan informasi lengkap grup saat ini |
| **Group** | `.welcome` | `.setwelcome`, `.goodbye` | Admin / Owner | Aktifkan/atur pesan sambutan anggota masuk & keluar grup |
| **JadiBot** | `.jadibot` | `.serbot`, `.pairbot` | Publik / Owner | Membuat sub-bot baru via kode pairing 8-digit dengan semua perintah bot |
| **JadiBot** | `.stopjadibot` | `.stopbot`, `.delbot` | Pemilik Sub-Bot / Owner | Menghentikan sub-bot aktif dan menghapus file sesinya |
| **JadiBot** | `.listjadibot` | `.listbot`, `.subbots` | Publik | Menampilkan daftar seluruh sub-bot yang sedang aktif beserta statusnya |
| **System** | `.os` | `.infoserver`, `.server` | Publik | Menampilkan spesifikasi hardware, OS, CPU load, dan uptime |
| **System** | `.rss` | `.ram`, `.mem` | Publik | Menampilkan alokasi memori runtime Go dan RSS proses |
| **Owner** | `.vacuum` | `.clean` | Owner | Optimalisasi database SQLite (WAL checkpoint) dan pembebasan RAM OS |
| **Owner** | `.self/public` | `.self`, `.public` | Owner | Mengubah mode operasi bot (Self / Public) |
| **Owner** | `$ <command>` | - | Owner | Menjalankan perintah shell bash pada server |

---

## Panduan Instalasi

### Prasyarat

- Go versi 1.27 atau yang lebih baru (sesuai `go.mod`).
- Sistem operasi Linux, macOS, atau Windows.
- Akses terminal atau shell.
- `ffmpeg`, `ffprobe`, dan `webpmux` (wajib untuk perintah kategori `media`: `.play`, `.sticker`, `.wm`, `.toimg`/`.tovid`).

### 1. Kloning Repositori

```bash
git clone https://github.com/jochris/Gowa.git
cd Gowa
```

### 2. Unduh Dependensi & Kompilasi

```bash
go mod tidy
go build -o gowa .
```

### 3. Tautkan Akun WhatsApp

Jalankan binary dengan menyertakan nomor telepon yang ingin digunakan (gunakan format kode negara tanpa simbol `+`):

```bash
./gowa -phone 6281234567890
```

Terminal akan menampilkan kode pairing 8 digit. Masukkan kode tersebut pada aplikasi WhatsApp:
1. Buka **Pengaturan** WhatsApp.
2. Pilih **Perangkat Tertaut** > **Tautkan Perangkat**.
3. Pilih opsi **Tautkan dengan nomor telepon saja**.
4. Masukkan kode 8 digit yang muncul di terminal.

Setelah berhasil terhubung, sesi akan tersimpan secara otomatis di `data/gowa.db`.

### 4. Menjalankan di Latar Belakang

Untuk menjalankan aplikasi secara terus-menerus sebagai background service pada Linux:

```bash
nohup ./gowa > gowa.log 2>&1 &
```

---

## Konfigurasi

Aplikasi membaca konfigurasi dari berkas `config.json` (berkas ini diabaikan oleh Git untuk menjaga kerahasiaan API key dan nomor telepon). Anda dapat menyalin `config.example.json` menjadi `config.json`, atau membiarkan aplikasi membuat berkas default secara otomatis saat pertama kali dijalankan.

Contoh `config.json`:

```json
{
  "bot_name": "Gowa",
  "prefix": ".",
  "db_path": "data/gowa.db",
  "phone_number": "6281234567890",
  "log_level": "INFO",
  "is_public": true,
  "owner_numbers": [
    "6281234567890"
  ],
  "ignore_offline": true,
  "delete_reaction": "❌",
  "lunee_api_key": "",
  "ytdl_api_key": ""
}
```

### Parameter Konfigurasi

| Parameter | Tipe Data | Default | Keterangan |
| :--- | :--- | :--- | :--- |
| `bot_name` | String | `"Gowa"` | Nama identitas bot |
| `prefix` | String | `"."` | Karakter awalan untuk pemanggilan perintah |
| `db_path` | String | `"data/gowa.db"` | Path penyimpanan berkas database SQLite |
| `phone_number` | String | `""` | Nomor telepon untuk inisialisasi pairing code |
| `log_level` | String | `"INFO"` | Tingkat logging terminal (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `is_public` | Boolean | `true` | `true` untuk merespon semua user, `false` untuk mode owner-only |
| `owner_numbers` | Array | `[]` | Daftar nomor telepon yang memiliki hak akses perintah owner |
| `ignore_offline` | Boolean | `true` | Abaikan pesan/event lama saat sinkronisasi offline |
| `delete_reaction` | String | `"❌"` | Emoji reaksi untuk memicu penghapusan pesan |
| `lunee_api_key` | String | `""` | API key untuk `.tourl` (juga dapat diisi via env `LUNEE_API_KEY`) |
| `ytdl_api_key` | String | `""` | API key downloader untuk `.play` (juga dapat diisi via env `YTDL_API_KEY`) |
| `max_subbots` | Integer | `10` | Batas maksimum sub-bot (`jadibot`) yang dapat aktif bersamaan |

---

## Pengembangan

### Menambahkan Perintah Baru

Untuk menambahkan perintah baru, buat berkas Go pada direktori kategori yang sesuai (`cmd/<kategori>/`).

Contoh pembuatan `cmd/general/uptime.go`:

```go
package general

import (
	"fmt"
	"time"

	"gowa/internal/command"
)

var startTime = time.Now()

func init() {
	command.Register(&command.Command{
		Name:    "uptime",
		Cmd:     "uptime",
		Categ:   "general",
		Desc:    "Menampilkan durasi aktif aplikasi",
		Alias:   []string{"up"},
		Execute: handleUptime,
	})
}

func handleUptime(ctx *command.Context) error {
	duration := time.Since(startTime).Truncate(time.Second)
	return ctx.Reply(fmt.Sprintf("Uptime: %s", duration.String()))
}
```

Jika menambahkan folder kategori baru (misalnya `cmd/tools/`), tambahkan impor modul pada [`cmd/loader.go`](cmd/loader.go):

```go
import (
	_ "gowa/cmd/general"
	_ "gowa/cmd/owner"
	_ "gowa/cmd/system"
	_ "gowa/cmd/tools"
)
```

Perintah baru akan terdaftar secara otomatis ke dalam registry dan tampil pada daftar `.menu`.

---

## Lisensi

Proyek ini dilisensikan di bawah lisensi [MIT](LICENSE).
