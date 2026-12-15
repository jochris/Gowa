package owner_test

import (
	"gowa/cmd/owner/sw"
	"testing"
)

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
		if got := sw.ClassifyDocMedia(tc.mime, tc.file); got != tc.want {
			t.Errorf("classifyDocMedia(%q, %q) = %q, want %q", tc.mime, tc.file, got, tc.want)
		}
	}
}
