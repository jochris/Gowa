package jadibot_test

import (
	"gowa/cmd/jadibot/jadibot"
	"testing"

	"gowa/internal/command"
)

func TestJadiBotCommandsRegistered(t *testing.T) {
	for _, name := range []string{"jadibot", "stopjadibot", "listjadibot"} {
		cmd, ok := command.Find(name)
		if !ok || cmd == nil {
			t.Fatalf("command %q not registered", name)
		}
		if cmd.Categ != "jadibot" {
			t.Fatalf("command %q category = %q, want jadibot", name, cmd.Categ)
		}
	}
}

func TestCleanDigits(t *testing.T) {
	cases := map[string]string{
		"0812-3456-7890":  "6281234567890",
		"+62 812 3456":    "628123456",
		"6281234567890":   "6281234567890",
		"no digits here!": "",
	}
	for in, want := range cases {
		if got := jadibot.CleanDigits(in); got != want {
			t.Fatalf("cleanDigits(%q) = %q, want %q", in, got, want)
		}
	}
}
