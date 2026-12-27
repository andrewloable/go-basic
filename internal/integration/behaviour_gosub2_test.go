package integration

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBehaviourGosub2(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "gosub_runs_off_end", src: `GOSUB B1
GOSUB S
PRINT "no"
END
R1:
PRINT "r"
RETURN
B1:
PRINT "b"
GOTO R1
S:
PRINT "main"
`, want: "b r main"},
		{name: "gosub_runs_off_end_sub", src: `CALL T
PRINT "after"
SUB T
GOSUB L
PRINT "no"
EXIT SUB
L:
PRINT "L"
END SUB
`, want: "L after"},
		{name: "gosub_runs_off_end_nested", src: `CALL T
PRINT "after"
SUB T
GOSUB A
PRINT "no"
EXIT SUB
A:
GOSUB B
PRINT "no"
RETURN
B:
PRINT "B"
END SUB
`, want: "B after"},
		{name: "gosub_runs_off_end_function", src: `PRINT F(1)
FUNCTION F(X)
F = 5
GOSUB L
F = 6
EXIT FUNCTION
L:
PRINT "L"
END FUNCTION
`, want: "L 5"},
		{name: "exit_function", src: `PRINT F(1)
PRINT F(2)
FUNCTION F(X)
F = 5
IF X = 1 THEN EXIT FUNCTION
F = 6
END FUNCTION
`, want: "5 6"},
		{name: "gosub_runs_off_end_def_fn", src: `DEF FNA(X)
GOSUB L
PRINT "no"
EXIT DEF
L:
PRINT "L"
END DEF
PRINT FNA(2)
`, want: "L 0"},
		{name: "gosub_last_if_can_pass", src: `A = 1
GOSUB S
PRINT "back"
A = 2
GOSUB S
PRINT "no"
END
S:
PRINT A
IF A = 1 THEN RETURN
`, want: "1 back 2"},
		{name: "gosub_last_if_ends", src: `A = 1
GOSUB S
PRINT "back"
END
S:
IF A = 1 THEN
PRINT "x"
RETURN
ELSE
GOTO S
END IF
`, want: "x back"},
		{name: "const_in_sub_gosub", src: `CALL T
SUB T
CONST K = 7
CONST B = "b"
X = K + 1
GOSUB L
EXIT SUB
L:
PRINT K; B; X
RETURN
END SUB
`, want: "7 b 8"},
		{name: "const_in_sub_goto", src: `CALL T
SUB T
GOTO M
M:
CONST K = 7
IF K = 8 THEN GOTO N
PRINT K
N:
END SUB
`, want: "7"},
		{name: "gosub_shared_tail_before", src: `GOTO Start
R1:
PRINT "tail"
RETURN
Start:
GOSUB B1
GOSUB B2
PRINT "end"
END
B1:
PRINT "b1"
GOTO R1
B2:
PRINT "b2"
GOTO R1
`, want: "b1 tail b2 tail end"},
		{name: "gosub_shared_tail_blocks", src: `GOTO Start
R1:
FOR I = 1 TO 2
PRINT I
NEXT
SELECT CASE I
CASE 3
PRINT "three"
END SELECT
RETURN
Start:
DIM Q(3)
GOSUB B1
PRINT Q(1)
END
B1:
Q(1) = 9
IF Q(1) = 9 THEN GOTO R1
RETURN
`, want: "1 2 three 9"},
	})
}

// The file is complete when the program ends inside a subroutine.
func TestGosubRunsOffEndClosesFiles(t *testing.T) {
	t.Parallel()
	bin := buildBasic(t, `OPEN "out.txt" FOR OUTPUT AS #1
OPEN "rec.dat" AS #2 LEN = 4
FIELD #2, 4 AS A$
GOSUB S
PRINT #1, "no"
END
S:
PRINT #1, "last"
LSET A$ = "abcd"
PUT #2, 1
`)
	cmd := exec.Command(bin)
	cmd.Dir = t.TempDir()
	cmd.Env = append(os.Environ(), "GOBASIC_HEADLESS=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("run: %v\n%s", err, out)
	}
	for name, want := range map[string]string{"out.txt": "last", "rec.dat": "abcd"} {
		got, err := os.ReadFile(filepath.Join(cmd.Dir, name))
		if err != nil || strings.TrimSpace(string(got)) != want {
			t.Errorf("%s: got %q (error %v), want %q", name, got, err, want)
		}
	}
}
