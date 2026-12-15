package command_test

import (
	"gowa/internal/command/linkpreview"
	"strings"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waE2E"
)

func TestBuildLinkPreviewMessage(t *testing.T) {
	preview := linkpreview.LinkPreview{
		URL:         "https://github.com/jochris/Gowa",
		Title:       "Gowa",
		Description: "WhatsApp bot",
		Thumbnail:   linkpreview.MenuThumbnail,
	}

	msg := linkpreview.BuildLinkPreviewMessage("*GOWA - Command List*", preview, nil)
	ext := msg.GetExtendedTextMessage()
	if ext == nil {
		t.Fatal("expected ExtendedTextMessage")
	}
	// The URL goes on the leading line only: WhatsApp hides that line
	// when it matches MatchedText, keeping the visible menu clean, and
	// the URL must not trail at the end of the text.
	if !strings.HasPrefix(ext.GetText(), preview.URL+"\n") {
		t.Errorf("text must start with the preview URL line, got %q", ext.GetText())
	}
	if strings.HasSuffix(strings.TrimSpace(ext.GetText()), preview.URL) {
		t.Errorf("URL must not appear at the end of the text, got %q", ext.GetText())
	}
	if strings.Count(ext.GetText(), preview.URL) != 1 {
		t.Errorf("URL must appear exactly once, got %q", ext.GetText())
	}
	if !strings.Contains(ext.GetText(), "*GOWA - Command List*") {
		t.Errorf("menu text missing, got %q", ext.GetText())
	}
	if ext.GetMatchedText() != preview.URL {
		t.Errorf("matchedText = %q, want %q", ext.GetMatchedText(), preview.URL)
	}
	if ext.GetTitle() != preview.Title || ext.GetDescription() != preview.Description {
		t.Errorf("title/description = %q/%q", ext.GetTitle(), ext.GetDescription())
	}
	if ext.GetPreviewType() != waProto.ExtendedTextMessage_IMAGE {
		t.Errorf("previewType = %v, want IMAGE", ext.GetPreviewType())
	}
	if len(ext.GetJPEGThumbnail()) == 0 {
		t.Error("expected JPEG thumbnail bytes")
	}
	if ext.GetJPEGThumbnail()[0] != 0xFF || ext.GetJPEGThumbnail()[1] != 0xD8 {
		t.Error("thumbnail is not a JPEG")
	}
}

func TestBuildLinkPreviewMessageKeepsExistingURL(t *testing.T) {
	url := "https://github.com/jochris/Gowa"
	msg := linkpreview.BuildLinkPreviewMessage("lihat "+url, linkpreview.LinkPreview{URL: url}, nil)
	text := msg.GetExtendedTextMessage().GetText()
	if strings.Count(text, url) != 1 {
		t.Errorf("URL duplicated in %q", text)
	}
}

func TestBuildLinkPreviewMessageHQThumbnail(t *testing.T) {
	preview := linkpreview.LinkPreview{
		URL:             "https://github.com/jochris/Gowa",
		Title:           "Gowa",
		Thumbnail:       linkpreview.MenuThumbnail,
		InlineThumbnail: linkpreview.MenuThumbnailSmall,
		HQ: &linkpreview.HQThumbnail{
			DirectPath: "/v/t62.36145-24/test",
			SHA256:     []byte{1, 2, 3},
			EncSHA256:  []byte{4, 5, 6},
			MediaKey:   []byte{7, 8, 9},
			Width:      1200,
			Height:     630,
			Timestamp:  1700000000,
		},
	}
	ext := linkpreview.BuildLinkPreviewMessage("menu", preview, nil).GetExtendedTextMessage()
	if ext.GetThumbnailDirectPath() != preview.HQ.DirectPath {
		t.Errorf("thumbnailDirectPath = %q", ext.GetThumbnailDirectPath())
	}
	if string(ext.GetThumbnailSHA256()) != string(preview.HQ.SHA256) ||
		string(ext.GetThumbnailEncSHA256()) != string(preview.HQ.EncSHA256) ||
		string(ext.GetMediaKey()) != string(preview.HQ.MediaKey) {
		t.Error("HQ hash/media key fields not copied")
	}
	if ext.GetThumbnailWidth() != 1200 || ext.GetThumbnailHeight() != 630 {
		t.Errorf("thumbnail size = %dx%d", ext.GetThumbnailWidth(), ext.GetThumbnailHeight())
	}
	if ext.GetMediaKeyTimestamp() != preview.HQ.Timestamp {
		t.Errorf("mediaKeyTimestamp = %d", ext.GetMediaKeyTimestamp())
	}
	if len(ext.GetJPEGThumbnail()) != len(linkpreview.MenuThumbnailSmall) {
		t.Error("inline thumbnail must be the small fallback")
	}
}

func TestHQThumbnailCacheRoundTrip(t *testing.T) {
	path := t.TempDir() + "/link-preview-cache.json"
	hq := &linkpreview.HQThumbnail{
		DirectPath: "/v/test",
		SHA256:     []byte{1},
		EncSHA256:  []byte{2},
		MediaKey:   []byte{3},
		Width:      1200,
		Height:     630,
		Timestamp:  1700000000,
	}
	if err := linkpreview.SaveHQThumbnailCache(path, "abc", hq); err != nil {
		t.Fatal(err)
	}
	got, err := linkpreview.LoadHQThumbnailCache(path, "abc")
	if err != nil || got == nil {
		t.Fatalf("load = %v, %v", got, err)
	}
	if got.DirectPath != hq.DirectPath || got.Width != hq.Width || string(got.MediaKey) != string(hq.MediaKey) {
		t.Errorf("round trip mismatch: %+v", got)
	}
	miss, err := linkpreview.LoadHQThumbnailCache(path, "tidak-ada")
	if err != nil || miss != nil {
		t.Errorf("cache miss = %v, %v", miss, err)
	}
}
