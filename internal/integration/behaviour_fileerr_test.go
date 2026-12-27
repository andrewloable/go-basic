package integration

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Errors of file statements reach the ON ERROR handler.
func TestBehaviourFileErr(t *testing.T) {
	const handler = "END\nH:\nPRINT \"err\"; ERR\nEND\n"
	trapped := func(name, stmts, want string) behaviourCase {
		return behaviourCase{name: name, vmSkip: vmNoOnError, src: "ON ERROR GOTO H\n" + stmts + "PRINT \"not trapped\"\n" + handler, want: want}
	}
	const write = "OPEN \"f.txt\" FOR OUTPUT AS #1\nPRINT #1, \"a\"\nCLOSE #1\n"
	runBehaviour(t, []behaviourCase{
		trapped("onerr_open", "OPEN \"nofile.txt\" FOR INPUT AS #1\n", "err 53"),
		trapped("onerr_open_dir", "OPEN \"nodir/x.txt\" FOR OUTPUT AS #1\n", "err 76"),
		trapped("onerr_kill", "KILL \"missing.txt\"\n", "err 53"),
		trapped("onerr_name", "NAME \"missing.txt\" AS \"b.txt\"\n", "err 53"),
		trapped("onerr_chdir", "CHDIR \"nodir\"\n", "err 76"),
		trapped("onerr_mkdir", "MKDIR \"nodir/sub\"\n", "err 76"),
		trapped("onerr_rmdir", "RMDIR \"nodir\"\n", "err 76"),
		trapped("onerr_not_open", "PRINT #3, \"x\"\n", "err 52"),
		trapped("onerr_already_open", write+"OPEN \"f.txt\" FOR INPUT AS #1\nOPEN \"f.txt\" FOR INPUT AS #1\n", "err 55"),
		trapped("onerr_mode", "OPEN \"f.txt\" FOR OUTPUT AS #1\nINPUT #1, A$\n", "err 54"),
		trapped("onerr_line_input", write+"OPEN \"f.txt\" FOR INPUT AS #1\nLINE INPUT #1, A$\nPRINT A$\nLINE INPUT #1, A$\n", "a err 62"),
		trapped("onerr_field", "OPEN \"f.dat\" AS #1 LEN = 4\nFIELD #1, 5 AS A$\n", "err 50"),
		trapped("onerr_get", "GET #1, 1\n", "err 52"),
		trapped("onerr_in_block", "FOR I = 1 TO 3\nIF I = 2 THEN\nKILL \"missing.txt\"\nEND IF\nPRINT I\nNEXT I\n", "1 err 53"),
		{name: "file_ok", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\n" + write + "OPEN \"f.txt\" FOR INPUT AS #1\nINPUT #1, A$\nCLOSE #1\nCLOSE #1\nPRINT A$\n" + handler, want: "a"},
		{name: "close_not_open", src: "CLOSE #1\nCLOSE\nPRINT \"ok\"\n", want: "ok"},
		{name: "binary_get_at_end", src: "OPEN \"f.bin\" FOR BINARY AS #1\nPUT$ 1, \"abc\"\nSEEK 1, 3\nGET$ 1, 5, A$\nGET$ 1, 5, B$\nCLOSE #1\nPRINT A$; LEN(B$)\n", want: "c 0"},
		{name: "random_ok", vmSkip: vmNoFields, src: "OPEN \"f.dat\" AS #1 LEN = 6\nFIELD #1, 4 AS A$, 2 AS B$\nLSET A$ = \"ab\"\nLSET B$ = \"cd\"\nPUT #1, 1\nGET #1, 1\nPRINT A$; B$\nCLOSE #1\n", want: "ab cd"},
		// The handler is part of the subroutine.
		{name: "onerr_in_gosub", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nGOSUB S\nPRINT \"back\"\nEND\nS:\nKILL \"missing.txt\"\nPRINT \"not trapped\"\nH:\nPRINT \"err\"; ERR\nRETURN\n", want: "err 53 back"},
	})
}

// runFatal runs a program that must end with an error message and exit code 1.
func runFatal(t *testing.T, src, wantErr, notOut string) {
	t.Helper()
	stdout, stderr, code := execBasic(t, buildBasic(t, src), "")
	if code != 1 {
		t.Errorf("exit code %d, want 1", code)
	}
	if got := strings.TrimSpace(stderr); got != wantErr {
		t.Errorf("stderr %q, want %q", got, wantErr)
	}
	if strings.Contains(stdout, notOut) {
		t.Errorf("stdout %q contains %q", stdout, notOut)
	}
}

func TestOpenFailureIsFatal(t *testing.T) {
	t.Parallel()
	runFatal(t, "OPEN \"nodir/x.txt\" FOR OUTPUT AS #1\nPRINT #1, \"data\"\nCLOSE #1\nPRINT \"finished\"\n",
		"Error 76: Path not found", "finished")
}

func TestReadPastEOFIsFatal(t *testing.T) {
	t.Parallel()
	runFatal(t, "OPEN \"e.txt\" FOR OUTPUT AS #1\nCLOSE #1\nOPEN \"e.txt\" FOR INPUT AS #1\nINPUT #1, A$\nPRINT \"finished\"\n",
		"Error 62: Input past end of file", "finished")
}

func TestFileErrorFatalCases(t *testing.T) {
	const kill = "KILL \"missing.txt\"\nPRINT \"finished\"\n"
	const handler = "END\nH:\nPRINT \"handler\"\n"
	for _, tc := range []struct{ name, src, wantErr, notOut string }{
		{"on_error_goto_0", "ON ERROR GOTO H\nON ERROR GOTO 0\n" + kill + handler, "Error 53: File not found", "handler"},
		{"in_handler", "ON ERROR GOTO H\nERROR 5\nEND\nH:\nKILL \"missing.txt\"\nPRINT \"finished\"\n", "Error 53: File not found", "finished"},
		{"error_statement", "ERROR 5\nPRINT \"finished\"\n", "Error 5: Illegal function call", "finished"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			runFatal(t, tc.src, tc.wantErr, tc.notOut)
		})
	}
}

// Data written before a fatal error must be on the disk, with and without the
// headless mode (the program runs in a goroutine without it).
func TestFatalErrorKeepsWrittenData(t *testing.T) {
	t.Parallel()
	bin := buildBasic(t, "OPEN \"out.txt\" FOR OUTPUT AS #1\nPRINT #1, \"data\"\nWRITE #1, 7\nERROR 5\n")
	for _, headless := range []string{"1", "0"} {
		file := filepath.Join(t.TempDir(), "out.txt")
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin)
		cmd.Dir = filepath.Dir(file)
		cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS="+headless)
		out, _ := cmd.CombinedOutput()
		if code := cmd.ProcessState.ExitCode(); code != 1 || norm(string(out)) != "Error 5: Illegal function call" {
			t.Errorf("headless=%s: exit code %d, output %q", headless, code, out)
		}
		if got, err := os.ReadFile(file); err != nil || norm(string(got)) != "data 7" {
			t.Errorf("headless=%s: file holds %q (%v), want %q", headless, got, err, "data 7")
		}
	}
}
