package integration

import (
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// examples holds the programs of examples/, built once for all tests.
var examples struct {
	once  sync.Once
	dir   string   // removed by removeExamples
	names []string // without .bas
	src   map[string]string
	errs  []string
}

// buildExamples transpiles all .bas files in examples/ and builds them. The
// binaries are in the returned directory.
func buildExamples(t *testing.T) string {
	t.Helper()
	root := moduleRoot(t)
	examples.once.Do(func() { buildExamplesIn(root) })
	for _, e := range examples.errs {
		t.Error(e)
	}
	return filepath.Join(examples.dir, "bin")
}

func buildExamplesIn(root string) {
	fail := func(format string, args ...any) {
		examples.errs = append(examples.errs, fmt.Sprintf(format, args...))
	}
	files, err := filepath.Glob(filepath.Join(root, "examples", "*.bas"))
	if err != nil || len(files) == 0 {
		fail("no .bas files found: %v", err)
		return
	}

	// All programs are built by one "go build" command, which is much faster
	// than one command each. The directory must be inside the module, because
	// the generated code imports an internal package.
	parent, err := os.MkdirTemp(root, "_build_*")
	if err != nil {
		fail("%v", err)
		return
	}
	examples.dir = parent
	examples.src = make(map[string]string)
	if err := os.Mkdir(filepath.Join(parent, "bin"), 0o755); err != nil {
		fail("%v", err)
		return
	}

	args := []string{"build", "-o", filepath.Join(parent, "bin") + string(filepath.Separator)}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".bas")
		src, err := os.ReadFile(f)
		if err != nil {
			fail("%v", err)
			continue
		}
		goSrc, _, _, err := transpile(string(src))
		if err != nil {
			fail("[%s] codegen error: %v", name, err)
			continue
		}
		dir := filepath.Join(parent, name)
		if err := os.Mkdir(dir, 0o755); err != nil {
			fail("%v", err)
			continue
		}
		if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(goSrc), 0o644); err != nil {
			fail("%v", err)
			continue
		}
		examples.names = append(examples.names, name)
		examples.src[name] = string(src)
		args = append(args, "./"+filepath.Base(parent)+"/"+name)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		fail("go build failed: %v\n%s", err, out)
	}
}

// removeExamples deletes what buildExamples made; TestMain calls it.
func removeExamples() {
	if examples.dir != "" {
		os.RemoveAll(examples.dir)
	}
}

// TestCheckExamplesBuild transpiles all .bas files in examples/ and runs
// "go build" on them, verifying the generated Go compiles without errors.
func TestCheckExamplesBuild(t *testing.T) {
	buildExamples(t)
	t.Logf("built %d examples", len(examples.names))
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
