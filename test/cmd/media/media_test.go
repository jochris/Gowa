package media_test

import (
	"bytes"
	"encoding/binary"
	"gowa/cmd/media/sticker"
	"testing"
)

func TestParseStickerMetadata(t *testing.T) {
	p, a := sticker.ParseStickerMetadata("")
	if p != sticker.DefaultStickerPack || a != sticker.DefaultStickerAuthor {
		t.Errorf("empty args = (%q, %q), want (%q, %q)", p, a, sticker.DefaultStickerPack, sticker.DefaultStickerAuthor)
	}

	p, a = sticker.ParseStickerMetadata("MyPack | MyAuthor")
	if p != "MyPack" || a != "MyAuthor" {
		t.Errorf("pipe args = (%q, %q), want (MyPack, MyAuthor)", p, a)
	}

	p, a = sticker.ParseStickerMetadata("OnlyPack")
	if p != "OnlyPack" || a != sticker.DefaultStickerAuthor {
		t.Errorf("single arg = (%q, %q), want (OnlyPack, %q)", p, a, sticker.DefaultStickerAuthor)
	}
}

func TestBuildStickerExif(t *testing.T) {
	exif := sticker.BuildStickerExif("PackTest", "AuthorTest")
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
