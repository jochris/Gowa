package owner_test

import (
	"gowa/cmd/owner"
	"os"
	"testing"
)

func TestStripCodeFence(t *testing.T) {
	if got := owner.StripCodeFence("```go\nreturn 1\n```"); got != "return 1" {
		t.Errorf("StripCodeFence = %q, want %q", got, "return 1")
	}
	if got := owner.StripCodeFence("return 2"); got != "return 2" {
		t.Errorf("StripCodeFence = %q, want %q", got, "return 2")
	}
}

func TestParseFileArgs(t *testing.T) {
	flags, path, content := owner.ParseFileArgs("-f catatan.txt halo dunia")
	if !flags["f"] || path != "catatan.txt" || content != "halo dunia" {
		t.Errorf("ParseFileArgs = %v, %q, %q", flags, path, content)
	}
	_, path, content = owner.ParseFileArgs(`"folder saya/owner.txt" isi`)
	if path != "folder saya/owner.txt" || content != "isi" {
		t.Errorf("ParseFileArgs quoted = %q, %q", path, content)
	}
}

func TestProtectedFilePath(t *testing.T) {
	if !owner.ProtectedFilePath("/") {
		t.Error("root should be protected")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if !owner.ProtectedFilePath(home) {
		t.Error("home should be protected")
	}
}
