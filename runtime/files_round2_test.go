package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

// PRINT # and INPUT # of a RANDOM file use the record buffer, not the file.
func TestRandomFileText(t *testing.T) {
	name := filepath.Join(t.TempDir(), "r")
	fm := NewFileManager()
	defer fm.FileCloseAll()
	check := func(what string, err error, code int) {
		t.Helper()
		if got := 0; err != nil {
			got = ErrorCode(err)
			if got != code {
				t.Errorf("%s: error %d, want %d", what, got, code)
			}
		} else if code != 0 {
			t.Errorf("%s: no error, want %d", what, code)
		}
	}
	check("open", fm.FileOpen(1, name, FileModeRandom, 8), 0)
	var field string
	check("field", fm.Field(1, []FieldDef{{Name: "A$", Length: 8, Var: &field}}), 0)
	for i, s := range []string{"AAAAAAAA", "BBBBBBBB", "CCCCCCCC"} {
		fm.LsetVar(&field, s)
		check("put", fm.RandomPut(1, i+1), 0)
	}
	check("get", fm.RandomGet(1, 1), 0)
	p, err := fm.Printer(1)
	check("printer", err, 0)
	p.Item("hello")
	p.Newline()
	check("print", p.Flush(), 0)
	if field != "hello\r\nA" {
		t.Errorf("field %q", field)
	}
	p.Item("too long")
	check("print past the end", p.Flush(), 50)
	check("get 2", fm.RandomGet(1, 2), 0)
	if field != "BBBBBBBB" {
		t.Errorf("record 2 is %q", field)
	}
	p, _ = fm.Printer(1)
	p.Item("5,x")
	check("print", p.Flush(), 0)
	check("put 3", fm.RandomPut(1, 3), 0)
	check("get 3", fm.RandomGet(1, 3), 0)
	n, err := fm.FileInputNumber(1)
	check("input", err, 0)
	s, err := fm.FileInput(1)
	check("input", err, 0)
	if n != "5" || s != "xBBBBB" {
		t.Errorf("input %q, %q", n, s)
	}
	// PRINT #, INPUT # and LSET share the buffer and the position in it.
	check("get 1", fm.RandomGet(1, 1), 0)
	if s, err := fm.FileInputChars(2, 1); s != "AA" || err != nil {
		t.Errorf("INPUT$: %q, %v", s, err)
	}
	fm.LsetVar(&field, "12345678")
	p, _ = fm.Printer(1)
	p.Item("xy")
	if s, err := fm.FileInputChars(2, 1); s != "56" || err != nil || field != "12xy5678" {
		t.Errorf("INPUT$ after PRINT #: %q, %v, field %q", s, err, field)
	}
	p.Item("too long")
	check("overflow", p.Flush(), 50)
	if field != "12xy5678" {
		t.Errorf("field after the overflow: %q", field)
	}
	_, err = fm.FileInputChars(9, 1)
	check("INPUT$ past the record", err, 50)
	_, err = fm.FileInput(1)
	check("INPUT # past the record", err, 50)
	data, _ := os.ReadFile(name)
	if string(data) != "AAAAAAAABBBBBBBB5,xBBBBB" {
		t.Errorf("file %q", data)
	}
	check("kill open", fm.Kill(name), 55)
	check("kill open *", fm.Kill(filepath.Join(filepath.Dir(name), "*")), 55)
	check("name open", fm.RenameFile(name, name+"2"), 55)
	check("close", fm.FileClose(1), 0)

	if os.Getuid() != 0 { // root can write every file
		check("chmod", os.Chmod(name, 0o444), 0)
		check("open read-only", fm.FileOpen(1, name, FileModeRandom, 8), 0)
		check("get read-only", fm.RandomGet(1, 1), 0)
		check("put read-only", fm.RandomPut(1, 1), 75)
		check("close", fm.FileClose(1), 0)
		check("access write", fm.FileOpen(1, name, FileModeRandom, 8, "READ WRITE"), 70)
		check("chmod", os.Chmod(name, 0o644), 0)
	}
	check("access read", fm.FileOpen(1, name, FileModeBinary, 0, "READ"), 0)
	check("put", fm.BinaryPutCur(1, "x"), 75)
	check("close", fm.FileClose(1), 0)
	check("access write", fm.FileOpen(1, name, FileModeBinary, 0, "WRITE"), 0)
	_, err = fm.BinaryGetCur(1, 1)
	check("get", err, 75)
	check("close", fm.FileClose(1), 0)
	check("access read, no file", fm.FileOpen(1, name+"x", FileModeBinary, 0, "READ"), 53)
	check("no folder", fm.FileOpen(1, filepath.Join(name+"x", "y"), FileModeInput, 0), 76)
	check("LEN = 0", fm.FileOpen(1, name, FileModeRandom, RecNum(0)), 5)
	check("kill", fm.Kill(name), 0)
}
