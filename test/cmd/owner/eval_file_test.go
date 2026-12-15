package owner_test

import (
	"gowa/cmd/owner/eval"
	"gowa/cmd/owner/file"
	"os"
	"testing"
)

func TestStripCodeFence(t *testing.T) {
	if got := eval.StripCodeFence("```go\nreturn 1\n```"); got != "return 1" {
		t.Errorf("StripCodeFence = %q, want %q", got, "return 1")
	}
	if got := eval.StripCodeFence("return 2"); got != "return 2" {
		t.Errorf("StripCodeFence = %q, want %q", got, "return 2")
	}
}

func TestParseFileArgs(t *testing.T) {
	flags, path, content := file.ParseFileArgs("-f catatan.txt halo dunia")
	if !flags["f"] || path != "catatan.txt" || content != "halo dunia" {
		t.Errorf("ParseFileArgs = %v, %q, %q", flags, path, content)
	}
	_, path, content = file.ParseFileArgs(`"folder saya/file.txt" isi`)
	if path != "folder saya/file.txt" || content != "isi" {
		t.Errorf("ParseFileArgs quoted = %q, %q", path, content)
	}
}

func TestProtectedFilePath(t *testing.T) {
	if !file.ProtectedFilePath("/") {
		t.Error("root should be protected")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip(err)
	}
	if !file.ProtectedFilePath(home) {
		t.Error("home should be protected")
	}
}
