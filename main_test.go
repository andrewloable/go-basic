package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	badProgram   = "FOR = 3\nPRINT )\n"
	labelProgram = "GOTO NOWHERE\n"
)

func writeBas(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func wantError(t *testing.T, path, want string) {
	t.Helper()
	src, err := transpile(path)
	if err == nil {
		t.Fatalf("no error, want one that contains %q", want)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not contain %q", err, want)
	}
	if src != "" {
		t.Errorf("Go source returned together with an error:\n%s", src)
	}
}

func TestTranspileParseError(t *testing.T) {
	path := writeBas(t, "bad.bas", badProgram)
	wantError(t, path, "bad.bas:1:")
	wantError(t, path, "bad.bas:2:") // all errors are reported, not only the first
}

func TestTranspileUndefinedLabel(t *testing.T) {
	path := writeBas(t, "lab.bas", labelProgram)
	wantError(t, path, "NOWHERE")
	wantError(t, path, "lab.bas:1:")
}

func TestTranspileMissingFile(t *testing.T) {
	wantError(t, filepath.Join(t.TempDir(), "missing.bas"), "missing.bas")
}

func TestTranspileLabelInsideLoop(t *testing.T) {
	path := writeBas(t, "loop.bas", "10 FOR J = 1 TO 3\n20 IF J = 2 THEN GOTO 40\n30 PRINT J\n40 NEXT J\n")
	if _, err := transpile(path); err != nil {
		t.Fatal(err)
	}
}

func TestTranspileForce(t *testing.T) {
	for _, src := range []string{badProgram, labelProgram} {
		var warnings bytes.Buffer
		goSrc, err := transpileFile(writeBas(t, "force.bas", src), &warnings)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(goSrc, "package main") {
			t.Errorf("no Go source for %q", src)
		}
		if !strings.Contains(warnings.String(), "force.bas:1:") {
			t.Errorf("warnings %q do not name the error", warnings.String())
		}
	}
}

func TestTranspileExamples(t *testing.T) {
	files, err := filepath.Glob("examples/*.bas")
	if err != nil || len(files) == 0 {
		t.Fatalf("no examples found (err %v)", err)
	}
	for _, f := range files {
		t.Run(filepath.Base(f), func(t *testing.T) {
			if _, err := transpile(f); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestVersion(t *testing.T) {
	for _, arg := range []string{"version", "--version"} {
		var out, errOut strings.Builder
		if code := run([]string{arg}, &out, &errOut); code != 0 || out.String() != "go-basic "+version+"\n" || errOut.String() != "" {
			t.Errorf("%s: exit %d, %q, %q", arg, code, out.String(), errOut.String())
		}
	}
}

func TestTranspileBinaryFile(t *testing.T) {
	for start, want := range map[string]string{
		"\xFF\xFEP\x00": "UTF-16", "\xFE\xFF\x00P": "UTF-16", "\xFF\x81\x04": "tokenised GW-BASIC",
		"\xFE\x81": "protected GW-BASIC", "\xFC\x00": "QuickBASIC",
	} {
		wantError(t, writeBas(t, "bin.bas", start), want)
	}
}

func TestSourceIsDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := checkOutput(dir, dir); err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("error %v", err)
	}
}
