package util_test

import (
	"errors"
	"gowa/internal/util"
	"net"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestIsRestrictedIP(t *testing.T) {
	tests := []struct {
		ip         string
		restricted bool
	}{
		{"127.0.0.1", true},
		{"127.255.255.254", true},
		{"10.0.0.1", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.169.254", true},
		{"100.64.0.1", true},
		{"0.0.0.0", true},
		{"::1", true},
		{"::", true},
		{"fc00::1", true},
		{"fe80::1", true},
		{"::ffff:127.0.0.1", true},
		{"::ffff:192.168.1.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"93.184.216.34", false},
		{"2606:4700:4700::1111", false},
	}

	for _, tc := range tests {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("failed to parse IP %q", tc.ip)
		}
		got := util.IsRestrictedIP(ip)
		if got != tc.restricted {
			t.Errorf("IsRestrictedIP(%q) = %v, want %v", tc.ip, got, tc.restricted)
		}
	}

	if !util.IsRestrictedIP(nil) {
		t.Error("IsRestrictedIP(nil) = false, want true")
	}
}

func TestValidatePublicURL(t *testing.T) {
	invalid := []string{
		"",
		"file:///etc/passwd",
		"ftp://example.com/file",
		"http://localhost/admin",
		"http://sub.localhost:8080/",
		"http://service.local/",
		"http://metadata.google.internal/",
		"http://127.0.0.1:8080/secret",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/",
		"http://192.168.1.10/",
		"http://[::1]/",
	}

	for _, raw := range invalid {
		if _, err := util.ValidatePublicURL(raw); err == nil {
			t.Errorf("ValidatePublicURL(%q) = nil error, want error", raw)
		}
	}

	valid := []string{
		"https://example.com/image.png",
		"http://8.8.8.8/",
		"https://api.ipify.org?format=json",
	}
	for _, raw := range valid {
		if _, err := util.ValidatePublicURL(raw); err != nil {
			t.Errorf("ValidatePublicURL(%q) unexpected error: %v", raw, err)
		}
	}
}

func TestSafeHTTPClientBlocksLoopback(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("secret"))
	}))
	defer ts.Close()

	client := util.SafeHTTPClient(5 * time.Second)
	resp, err := client.Get(ts.URL)
	if err == nil {
		resp.Body.Close()
		t.Fatal("expected SafeHTTPClient to block loopback httptest server, got nil error")
	}
	if !errors.Is(err, util.ErrRestrictedURL) {
		t.Errorf("expected ErrRestrictedURL, got: %v", err)
	}
}

func TestFormatBytes(t *testing.T) {
	tests := []struct {
		in   int64
		want string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1024, "1.00 KB"},
		{1536, "1.50 KB"},
		{1024 * 1024, "1.00 MB"},
		{1024 * 1024 * 1024, "1.00 GB"},
	}

	for _, tc := range tests {
		if got := util.FormatBytes(tc.in); got != tc.want {
			t.Errorf("FormatBytes(%d) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestLoggerConcurrentLevelAccess(t *testing.T) {
	defer util.SetLogLevel("INFO")

	logger := util.NewLogger("Test")
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			levels := []string{"ERROR", "WARN", "INFO", "ERROR"}
			for j := 0; j < 20; j++ {
				util.SetLogLevel(levels[(id+j)%len(levels)])
				logger.Debugf("debug %d", j)
			}
		}(i)
	}
	wg.Wait()
}
