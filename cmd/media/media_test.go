package media

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestParseStickerMetadata(t *testing.T) {
	p, a := parseStickerMetadata("")
	if p != defaultStickerPack || a != defaultStickerAuthor {
		t.Errorf("empty args = (%q, %q), want (%q, %q)", p, a, defaultStickerPack, defaultStickerAuthor)
	}

	p, a = parseStickerMetadata("MyPack | MyAuthor")
	if p != "MyPack" || a != "MyAuthor" {
		t.Errorf("pipe args = (%q, %q), want (MyPack, MyAuthor)", p, a)
	}

	p, a = parseStickerMetadata("OnlyPack")
	if p != "OnlyPack" || a != defaultStickerAuthor {
		t.Errorf("single arg = (%q, %q), want (OnlyPack, %q)", p, a, defaultStickerAuthor)
	}
}

func TestBuildStickerExif(t *testing.T) {
	exif := buildStickerExif("PackTest", "AuthorTest")
	if len(exif) <= 22 {
		t.Fatalf("exif too short: %d", len(exif))
	}
	jsonLen := binary.LittleEndian.Uint32(exif[14:18])
	if int(jsonLen) != len(exif)-22 {
		t.Errorf("header JSON length = %d, actual payload = %d", jsonLen, len(exif)-22)
	}
	if !bytes.Contains(exif[22:], []byte(`"PackTest"`)) || !bytes.Contains(exif[22:], []byte(`"AuthorTest"`)) {
		t.Errorf("exif payload missing metadata: %s", string(exif[22:]))
	}
}

func TestClassifyDocMedia(t *testing.T) {
	tests := []struct {
		mime string
		file string
		want string
	}{
		{"image/jpeg", "foto.jpg", "image"},
		{"image/png", "hd.png", "image"},
		{"application/octet-stream", "liburan.PNG", "image"},
		{"video/mp4", "clip.mp4", "video"},
		{"application/octet-stream", "anime_hd.mkv", "video"},
		{"video/quicktime", "story.mov", "video"},
		{"audio/mpeg", "lagu.mp3", "audio"},
		{"application/pdf", "laporan.pdf", ""},
	}
	for _, tc := range tests {
		if got := classifyDocMedia(tc.mime, tc.file); got != tc.want {
			t.Errorf("classifyDocMedia(%q, %q) = %q, want %q", tc.mime, tc.file, got, tc.want)
		}
	}
}
