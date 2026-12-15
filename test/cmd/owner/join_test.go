package owner_test

import (
	"gowa/cmd/owner/join"
	"testing"
)

func TestParseGroupInviteCode(t *testing.T) {
	tests := []struct {
		input string
		want  string
		ok    bool
	}{
		{"https://chat.whatsapp.com/AbCdEfGhIjKlMnOp", "AbCdEfGhIjKlMnOp", true},
		{"chat.whatsapp.com/AbCdEfGhIjKlMnOp?mode=gi_t", "AbCdEfGhIjKlMnOp", true},
		{"AbCdEfGhIjKlMnOp", "AbCdEfGhIjKlMnOp", true},
		{"https://example.com/AbCdEfGhIjKlMnOp", "", false},
		{"https://chat.whatsapp.com/", "", false},
		{"", "", false},
	}
	for _, tc := range tests {
		got, ok := join.ParseGroupInviteCode(tc.input)
		if got != tc.want || ok != tc.ok {
			t.Errorf("parseGroupInviteCode(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.ok)
		}
	}
}
