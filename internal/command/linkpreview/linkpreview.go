package linkpreview

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	_ "image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gowa/internal/command"
	"gowa/internal/util"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waE2E"
	"google.golang.org/protobuf/proto"
)

// MenuThumbnail is the high-resolution JPEG uploaded once as the menu
// link preview HQ thumbnail.
//
//go:embed assets/menu-thumb.jpg.b64
var menuThumbnailB64 string

var MenuThumbnail = decodeThumbnail(menuThumbnailB64)

// MenuThumbnailSmall is the inline JPEG fallback embedded directly in
// the message while the HQ thumbnail downloads.
//
//go:embed assets/menu-thumb-small.jpg.b64
var menuThumbnailSmallB64 string

var MenuThumbnailSmall = decodeThumbnail(menuThumbnailSmallB64)

func decodeThumbnail(encoded string) []byte {
	decoded, err := base64.StdEncoding.DecodeString(strings.Join(strings.Fields(encoded), ""))
	if err != nil {
		return nil
	}
	return decoded
}

// HQThumbnail is an uploaded link-preview thumbnail. WhatsApp renders
// the large preview card only when these fields are present; the inline
// JPEGThumbnail alone renders the small card.
type HQThumbnail struct {
	DirectPath string
	SHA256     []byte
	EncSHA256  []byte
	MediaKey   []byte
	Width      uint32
	Height     uint32
	Timestamp  int64
}

// LinkPreview describes the preview card attached to a text reply.
// URL must appear in the message text for WhatsApp to render the card.
// BuildLinkPreviewMessage puts it on the leading line, which WhatsApp
// hides when it matches MatchedText, so the visible text stays clean.
type LinkPreview struct {
	URL         string
	Title       string
	Description string
	// Thumbnail is the high-resolution source uploaded as HQ thumbnail.
	Thumbnail []byte
	// InlineThumbnail is the small JPEG embedded in the message.
	// Falls back to Thumbnail when empty.
	InlineThumbnail []byte
	// HQ is filled by Reply after upload/cache lookup.
	HQ *HQThumbnail
}

// BuildLinkPreviewMessage builds an ExtendedTextMessage carrying a link
// preview card. It is split from sending so it can be unit tested.
func BuildLinkPreviewMessage(text string, preview LinkPreview, contextInfo *waProto.ContextInfo) *waProto.Message {
	if preview.URL != "" && !strings.Contains(text, preview.URL) {
		// WhatsApp only renders the preview card when the matched URL is
		// present in the text, but it hides a leading line that equals
		// MatchedText. Prepending keeps the card without showing the raw
		// URL in the visible menu text. The URL still exists in the raw
		// message, so copying the message includes it.
		text = preview.URL + "\n" + strings.TrimSpace(text)
	}

	ext := &waProto.ExtendedTextMessage{
		Text:        proto.String(text),
		ContextInfo: contextInfo,
	}
	if preview.URL != "" {
		ext.MatchedText = proto.String(preview.URL)
		ext.PreviewType = waProto.ExtendedTextMessage_IMAGE.Enum()
	}
	if preview.Title != "" {
		ext.Title = proto.String(preview.Title)
	}
	if preview.Description != "" {
		ext.Description = proto.String(preview.Description)
	}
	inline := preview.InlineThumbnail
	if len(inline) == 0 {
		inline = preview.Thumbnail
	}
	if len(inline) > 0 {
		ext.JPEGThumbnail = inline
	}
	if hq := preview.HQ; hq != nil && hq.DirectPath != "" {
		ext.ThumbnailDirectPath = proto.String(hq.DirectPath)
		ext.ThumbnailSHA256 = hq.SHA256
		ext.ThumbnailEncSHA256 = hq.EncSHA256
		ext.MediaKey = hq.MediaKey
		if hq.Timestamp > 0 {
			ext.MediaKeyTimestamp = proto.Int64(hq.Timestamp)
		}
		if hq.Width > 0 {
			ext.ThumbnailWidth = proto.Uint32(hq.Width)
		}
		if hq.Height > 0 {
			ext.ThumbnailHeight = proto.Uint32(hq.Height)
		}
	}

	return &waProto.Message{ExtendedTextMessage: ext}
}

// ReplyWithLinkPreview replies quoting the triggering message, with a
// link preview card attached. The HQ thumbnail is uploaded once and
// cached on disk; on upload failure the reply still goes out with the
// inline thumbnail only.
func Reply(c *command.Context, text string, preview LinkPreview) error {
	if len(preview.Thumbnail) > 0 && preview.HQ == nil {
		hq, err := ensureHQThumbnail(c, preview.Thumbnail)
		if err != nil {
			util.Warn("LinkPreview", "Upload HQ thumbnail gagal, pakai inline saja: %v", err)
		} else {
			preview.HQ = hq
		}
	}

	var participant *string
	if c.IsGroup {
		p := c.Event.Info.Sender.ToNonAD().String()
		participant = proto.String(p)
	}

	msg := BuildLinkPreviewMessage(text, preview, &waProto.ContextInfo{
		StanzaID:      proto.String(c.Event.Info.ID),
		Participant:   participant,
		QuotedMessage: c.Event.Message,
	})

	return c.SendInternal(c.Chat, msg)
}

// ensureHQThumbnail returns the uploaded HQ thumbnail for the given
// image bytes, from the persistent cache when available.
func ensureHQThumbnail(c *command.Context, data []byte) (*HQThumbnail, error) {
	sum := sha256.Sum256(data)
	key := hex.EncodeToString(sum[:])

	cachePath := linkPreviewCachePath(c)
	if hq, err := LoadHQThumbnailCache(cachePath, key); err == nil && hq != nil {
		return hq, nil
	}

	resp, err := c.UploadMedia(data, whatsmeow.MediaLinkThumbnail, "thumbnail link preview", 60*time.Second)
	if err != nil {
		return nil, err
	}

	hq := &HQThumbnail{
		DirectPath: resp.DirectPath,
		SHA256:     resp.FileSHA256,
		EncSHA256:  resp.FileEncSHA256,
		MediaKey:   resp.MediaKey,
		Timestamp:  time.Now().Unix(),
	}
	if cfg, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		hq.Width = uint32(cfg.Width)
		hq.Height = uint32(cfg.Height)
	}

	if err := SaveHQThumbnailCache(cachePath, key, hq); err != nil {
		util.Warn("LinkPreview", "Gagal menyimpan cache HQ thumbnail: %v", err)
	}
	return hq, nil
}

func linkPreviewCachePath(c *command.Context) string {
	dir := "data"
	if c.Config != nil && c.Config.DBPath != "" {
		dir = filepath.Dir(c.Config.DBPath)
	}
	return filepath.Join(dir, "link-preview-cache.json")
}

type hqThumbnailCacheEntry struct {
	DirectPath string `json:"direct_path"`
	SHA256     string `json:"sha256"`
	EncSHA256  string `json:"enc_sha256"`
	MediaKey   string `json:"media_key"`
	Width      uint32 `json:"width"`
	Height     uint32 `json:"height"`
	Timestamp  int64  `json:"timestamp"`
}

var hqCacheMu sync.Mutex

func LoadHQThumbnailCache(path, key string) (*HQThumbnail, error) {
	hqCacheMu.Lock()
	defer hqCacheMu.Unlock()

	entries, err := readHQThumbnailCache(path)
	if err != nil {
		return nil, err
	}
	entry, ok := entries[key]
	if !ok || entry.DirectPath == "" {
		return nil, nil
	}
	decode := func(s string) []byte {
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil
		}
		return b
	}
	hq := &HQThumbnail{
		DirectPath: entry.DirectPath,
		SHA256:     decode(entry.SHA256),
		EncSHA256:  decode(entry.EncSHA256),
		MediaKey:   decode(entry.MediaKey),
		Width:      entry.Width,
		Height:     entry.Height,
		Timestamp:  entry.Timestamp,
	}
	if len(hq.MediaKey) == 0 || len(hq.SHA256) == 0 || len(hq.EncSHA256) == 0 {
		return nil, nil
	}
	return hq, nil
}

func SaveHQThumbnailCache(path, key string, hq *HQThumbnail) error {
	hqCacheMu.Lock()
	defer hqCacheMu.Unlock()

	entries, err := readHQThumbnailCache(path)
	if err != nil {
		entries = map[string]hqThumbnailCacheEntry{}
	}
	entries[key] = hqThumbnailCacheEntry{
		DirectPath: hq.DirectPath,
		SHA256:     base64.StdEncoding.EncodeToString(hq.SHA256),
		EncSHA256:  base64.StdEncoding.EncodeToString(hq.EncSHA256),
		MediaKey:   base64.StdEncoding.EncodeToString(hq.MediaKey),
		Width:      hq.Width,
		Height:     hq.Height,
		Timestamp:  hq.Timestamp,
	}

	raw, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.tmp-%d", path, os.Getpid())
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readHQThumbnailCache(path string) (map[string]hqThumbnailCacheEntry, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	entries := map[string]hqThumbnailCacheEntry{}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	return entries, nil
}
