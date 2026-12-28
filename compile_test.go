package main

import (
	"bytes"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// downloadError finds the message of a failed module download.
var downloadError = regexp.MustCompile(`: Get "https?://|module lookup disabled by GOPROXY=off`)

// checkCompile fails the test for a compile error. It skips the test if the
// modules are not in the module cache and cannot be downloaded.
func checkCompile(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		return
	}
	if downloadError.MatchString(err.Error()) {
		t.Skipf("the modules of the runtime cannot be downloaded: %v", err)
	}
	t.Fatal(err)
}

func wantOutput(t *testing.T, bin, want string) {
	t.Helper()
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1")
	var stderr strings.Builder // on Linux the window library writes notes there
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%v\n%s%s", err, out, &stderr)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		t.Errorf("output %q, want %q", got, want)
	}
}

// setTempDir makes a new directory the one for temporary files.
func setTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir) // Windows
	return dir
}

func wantNoBuildDir(t *testing.T, tmp string) {
	t.Helper()
	left, err := filepath.Glob(filepath.Join(tmp, "go-basic-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("build directories left behind: %v (err %v)", left, err)
	}
}

func TestCompileOutsideRepo(t *testing.T) {
	input := writeBas(t, "h.bas", "PRINT \"hi\"\n")
	dir := filepath.Dir(input)
	t.Chdir(dir)
	checkCompile(t, compile(input, "h.exe"))
	wantOutput(t, filepath.Join(dir, "h.exe"), "hi")

	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Errorf("directory has %v (err %v), want only h.bas and h.exe", entries, err)
	}
}

// A go.work file above the temporary directory and GOFLAGS must not matter.
func TestCompileIgnoresUserSettings(t *testing.T) {
	tmp := setTempDir(t)
	if err := os.WriteFile(filepath.Join(tmp, "go.work"), []byte("go 1.24.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := writeBas(t, "h.bas", "PRINT \"hi\"\n")
	bin := filepath.Join(t.TempDir(), "h.exe")
	for _, flags := range []string{"-mod=mod", "-mod=vendor"} {
		t.Setenv("GOFLAGS", flags)
		t.Setenv("GO111MODULE", "off")
		checkCompile(t, compile(input, bin))
		wantOutput(t, bin, "hi")
	}
}

func TestCompileCleansUp(t *testing.T) {
	tmp := setTempDir(t)
	out := filepath.Join(t.TempDir(), "x.exe")

	// A program that the Go compiler rejects.
	err := buildProgram("package main\n\nimport _ \""+modulePath+"/runtime\"\n\nfunc main() { undefinedName() }\n", out)
	if err == nil {
		t.Fatal("no error for a program that does not compile")
	}
	if downloadError.MatchString(err.Error()) {
		t.Skipf("the modules of the runtime cannot be downloaded: %v", err)
	}
	if !strings.Contains(err.Error(), "main.go:5:15: undefined: undefinedName") {
		t.Errorf("error does not name the line of the program: %v", err)
	}
	if strings.Contains(err.Error(), "warning:") {
		t.Errorf("error has warnings of dependencies: %v", err)
	}
	wantNoBuildDir(t, tmp)

	// A go command that fails at once, through the whole of compile.
	t.Setenv("GOFLAGS", "-nosuchflag")
	if err := compile(writeBas(t, "h.bas", "PRINT 1\n"), out); err == nil || !strings.Contains(err.Error(), "nosuchflag") {
		t.Errorf("error %v, want one about -nosuchflag", err)
	}
	wantNoBuildDir(t, tmp)
}

func TestCompileParallel(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	names := []string{"one", "two"}
	errs := make([]error, len(names))
	var wg sync.WaitGroup
	for i, name := range names {
		if err := os.WriteFile(name+".bas", []byte("PRINT \""+name+"\"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = compile(name+".bas", name+".exe")
		}()
	}
	wg.Wait()
	for i, name := range names {
		checkCompile(t, errs[i])
		wantOutput(t, filepath.Join(dir, name+".exe"), name)
	}
}

func TestCompileOutputIsDirectory(t *testing.T) {
	err := compile(writeBas(t, "h.bas", "PRINT 1\n"), t.TempDir())
	if err == nil || !strings.Contains(err.Error(), "is a directory") {
		t.Errorf("error %v, want one that contains \"is a directory\"", err)
	}
}

func TestCompileNoGoToolchain(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	err := compile(writeBas(t, "h.bas", "PRINT 1\n"), filepath.Join(t.TempDir(), "h.exe"))
	if want := "compile needs the Go toolchain: https://go.dev/dl/"; err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

// Every package of this module that the runtime needs, on each platform, must
// be embedded, with the files that it embeds itself. So must the packages for
// the window and the sound, which only the generated code imports.
func TestEmbeddedModuleIsComplete(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const format = `{{if .Module}}{{if .Module.Main}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}` +
		`{{range .CgoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{end}}{{end}}`
	for _, goos := range []string{"darwin", "linux", "windows"} {
		cmd := exec.Command("go", "list", "-e", "-deps", "-f", format, "./runtime/...")
		cmd.Env = append(os.Environ(), "GOOS="+goos)
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		files := strings.Fields(strings.ReplaceAll(string(out), root, "."))
		if len(files) == 0 {
			t.Fatalf("%s: go list found no files", goos)
		}
		for _, f := range files {
			if _, err := fs.Stat(runtimeFS, filepath.ToSlash(filepath.Clean(f))); err != nil {
				t.Errorf("%s: %v", goos, err)
			}
		}
	}
}

func TestWriteModuleSkipsTests(t *testing.T) {
	dir := t.TempDir()
	if err := writeModule(dir); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"go.mod", "go.sum", "runtime/runtime.go", "runtime/window/window.go", "runtime/sound/sound.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
	for _, pattern := range []string{"*_test.go", "*/*_test.go"} {
		if tests, _ := filepath.Glob(filepath.Join(dir, "runtime", pattern)); len(tests) != 0 {
			t.Errorf("test files written: %v", tests)
		}
	}
}

func TestProgramErrors(t *testing.T) {
	const (
		warning = "# github.com/hajimehoshi/ebiten/v2/internal/x\nx.m:1:2: warning: 'y' is deprecated\n1 warning generated.\n"
		failed  = "# github.com/ebitengine/oto/v3\nx.c:1:2: warning: old\nx.c:3:4: fatal error: 'asoundlib.h' file not found\n"
		pkgconf = "# [pkg-config --cflags  -- alsa]\nPackage alsa was not found\n"
		program = "# github.com/andrewloable/go-basic/app\napp/main.go:5:2: undefined: x\n"
		goLine  = "go: updates to go.mod needed\n"
	)
	for _, c := range []struct{ name, in, want string }{
		{"warning before program", warning + program, program},
		{"warning after program", program + warning, program},
		{"error in dependency", warning + failed, failed},
		{"missing library", warning + pkgconf, pkgconf},
		{"go message", warning + goLine, goLine},
		{"only warnings", warning, warning},
	} {
		if got := programErrors(c.in); got != strings.TrimSpace(c.want) {
			t.Errorf("%s: got\n%s\nwant\n%s", c.name, got, c.want)
		}
	}
}

// The output must never replace the source, whatever its name.
func TestOutputIsSource(t *testing.T) {
	const src = "PRINT \"hi\"\n"
	link := func(make func(old, new string) error, name string) func(t *testing.T) string {
		return func(t *testing.T) string {
			if err := make("h.bas", name); err != nil {
				t.Skip(err)
			}
			return name
		}
	}
	is := func(name string) func(t *testing.T) string { return func(*testing.T) string { return name } }
	for _, c := range []struct {
		name, command, source string
		output                func(t *testing.T) string // nil: no -o
	}{
		{"compile no extension", "compile", "hello", nil},
		{"compile", "compile", "h.bas", is("h.bas")},
		{"transpile", "transpile", "h.bas", is("h.bas")},
		{"compile other path", "compile", "h.bas", is("./x/../h.bas")},
		{"compile symlink", "compile", "h.bas", link(os.Symlink, "s.exe")},
		{"transpile symlink", "transpile", "h.bas", link(os.Symlink, "s.go")},
		{"compile hard link", "compile", "h.bas", link(os.Link, "l.exe")},
		{"transpile hard link", "transpile", "h.bas", link(os.Link, "l.go")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.output == nil && runtime.GOOS == "windows" {
				t.Skip("the output is hello.exe")
			}
			t.Chdir(t.TempDir())
			if err := os.Mkdir("x", 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(c.source, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			args := []string{c.command, c.source}
			if c.output != nil {
				args = append(args, "-o", c.output(t))
			}
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "is the source file itself") {
				t.Errorf("exit code %d, stderr %q", code, stderr.String())
			}
			if got, err := os.ReadFile(c.source); err != nil || string(got) != src {
				t.Errorf("the source is now %.40q (err %v)", got, err)
			}
		})
	}
}

func TestCommandLineErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range []string{"h.bas", ".bas"} {
		if err := os.WriteFile(name, []byte("PRINT 1\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for args, want := range map[string]string{
		"compile":                       "missing input file\nusage: go-basic compile",
		"transpile --force":             "missing input file\nusage: go-basic transpile",
		"compile h.bas -o":              "option -o needs a file name\nusage: go-basic compile",
		"transpile h.bas -o":            "option -o needs a file name\nusage: go-basic transpile",
		"transpile h.bas -o --force":    "option -o needs a file name",
		"transpile h.bas --output x.go": "unknown option --output\nusage:",
		"compile -v h.bas":              "unknown option -v\nusage:",
		"transpile h.bas x.go":          "unexpected argument x.go\nusage:",
		"compile .bas":                  ".bas gives no name for the output",
		"run h.bas":                     "unknown command: run",
	} {
		var stdout, stderr bytes.Buffer
		if code := run(strings.Fields(args), &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: exit code %d, stderr %q, want %q", args, code, stderr.String(), want)
		}
	}
	if entries, err := os.ReadDir("."); err != nil || len(entries) != 2 {
		t.Errorf("files written: %v (err %v)", entries, err)
	}
}

func TestCommandLineTranspile(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.WriteFile("h.bas", []byte("PRINT 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{"transpile h.bas", "--force transpile h.bas", "transpile --force -o h.go h.bas"} {
		var stdout, stderr bytes.Buffer
		if code := run(strings.Fields(args), &stdout, &stderr); code != 0 {
			t.Errorf("%s: exit code %d, stderr %q", args, code, stderr.String())
		}
		goSrc := stdout.String()
		if strings.Contains(args, "-o") {
			data, _ := os.ReadFile("h.go")
			goSrc = string(data)
		}
		if !strings.Contains(goSrc, "package main") {
			t.Errorf("%s: no Go source", args)
		}
	}
}

func TestCompileRelativeWorkDir(t *testing.T) {
	t.Chdir(t.TempDir())
	if err := os.Mkdir("rel", 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOTMPDIR", "rel")
	if err := compile(writeBas(t, "h.bas", "PRINT 1\n"), "h.exe"); err != nil {
		t.Fatal(err)
	}
	wantNoBuildDir(t, "rel")
}
