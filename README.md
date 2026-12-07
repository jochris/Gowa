<div align="center">
  <h1>Gowa</h1>
  <p>A lightweight, modular WhatsApp bot written in Go with whatsmeow and pure-Go SQLite.</p>

  <p>
    <img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go 1.27+" />
    <img src="https://img.shields.io/badge/Library-whatsmeow-25D366?style=flat-square&logo=whatsapp&logoColor=white" alt="whatsmeow" />
    <img src="https://img.shields.io/badge/Database-SQLite%20(Pure%20Go)-003B57?style=flat-square&logo=sqlite&logoColor=white" alt="SQLite Pure Go" />
    <img src="https://img.shields.io/badge/License-MIT-blue?style=flat-square" alt="MIT License" />
  </p>
</div>


## Requirements

- **Go 1.27+** (no CGO required)
- `ffmpeg`, `ffprobe`, and `webpmux` (required for media processing)

## Installation

```bash
git clone https://github.com/jochris/Gowa.git
cd Gowa
go mod tidy
go build -o gowa .
```

Link your WhatsApp account using an 8-digit pairing code (country code without `+`):

```bash
./gowa -phone 6281234567890
```

1. Open **WhatsApp** > **Linked Devices** > **Link a Device**.
2. Select **Link with phone number instead**.
3. Enter the 8-digit code shown in the terminal.

Once paired, the session is saved to `data/gowa.db`. To run in the background:

```bash
nohup ./gowa > gowa.log 2>&1 &
```

### CLI Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `-config` | `config.json` | Path to configuration file |
| `-phone` | `""` | Phone number for initial pairing code |
| `-prefix` | `.` | Override command prefix |

## Configuration

Copy [`config.example.json`](config.example.json) to `config.json` (or run `./gowa` once to generate it automatically).

| Key | Type | Default | Description |
| :--- | :--- | :--- | :--- |
| `bot_name` | `string` | `"Gowa"` | Bot display name |
| `prefix` | `string` | `"."` | Command prefix |
| `db_path` | `string` | `"data/gowa.db"` | SQLite session database path |
| `phone_number` | `string` | `""` | Phone number for pairing |
| `log_level` | `string` | `"INFO"` | Log verbosity (`DEBUG`, `INFO`, `WARN`, `ERROR`) |
| `is_public` | `bool` | `true` | `true` for public mode, `false` for owner-only mode |
| `owner_numbers` | `string[]` | `[]` | Authorized owner phone numbers |
| `ignore_offline` | `bool` | `true` | Skip backlog messages during offline sync |
| `delete_reaction` | `string` | `"❌"` | Reaction emoji to revoke messages |
| `lunee_api_key` | `string` | `""` | API key for `.tourl` (env fallback: `LUNEE_API_KEY`) |
| `ytdl_api_key` | `string` | `""` | API key for `.play` (env fallback: `YTDL_API_KEY`) |
| `max_subbots` | `int` | `10` | Maximum concurrent sub-bot (`jadibot`) sessions |

## Testing

```bash
go test ./...
go vet ./...
```

## License

Licensed under the [MIT](LICENSE) License.
