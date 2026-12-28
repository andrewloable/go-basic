package runtime

import (
	"os"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"testing"
)

func TestBadFileNames(t *testing.T) {
	fm := NewFileManager()
	defer fm.FileCloseAll()
	for what, name := range map[string]string{"too long": strings.Repeat("a", 300), "CHR$(0)": "a\x00"} {
		if err := fm.FileOpen(1, filepath.Join(t.TempDir(), name), FileModeOutput, 0); err == nil || ErrorCode(err) != 64 {
			t.Errorf("%s: %v, want error 64", what, err)
		}
	}
}

// INPUT gives a typed é as one byte of code page 437, a literal has it in UTF-8.
func TestTypedFileName(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "é.txt"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	fm := NewFileManager()
	defer fm.FileCloseAll()
	if err := fm.FileOpen(1, filepath.Join(dir, "\x82.txt"), FileModeInput, 0); err != nil {
		t.Error(err)
	}
}

func TestKillPatternCase(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "low.bak"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	want := 0
	if !anyCaseNames {
		want = 53
	}
	got := 0
	if err := NewFileManager().Kill(filepath.Join(dir, "*.BAK")); err != nil {
		got = ErrorCode(err)
	}
	if got != want {
		t.Errorf("KILL *.BAK for low.bak: error %d, want %d", got, want)
	}
}

func TestRmdirCurrentDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := Rmdir("."); err == nil || ErrorCode(err) != 75 && goruntime.GOOS != "windows" {
		t.Errorf("RMDIR \".\": %v, want error 75", err)
	}
}
