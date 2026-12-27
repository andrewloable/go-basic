package runtime

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestErrorCode(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	_, notExist := os.Open(missing)
	for _, tc := range []struct {
		name string
		err  error
		want int
	}{
		{"basic", newError(55), 55},
		{"wrapped basic", fmt.Errorf("x: %w", newError(54)), 54},
		{"not exist", notExist, 53},
		{"exist", fs.ErrExist, 58},
		{"permission", fs.ErrPermission, 70},
		{"eof", io.EOF, 62},
		{"other", errors.New("other"), 57},
		{"missing directory", PathError(os.Mkdir(filepath.Join(missing, "x"), 0o755)), 76},
		{"directory exists", PathError(os.Mkdir(filepath.Dir(missing), 0o755)), 75},
	} {
		if got := ErrorCode(tc.err); got != tc.want {
			t.Errorf("%s: ErrorCode = %d, want %d", tc.name, got, tc.want)
		}
	}
	if err := PathError(nil); err != nil {
		t.Errorf("PathError(nil) = %v", err)
	}
}

func TestFileErrorCodes(t *testing.T) {
	dir := t.TempDir()
	file, empty := filepath.Join(dir, "f.txt"), filepath.Join(dir, "empty.txt")
	for name, data := range map[string]string{file: "a", empty: ""} {
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fm := NewFileManager()
	defer fm.FileCloseAll()
	check := func(what string, err error, want int) {
		t.Helper()
		if err == nil {
			t.Errorf("%s: no error, want %d", what, want)
		} else if got := ErrorCode(err); got != want {
			t.Errorf("%s: code %d (%v), want %d", what, got, err, want)
		}
	}
	for _, mode := range []FileMode{FileModeOutput, FileModeAppend, FileModeRandom, FileModeBinary} {
		check("missing directory", fm.FileOpen(1, filepath.Join(dir, "no", "x"), mode, 0), 76)
	}
	check("missing file", fm.FileOpen(1, filepath.Join(dir, "no"), FileModeInput, 0), 53)
	check("not open", printLine(fm, 1, "x"), 52)
	if err := fm.FileCloseIfOpen(1); err != nil {
		t.Errorf("CLOSE of a file that is not open: %v", err)
	}

	if err := fm.FileOpen(1, file, FileModeInput, 0); err != nil {
		t.Fatal(err)
	}
	check("already open", fm.FileOpen(1, file, FileModeInput, 0), 55)
	check("PRINT to input file", printLine(fm, 1, "x"), 54)
	check("WRITE to input file", fm.FileWrite(1, "x"), 54)
	check("GET from input file", fm.RandomGet(1, 1), 54)
	if v, err := fm.FileInput(1); v != "a" || err != nil {
		t.Errorf("FileInput = %q, %v", v, err)
	}
	_, err := fm.FileInput(1)
	check("INPUT past end", err, 62)
	_, err = fm.FileLineInput(1)
	check("LINE INPUT past end", err, 62)

	if err := fm.FileOpen(2, empty, FileModeRandom, 8); err != nil {
		t.Fatal(err)
	}
	check("record -1", fm.RandomPut(2, -1), 63)
	check("record 0 in the program", fm.RandomPut(2, RecNum(0)), 63)
	check("FIELD too long", fm.Field(2, []FieldDef{{Name: "a", Length: 9}}), 50)
	if _, err = fm.FileInput(2); err != nil { // from the record buffer
		t.Errorf("INPUT from random file: %v", err)
	}
}

func TestErrorInsideHandlerIsFatal(t *testing.T) {
	es := NewErrorState()
	calls := 0
	es.SetHandler("h", func() int {
		calls++
		if calls == 3 {
			es.Trap(func() { Raise(53) })
		}
		es.ClearError() // RESUME NEXT
		return ResumeNext
	})
	es.Trap(func() { Raise(5) })
	es.Trap(func() { Raise(6) })
	if calls != 2 {
		t.Fatalf("handler was called %d times, want 2", calls)
	}
	defer func() {
		if e, ok := recover().(*BasicError); !ok || e.Code != 53 || calls != 3 {
			t.Errorf("recovered %v after %d calls, want error 53 after 3", e, calls)
		}
	}()
	es.Trap(func() { Raise(7) })
	t.Error("an error inside the handler must be fatal")
}
