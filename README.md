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
| `anti_call` | `bool` | `true` | Automatically reject incoming calls |
| `delete_reaction` | `string` | `"❌"` | Reaction emoji to revoke messages |
| `max_subbots` | `int` | `10` | Maximum concurrent sub-bot (`jadibot`) sessions |


## Button / Interactive Message

Commands can reply with a native-flow button card using the `button.Reply` helper in `internal/command/button`. Each button has a flow `Name` (`quick_reply`, `single_select`, `cta_url`, ...) and `Params`, which the helper JSON-encodes into `buttonParamsJson`. The `id` of a `quick_reply` button or a `single_select` row is the command text dispatched when the user taps it:

```go
package owner

import (
	"gowa/internal/command"
)

func init() {
	command.Register(&command.Command{
		Name:    "examplebutton",
		Cmd:     "examplebutton",
		Categ:   "owner",
		Desc:    "Contoh tombol interactive native flow",
		Execute: handleExampleButton,
	})
}

func handleExampleButton(ctx *command.Context) error {
	prefix := ctx.BotPrefix
	if prefix == "" {
		prefix = "."
	}

	return button.Reply(ctx, 
		"Pilih salah satu bro.", // body
		"Gowa native flow",      // footer
		[]button.NativeFlowButton{
			{
				Name: "quick_reply",
				Params: map[string]any{
					"display_text": "Ping",
					"id":           prefix + "ping",
				},
			},
			{
				Name: "single_select",
				Params: map[string]any{
					"title": "Pilih Menu",
					"sections": []map[string]any{
						{
							"title": "Menu",
							"rows": []map[string]any{
								{
									"header":      "Menu",
									"title":       "Buka menu",
									"description": "Lihat daftar perintah",
									"id":          prefix + "menu",
								},
								{
									"header":      "Ping",
									"title":       "Cek ping",
									"description": "Cek kecepatan respon bot",
									"id":          prefix + "ping",
								},
							},
						},
					},
				},
			},
		},
	)
}
```

Notes:

- `button.Reply` sends the card with no header. A header is optional in the native-flow format: `BuildInteractiveMessage` accepts an `*waProto.InteractiveMessage_Header` (for example an uploaded image header) when building a custom send.
- The helper attaches the companion `<biz><interactive type="native_flow" v="1"><native_flow v="9" name="mixed"/></interactive></biz>` node to the stanza via `SendRequestExtra.AdditionalNodes`. This is required: whatsmeow only builds the `biz` node for `buttonsMessage`/`listMessage`, not for `interactiveMessage`, and without it WhatsApp silently drops the message, so the command runs without error but nothing appears in chat. The helper also wraps the message in `viewOnce` and sets `messageVersion: 1`, which WhatsApp clients need to treat the buttons as tappable.
- Button taps need no extra handling: `interactiveResponseMessage`, `buttonsResponseMessage`, `listResponseMessage`, and template button replies are parsed by the message handler and dispatched as normal command text from the same sender, so a tap on the `Ping` button above runs `.ping`.

## Testing

```bash
go test ./...
go vet ./...
```

## License

Licensed under the [MIT](LICENSE) License.
