package runtime

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

// typeKeys puts keys into the input of the console, as the keyboard driver does: a
// key-down and a key-up event for each.
func typeKeys(keys ...inputRecord) {
	for _, k := range keys {
		k.EventType, k.RepeatCount = keyEventType, 1
		for _, down := range []int32{1, 0} {
			k.KeyDown = down
			var n uint32
			kernel32.NewProc("WriteConsoleInputW").Call(os.Stdin.Fd(), uintptr(unsafe.Pointer(&k)), 1, uintptr(unsafe.Pointer(&n)))
		}
	}
}

func typeText(s string) {
	for _, r := range s {
		typeKeys(inputRecord{UnicodeChar: uint16(r)})
	}
}

// consoleSession is the program that runs in the console. It returns what it read.
func consoleSession() (got []string) {
	add := func(s string, err error) {
		if err != nil {
			s = err.Error()
		}
		got = append(got, s)
	}
	Inkey()
	typeText("aé")
	typeKeys(inputRecord{VirtualScanCode: 0x48}, inputRecord{VirtualScanCode: 0x44}, inputRecord{UnicodeChar: 13})
	for range 5 {
		add(Inkey(), nil)
	}
	add(Inkey(), nil) // no more

	typeText("hello12") // pasted
	add(InputChars(5))
	add(InputChars(2))

	begin := time.Now()
	time.AfterFunc(400*time.Millisecond, func() { typeText("x") })
	SleepKey()
	if d := time.Since(begin); d < 300*time.Millisecond {
		add("SLEEP waited only "+d.String(), nil)
	}

	Inkey() // raw mode
	add("shell", ShellStatement("echo from the shell"))
	typeText("line\r")
	add(InputPrompt(""))
	return got
}

// The keyboard functions work in a console. The test starts itself in a new one.
func TestConsole(t *testing.T) {
	const env = "GOBASIC_TEST_CONSOLE"
	if file := os.Getenv(env); file != "" {
		in, err := os.OpenFile("CONIN$", os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		out, err := os.OpenFile("CONOUT$", os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		kernel32.NewProc("SetStdHandle").Call(stdInputHandle, in.Fd())
		os.Stdin, os.Stdout = in, out
		setStdin(stdinFile{})
		data, _ := json.Marshal(toBytes(consoleSession()))
		if err := os.WriteFile(file, data, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	file := filepath.Join(t.TempDir(), "result")
	cmd := exec.Command(os.Args[0], "-test.run=^TestConsole$", "-test.timeout=20s")
	cmd.Env = append(os.Environ(), env+"="+file)
	const createNewConsole = 0x10
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole, HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var got [][]byte
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := toBytes([]string{"a", "\x82", "\x00\x48", "\x00\x44", "\r", "", "hello", "12", "shell", "line"})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// toBytes keeps bytes that are not UTF-8 in JSON.
func toBytes(list []string) (b [][]byte) {
	for _, s := range list {
		b = append(b, []byte(s))
	}
	return b
}
