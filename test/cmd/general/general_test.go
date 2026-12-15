package general_test

import (
	"gowa/cmd/general/get"
	"gowa/cmd/general/getpp"
	"gowa/cmd/general/ip"
	"testing"
)

func TestFindURLInText(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"cek https://example.com/a.jpg.", "https://example.com/a.jpg"},
		{"buka www.example.com/test)", "https://www.example.com/test"},
		{"domain github.com/jochris/Gowa", "https://github.com/jochris/Gowa"},
		{"tidak ada url di sini", ""},
	}
	for _, tc := range tests {
		if got := get.FindURLInText(tc.in); got != tc.want {
			t.Errorf("findURLInText(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestExtractHost(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"https://github.com/jochris/Gowa", "github.com"},
		{"cek ip 8.8.8.8 dong", "8.8.8.8"},
		{"google.com:443/path", "google.com"},
		{"   ", ""},
	}
	for _, tc := range tests {
		if got := ip.ExtractHost(tc.in); got != tc.want {
			t.Errorf("extractHost(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCleanNumber(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"0812-3456-7890", "6281234567890"},
		{"81234567890", "6281234567890"},
		{"+62 812 3456 7890", "6281234567890"},
	}
	for _, tc := range tests {
		if got := getpp.CleanNumber(tc.in); got != tc.want {
			t.Errorf("cleanNumber(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsTextContent(t *testing.T) {
	if !get.IsTextContent("application/json", []byte(`{"ok":true}`)) {
		t.Error("expected JSON to be detected as text")
	}
	if !get.IsTextContent("text/plain", []byte("hello")) {
		t.Error("expected text/plain to be detected as text")
	}
	if get.IsTextContent("application/octet-stream", []byte{0x89, 0x50, 0x4E, 0x47, 0x00, 0x01}) {
		t.Error("expected binary with NUL byte not to be detected as text")
	}
}

func TestCountryFlag(t *testing.T) {
	if got := ip.CountryFlag("ID"); got != "🇮🇩" {
		t.Errorf("countryFlag(ID) = %q, want 🇮🇩", got)
	}
	if got := ip.CountryFlag("invalid"); got != "🌐" {
		t.Errorf("countryFlag(invalid) = %q, want 🌐", got)
	}
}
