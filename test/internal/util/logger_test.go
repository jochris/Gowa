package util_test

import (
	"errors"
	"gowa/internal/util"
	"testing"
)

func TestWarnErr(t *testing.T) {
	if util.WarnErr("Test", "tidak gagal", nil) {
		t.Fatal("WarnErr(nil) = true, want false")
	}
	if !util.WarnErr("Test", "gagal", errors.New("boom")) {
		t.Fatal("WarnErr(err) = false, want true")
	}
}
