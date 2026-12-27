package runtime

import (
	"path/filepath"
	"testing"
)

func openBinary(t *testing.T) *FileManager {
	t.Helper()
	fm := NewFileManager()
	if err := fm.FileOpen(1, filepath.Join(t.TempDir(), "b.dat"), FileModeBinary, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { fm.FileCloseAll() })
	return fm
}

func TestBinaryGetAtEnd(t *testing.T) {
	fm := openBinary(t)
	if err := fm.BinaryPutCur(1, "abc"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pos  int64
		want string
	}{{1, "abc"}, {3, "c"}, {4, ""}, {9, ""}} {
		fm.FileSeek(1, tc.pos)
		if got, err := fm.BinaryGetCur(1, 5); err != nil || got != tc.want {
			t.Errorf("BinaryGetCur at %d = %q, %v; want %q", tc.pos, got, err, tc.want)
		}
		if eof, err := fm.Eof(1); err != nil || !eof {
			t.Errorf("EOF after BinaryGetCurCur at %d = %v, %v", tc.pos, eof, err)
		}
	}
}

func TestGetVarAtEnd(t *testing.T) {
	fm := openBinary(t)
	if err := fm.BinaryPutCur(1, "\x01\x02\x03"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		pos  int
		want int32
		next int64
	}{{1, 0x030201, 5}, {3, 3, 7}, {4, 0, 8}, {9, 0, 13}} {
		got := int32(-1)
		if err := fm.GetVar(1, tc.pos, &got); err != nil || got != tc.want {
			t.Errorf("GetVar at %d = %#x, %v; want %#x", tc.pos, got, err, tc.want)
		}
		eof, _ := fm.Eof(1)
		if next, _ := fm.FileSeekPos(1); !eof || next != tc.next {
			t.Errorf("after GetVar at %d: EOF %v, position %d; want true, %d", tc.pos, eof, next, tc.next)
		}
	}
	if n, _ := fm.Lof(1); n != 3 {
		t.Errorf("GetVar changed the file length to %d", n)
	}
	var v int16
	if err := fm.GetVar(1, -1, &v); ErrorCode(err) != 63 {
		t.Errorf("position 0: %v, want error 63", err)
	}
}

func TestFieldMovesVariable(t *testing.T) {
	fm := NewFileManager()
	if err := fm.FileOpen(1, filepath.Join(t.TempDir(), "r.dat"), FileModeRandom, 4); err != nil {
		t.Fatal(err)
	}
	defer fm.FileCloseAll()
	var a, b, all string
	fm.Field(1, []FieldDef{{Length: 2, Var: &a}, {Length: 2, Var: &b}})
	fm.Field(1, []FieldDef{{Length: 4, Var: &all}})
	fm.LsetVar(&all, "1234")
	if a != "12" || b != "34" {
		t.Errorf("a = %q, b = %q", a, b)
	}
	b = "own" // an assignment: LSET of another field must not touch it
	fm.LsetVar(&a, "x")
	if all != "x 34" || b != "own" {
		t.Errorf("all = %q, b = %q", all, b)
	}
	fm.Field(1, []FieldDef{{Length: 1, Var: &b}, {Length: 3, Var: &a}})
	if a != " 34" || b != "x" || len(fm.files[1].Fields) != 3 {
		t.Errorf("after the third FIELD: a = %q, b = %q, %d fields", a, b, len(fm.files[1].Fields))
	}
}
