package integration

import (
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestCheckExamplesBuild transpiles all .bas files in examples/ and runs
// "go build" on each, verifying the generated Go compiles without errors.
func TestCheckExamplesBuild(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "examples")
	files, err := filepath.Glob(filepath.Join(examplesDir, "*.bas"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no .bas files found: %v", err)
	}

	// All programs are built by one "go build" command, which is much faster
	// than one command each. The directory must be inside the module, because
	// the generated code imports an internal package.
	root := moduleRoot(t)
	parent, err := os.MkdirTemp(root, "_build_*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(parent) })
	if err := os.Mkdir(filepath.Join(parent, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}

	args := []string{"build", "-o", filepath.Join(parent, "bin") + string(filepath.Separator)}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".bas")
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		goSrc, _, _, err := transpile(string(src))
		if err != nil {
			t.Errorf("[%s] codegen error: %v", name, err)
			continue
		}
		dir := filepath.Join(parent, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(goSrc), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, "./"+filepath.Base(parent)+"/"+name)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("go build failed: %v\n%s", err, out)
	}
	t.Logf("built %d of %d examples", len(args)-3, len(files))
}

func TestCheckExamplesCompileSyntax(t *testing.T) {
	examplesDir := filepath.Join("..", "..", "examples")
	files, err := filepath.Glob(filepath.Join(examplesDir, "*.bas"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no .bas files found: %v", err)
	}
	ok, fail := 0, 0
	for _, f := range files {
		src, _ := os.ReadFile(f)
		goSrc, parseErrs, semErrs, genErr := transpile(string(src))
		name := strings.TrimSuffix(filepath.Base(f), ".bas")
		if genErr != nil {
			t.Errorf("[%s] codegen error: %v", name, genErr)
			fail++
			continue
		}
		if len(parseErrs) > 0 {
			t.Logf("[%s] parse warnings: %s", name, strings.Join(parseErrs, "; "))
		}
		if len(semErrs) > 0 {
			t.Logf("[%s] semantic warnings: %s", name, strings.Join(semErrs, "; "))
		}
		if _, fmtErr := format.Source([]byte(goSrc)); fmtErr != nil {
			t.Errorf("[%s] Go syntax error: %v", name, fmtErr)
			fail++
			continue
		}
		ok++
	}
	t.Logf("Syntax OK: %d/%d", ok, ok+fail)
	if fail > 0 {
		t.Errorf("%d files failed", fail)
	}
}
