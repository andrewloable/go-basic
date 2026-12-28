package integration

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"flag"
	"image"
	"image/color"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"
)

var updatePictures = flag.Bool("update-pictures", false, "rewrite the pictures of the window tests")

// needTools skips the test unless the variable GOBASIC_DEVICE_TESTS is 1, as in a
// step of CI: these tests need tools and measure times. A missing tool is an error
// then. See docs/build.md.
func needTools(t *testing.T, names ...string) {
	t.Helper()
	if os.Getenv("GOBASIC_DEVICE_TESTS") != "1" {
		t.Skip("GOBASIC_DEVICE_TESTS is not 1")
	}
	for _, name := range names {
		if _, err := exec.LookPath(name); err != nil {
			t.Fatal(err)
		}
	}
}

// windowProgram is a compiled BASIC program with a real window on an X server.
type windowProgram struct {
	t        *testing.T
	cmd      *exec.Cmd
	display  string
	id       string // of the window
	out, err bytes.Buffer
	ended    chan error
}

// startWindow compiles and starts a program. If shell is not empty, it is a command
// line that starts the program as PROGRAM.
func startWindow(t *testing.T, src, shell string) *windowProgram {
	t.Helper()
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	p := &windowProgram{t: t, ended: make(chan error, 1)}
	bin := buildBasic(t, src)
	p.cmd = exec.Command(bin)
	if shell != "" {
		p.cmd = exec.Command("script", "-qec", strings.ReplaceAll(shell, "PROGRAM", bin), "/dev/null")
	}
	p.cmd.Dir = t.TempDir()
	p.display = startDisplay(t)
	p.cmd.Env = p.env()
	p.cmd.Stdout, p.cmd.Stderr = &p.out, &p.err
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { p.ended <- p.cmd.Wait(); close(p.ended) }()
	t.Cleanup(func() { p.cmd.Process.Kill() })
	return p
}

// startDisplay starts an X server and a window manager for one program and returns
// the name of the display.
func startDisplay(t *testing.T) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	server := exec.Command("Xvfb", "-displayfd", "3", "-screen", "0", "1400x1100x24", "-nolisten", "tcp", "-noreset")
	server.ExtraFiles = []*os.File{w}
	err = server.Start()
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Process.Kill(); server.Wait() })
	number, err := bufio.NewReader(r).ReadString('\n')
	if err != nil {
		t.Fatal("Xvfb: ", err)
	}
	display := ":" + strings.TrimSpace(number)
	wm := exec.Command("openbox")
	wm.Env = append(os.Environ(), "DISPLAY="+display)
	if err := wm.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { wm.Process.Kill(); wm.Wait() })
	// A window that opens while the window manager starts can stay hidden.
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		ready := exec.Command("xdotool", "get_desktop")
		ready.Env = wm.Env
		if ready.Run() == nil {
			return display
		}
		if time.Now().After(end) {
			t.Fatal("openbox does not start")
		}
	}
}

// env is the environment of the program and the tools.
func (p *windowProgram) env() []string {
	env := []string{"DISPLAY=" + p.display}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GOBASIC_HEADLESS=") && !strings.HasPrefix(v, "DISPLAY=") {
			env = append(env, v)
		}
	}
	return env
}

// tool runs a tool of the X server for at most 10 seconds.
func (p *windowProgram) tool(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = p.env()
	return cmd.Output()
}

// find waits for the window of the program.
func (p *windowProgram) find() {
	p.t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		out, _ := p.tool("xdotool", "search", "--onlyvisible", "--name", "BASIC Graphics")
		if id := strings.Fields(string(out)); len(id) > 0 {
			p.id = id[0]
			return
		}
	}
	p.t.Fatal("the program shows no window")
}

// xdo runs xdotool. The word WINDOW stands for the window of the program.
func (p *windowProgram) xdo(args ...string) string {
	p.t.Helper()
	if p.id == "" {
		p.find()
	}
	for i, a := range args {
		if a == "WINDOW" {
			args[i] = p.id
		}
	}
	out, err := p.tool("xdotool", args...)
	if err != nil {
		p.t.Fatalf("xdotool %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// keys types keys, with their names of the X server, on the window.
func (p *windowProgram) keys(names ...string) {
	p.t.Helper()
	if p.id == "" {
		p.find()
	}
	// The window manager may need a moment after its start.
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		if _, err := p.tool("xdotool", "windowactivate", "--sync", p.id); err == nil {
			break
		} else if time.Now().After(end) {
			p.t.Fatalf("cannot activate the window: %v", err)
		}
	}
	p.xdo(append([]string{"key", "--delay", "60"}, names...)...)
}

// picture returns what the window shows.
func (p *windowProgram) picture() image.Image {
	p.t.Helper()
	if p.id == "" {
		p.find()
	}
	out, err := p.tool("import", "-silent", "-window", p.id, "png:-")
	if err != nil {
		p.t.Fatalf("import: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		p.t.Fatal(err)
	}
	return img
}

// still waits until the picture has not changed for some time.
func (p *windowProgram) still(d time.Duration) image.Image {
	p.t.Helper()
	old, since := p.picture(), time.Now()
	for time.Since(since) < d {
		time.Sleep(100 * time.Millisecond)
		if img := p.picture(); !reflect.DeepEqual(img, old) {
			old, since = img, time.Now()
		}
	}
	return old
}

// unscaled returns the picture of the BASIC screen with the given number of pixel rows.
// The window shows each pixel as a block, 2 wide and as high as fits. ok is false if
// a block has more than one color.
func unscaled(img image.Image, rows int) (small *image.RGBA, ok bool) {
	b := img.Bounds()
	small, ok = image.NewRGBA(image.Rect(0, 0, b.Dx()/2, rows)), true
	for y := range b.Dy() {
		row := (2*y + 1) * rows / (2 * b.Dy()) // the one at the middle of the line
		first := y == 0 || (2*y-1)*rows/(2*b.Dy()) != row
		for x := range b.Dx() {
			c := color.RGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.RGBA)
			if first && x%2 == 0 {
				small.SetRGBA(x/2, row, c)
			} else if small.RGBAAt(x/2, row) != c {
				ok = false
			}
		}
	}
	return small, ok
}

// shows waits until the window shows the picture testdata/window/NAME.png.
func (p *windowProgram) shows(name string) {
	p.t.Helper()
	path := filepath.Join(moduleRoot(p.t), "testdata", "window", name+".png")
	if *updatePictures {
		img := p.still(2 * time.Second)
		small, ok := unscaled(img, 200)
		for _, rows := range []int{350, 400, 480} { // of the other modes
			if !ok {
				small, ok = unscaled(img, rows)
			}
		}
		if !ok {
			p.t.Errorf("%s: the pixels are not blocks", name)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, small); err != nil {
			p.t.Fatal(err)
		}
		if err := os.WriteFile(path, b.Bytes(), 0o644); err != nil {
			p.t.Fatal(err)
		}
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		p.t.Fatal(err)
	}
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		p.t.Fatal(err)
	}
	want := image.NewRGBA(decoded.Bounds())
	for y := range want.Rect.Dy() {
		for x := range want.Rect.Dx() {
			want.Set(x, y, decoded.At(x, y))
		}
	}
	var got *image.RGBA
	var blocks bool
	for end := time.Now().Add(30 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		got, blocks = unscaled(p.picture(), want.Rect.Dy())
		if blocks && got.Rect == want.Rect && bytes.Equal(got.Pix, want.Pix) {
			return
		}
	}
	different := -1 // another size
	if got.Rect == want.Rect {
		different = 0
		for i := 0; i < len(got.Pix); i += 4 {
			if !bytes.Equal(got.Pix[i:i+4], want.Pix[i:i+4]) {
				different++
			}
		}
	}
	bad := filepath.Join(os.TempDir(), "gobasic-"+name+".png")
	var b bytes.Buffer
	_ = png.Encode(&b, got)
	_ = os.WriteFile(bad, b.Bytes(), 0o644)
	p.t.Errorf("%s: %d pixels differ, size %v, want %v, blocks %v; the window is in %s", name, different, got.Rect.Max, want.Rect.Max, blocks, bad)
}

// running fails the test if the program has ended.
func (p *windowProgram) running() {
	p.t.Helper()
	select {
	case err := <-p.ended:
		p.t.Fatalf("the program ended: %v\n%s%s", err, &p.out, &p.err)
	default:
	}
}

// ends waits for the end of the program and returns its exit code.
func (p *windowProgram) ends() int {
	p.t.Helper()
	select {
	case <-p.ended:
	case <-time.After(10 * time.Second):
		p.t.Fatal("the program does not end")
	}
	return p.cmd.ProcessState.ExitCode()
}

func example(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(moduleRoot(t), "examples", name))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// The window shows the right picture; SLEEP waits for a real key.
func TestWindowPictures(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	const wait = "\nSLEEP\n"
	for name, src := range map[string]string{
		"circle_draw": example(t, "circle_draw.bas") + wait,
		"window_sine": example(t, "window_sine.bas") + wait,
		"draw_shapes": example(t, "draw_shapes.bas") + wait,
		"paint_fill":  example(t, "paint_fill.bas") + wait,
		"print_1":     "SCREEN 1\nPRINT \"Hello in mode 1\"\nLOCATE 10, 5: PRINT 3.5; \"x\"" + wait,
		"print_2":     "SCREEN 2\nPRINT \"Hello in mode 2\"\nLOCATE 10, 5: PRINT 3.5; \"x\"" + wait,
		"print_9":     "SCREEN 9\nCOLOR 14\nPRINT \"Hello in mode 9\"\nLOCATE 10, 5: PRINT 3.5; \"x\"" + wait,
		"scroll":      "SCREEN 9\nLINE (300,0)-(400,349), 2\nFOR I = 1 TO 30\nPRINT \"line\"; I\nNEXT" + wait,
		"view_print": "SCREEN 9\nPRINT \"stays\"\nVIEW PRINT 5 TO 10\nFOR I = 1 TO 20\nPRINT \"line\"; I\nNEXT\n" +
			"VIEW PRINT\nLOCATE 20, 1: PRINT \"below\"" + wait,
		"font_1":   "SCREEN 1\n" + allCharacters + wait,
		"font_9":   "SCREEN 9\n" + allCharacters + wait,
		"font_0":   "SCREEN 9\nSCREEN 0\n" + allCharacters + wait,
		"color_00": "SCREEN 1\nCOLOR 0, 0\nGOSUB D" + wait + "END\n" + threeColors,
		"color_01": "SCREEN 1\nCOLOR 0, 1\nGOSUB D" + wait + "END\n" + threeColors,
		"color_11": "SCREEN 1\nCOLOR 1, 1\nGOSUB D" + wait + "END\n" + threeColors,
		"mixed": "SCREEN 9\nPRINT \"gone\"\nCLS\nPRINT \"first\"\nLOCATE 5, 10: PRINT \"at 5,10\"\n" +
			"DIM P%(15): FOR I = 0 TO 15: P%(I) = I: NEXT: P%(2) = 36\nPALETTE USING P%(0)\n" +
			"LINE (100,100)-(200,200), 2, BF\nSHELL \"echo from the shell\"\nPRINT \"after\"" + wait,
		// SCREEN 0 after graphics changes the size of the window. LOCATE , c keeps the
		// row, and COLOR f keeps the background.
		"text": "SCREEN 9\nLINE (0,0)-(639,349), 4\nSCREEN 0\nCOLOR 7, 1: CLS\nPRINT \"text mode\"\n" +
			"COLOR 14: PRINT \"yellow on blue\"\nLOCATE 7, 1: LOCATE , 20: PRINT \"7,20\"" + wait,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := startWindow(t, src, "")
			p.shows(name)
			p.running()
			p.keys("a")
			if code := p.ends(); code != 0 {
				t.Errorf("%v\n%s", p.cmd.ProcessState, &p.err)
			}
		})
	}
}

const allCharacters = "FOR I = 32 TO 255: LOCATE I \\ 32, (I MOD 32) + 1: PRINT CHR$(I); : NEXT"

const threeColors = "D: FOR C = 1 TO 3: LINE (C * 60, 50)-(C * 60 + 40, 90), C, BF: NEXT\nRETURN\n"

// Real keys come to INKEY$, INPUT and INPUT$, each as one character.
func TestWindowKeys(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	log := "OPEN \"keys\" FOR OUTPUT AS #1\n"
	p := startWindow(t, "SCREEN 9\n"+log+
		"DO\nDO: K$ = INKEY$: LOOP WHILE K$ = \"\"\nFOR I = 1 TO LEN(K$): PRINT #1, ASC(MID$(K$, I)); : NEXT: PRINT #1, \"\"\nLOOP UNTIL K$ = \"q\"\n"+
		"INPUT \"Name\"; N$\nPRINT #1, N$; LEN(N$)\nA$ = INPUT$(3): PRINT #1, A$\nCLOSE\nSLEEP\n", "")
	p.find()
	time.Sleep(300 * time.Millisecond)
	// 76 and 95 are the key codes of F10 and F11: by name, some versions of xdotool press Alt too.
	p.keys("a", "Up", "76", "Escape", "Return", "BackSpace", "eacute",
		"Tab", "shift+Tab", "95", "ctrl+a", "ctrl+Left", "alt+x", "shift+x",
		"KP_Left", "ctrl+KP_Left", "KP_Home", "ctrl+1", "ctrl+6", "q")
	time.Sleep(300 * time.Millisecond)
	p.keys("x", "eacute", "BackSpace", "y", "Return")
	time.Sleep(300 * time.Millisecond)
	p.shows("input")
	p.keys("1", "2", "3")
	time.Sleep(300 * time.Millisecond)
	p.keys("a")
	if code := p.ends(); code != 0 {
		t.Errorf("%v\n%s", p.cmd.ProcessState, &p.err)
	}
	data, _ := os.ReadFile(filepath.Join(p.cmd.Dir, "keys"))
	if got, want := strings.Join(strings.Fields(string(data)), " "), "97 0 72 0 68 27 13 8 130 9 0 15 0 133 1 0 115 0 45 88 0 75 0 115 0 71 30 113 xy 2 123"; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

// The user closes the window: the program ends, and the terminal echoes again.
func TestWindowClosed(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox", "script", "stty")
	for name, src := range map[string]string{
		"drawing": "SCREEN 9\nDO\nPSET (RND * 600, RND * 300), 3\nLOOP\n",
		"input":   "K$ = INKEY$\nSCREEN 9\nINPUT A$\n",
		"inkey":   "K$ = INKEY$\nSCREEN 9\nDO: LOOP WHILE INKEY$ = \"\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := startWindow(t, src, "PROGRAM; stty -a")
			p.find()
			time.Sleep(500 * time.Millisecond)
			for try, open := 0, true; try < 3 && open; try++ {
				p.keys("alt+F4") // openbox asks the window to close, if it has the focus already
				select {
				case <-p.ended:
					open = false
				case <-time.After(3 * time.Second):
				}
			}
			p.ends()
			if out := " " + strings.Join(strings.Fields(p.out.String()), " ") + " "; !strings.Contains(out, " echo ") || !strings.Contains(out, " icanon ") {
				t.Errorf("the terminal is not restored:\n%s", out)
			}
		})
	}
}

// After END the window stays until a key is pressed, also if keys were typed before.
// SYSTEM closes it at once, and so does END directly after a key.
func TestWindowEnd(t *testing.T) {
	for name, tc := range map[string]struct {
		end  string
		wait bool
	}{
		"end":     {"PRINT \"Finished\"\nEND\n", true},
		"no_end":  {"PRINT \"Finished\"\n", true},
		"typed":   {"DELAY 2\nPRINT \"Finished\"\nEND\n", true},
		"system":  {"PRINT \"Finished\"\nDELAY .5\nSYSTEM\n", false},
		"had_key": {"PRINT \"Finished\"\nSLEEP\nEND\n", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			p := startWindow(t, "SCREEN 9\nCIRCLE (320,175), 100, 14\nPAINT (320,175), 2, 14\nDELAY .5\n"+tc.end, "")
			p.find()
			if name == "typed" {
				p.keys("b") // before END: it does not count
			}
			if name == "had_key" {
				p.still(time.Second)
				p.keys("a")
			}
			if tc.wait {
				p.shows("end")
				p.running()
				if title := p.xdo("getwindowname", "WINDOW"); !strings.Contains(title, "press any key") {
					t.Errorf("title %q", title)
				}
				p.keys("a")
			}
			if code := p.ends(); code != 0 {
				t.Errorf("exit code %d\n%s", code, &p.err)
			}
		})
	}
}

// A fatal error shows its message in the window, until a key, and in the terminal.
func TestWindowError(t *testing.T) {
	p := startWindow(t, "SCREEN 9\nDELAY 1\nOPEN \"no/x\" FOR INPUT AS #1\n", "")
	p.find()
	p.shows("error")
	p.running()
	p.keys("a")
	if code := p.ends(); code != 1 || !strings.Contains(p.err.String(), "Error 76: Path not found") {
		t.Errorf("exit code %d, stderr %q", code, &p.err)
	}
}

// At a scale that is no whole number the pixels stay sharp: no mixed colors.
func TestWindowResize(t *testing.T) {
	p := startWindow(t, "SCREEN 9\nFOR X = 0 TO 639 STEP 2: LINE (X, 0)-(X, 349), 4: NEXT\nPRINT \"text\"\nSLEEP\n", "")
	p.find()
	p.still(500 * time.Millisecond)
	var img image.Image
	for range 10 { // the program or the window manager may still set the first size
		p.xdo("windowsize", "WINDOW", "1000", "560")
		if img = p.still(time.Second); img.Bounds().Size() == image.Pt(1000, 560) {
			break
		}
	}
	if s := img.Bounds().Size(); s.X != 1000 || s.Y != 560 {
		t.Fatalf("size %v", s)
	}
	count := map[color.RGBA]int{}
	for y := range 560 {
		for x := range 1000 {
			count[color.RGBAModel.Convert(img.At(x, y)).(color.RGBA)]++
		}
	}
	if len(count) != 3 || count[color.RGBA{170, 0, 0, 255}] < 100000 {
		t.Errorf("colors %v, want black, red and white", count)
	}
}

// gorilla returns the game with the same random numbers in every run.
func gorilla(t *testing.T, replace ...string) string {
	src := example(t, "gorilla.bas")
	replace = append(replace, "RANDOMIZE (TIMER)", "RANDOMIZE 5", `PLAY "MBT160O1L8CDEDCDL4ECC"`, "")
	for i := 0; i < len(replace); i += 2 {
		if !strings.Contains(src, replace[i]) {
			t.Fatalf("gorilla.bas has no %q", replace[i])
		}
		src = strings.Replace(src, replace[i], replace[i+1], 1)
	}
	return src
}

// startGorilla starts the game and answers its questions with the defaults.
func startGorilla(t *testing.T, src, choice string) *windowProgram {
	p := startWindow(t, src, "")
	p.find()
	seen := map[[32]byte]bool{} // the stars around the title move
	for end := time.Now().Add(10 * time.Second); len(seen) < 3; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the stars of the title do not move")
		}
		small, _ := unscaled(p.picture(), 350)
		seen[sha256.Sum256(small.Pix)] = true
	}
	time.Sleep(500 * time.Millisecond) // the game throws keys away before it waits for one
	p.keys("space")
	for range 4 { // two names, the number of points, the gravity
		p.still(time.Second)
		p.keys("Return")
	}
	p.still(time.Second)
	p.keys(choice)
	return p
}

// The gorillas of the introduction, with their arms down and up.
func TestGorillaPoses(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	t.Parallel()
	p := startGorilla(t, gorilla(t, "CALL Rest(1)", "SLEEP", "CALL Rest(.3)", "SLEEP"), "v")
	p.shows("gorilla_down")
	p.keys("a")
	p.shows("gorilla_up")
}

// The city with the sun, one throw, and the city after it. The banana moves every
// 0.02 seconds.
func TestGorillaThrow(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	t.Parallel()
	p := startGorilla(t, gorilla(t, "CALL Rest(.02)",
		"CALL Rest(.02): OPEN \"steps\" FOR APPEND AS #9: PRINT #9, TIMER: CLOSE #9"), "p")
	p.shows("city")
	p.keys("4", "5", "Return")
	p.still(500 * time.Millisecond)
	p.keys("6", "0", "Return")
	p.shows("city_after")
	p.running()
	data, _ := os.ReadFile(filepath.Join(p.cmd.Dir, "steps"))
	times := strings.Fields(string(data))
	if len(times) < 20 {
		t.Fatalf("the banana moved %d times", len(times))
	}
	first, _ := strconv.ParseFloat(times[0], 64)
	last, _ := strconv.ParseFloat(times[len(times)-1], 64)
	step := (last - first) / float64(len(times)-1)
	t.Logf("%d steps of %.4f s", len(times), step)
	if step < 0.015 || step > 0.06 {
		t.Errorf("the banana moves every %.4f s, want about 0.02", step)
	}
}

// A window that waits for a key needs little processor time.
func TestWindowIdle(t *testing.T) {
	needTools(t, "Xvfb", "xdotool", "import", "openbox")
	for name, src := range map[string]string{
		"sleep": "SCREEN 9\nPRINT \"x\"\nSLEEP\n",
		"inkey": "SCREEN 9\nPRINT \"x\"\nDO: LOOP WHILE INKEY$ = \"\"\n",
		"input": "SCREEN 9\nINPUT A$\n",
		"text":  "SCREEN 9\nSCREEN 0\nPRINT \"x\"\nSLEEP\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := startWindow(t, src, "")
			p.find()
			time.Sleep(time.Second)
			before := p.cpu()
			time.Sleep(3 * time.Second)
			percent := float64(p.cpu()-before) / float64(3*time.Second) * 100
			t.Logf("%.1f %%", percent)
			if percent > 20 {
				t.Errorf("uses %.1f %% of a processor core", percent)
			}
		})
	}
}

// cpu returns the processor time that the program has used.
func (p *windowProgram) cpu() time.Duration {
	p.t.Helper()
	data, err := os.ReadFile("/proc/" + strconv.Itoa(p.cmd.Process.Pid) + "/stat")
	if err != nil {
		p.t.Fatal(err)
	}
	f := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	user, _ := strconv.Atoi(f[11])
	system, _ := strconv.Atoi(f[12])
	return time.Duration(user+system) * 10 * time.Millisecond // 100 ticks per second
}
