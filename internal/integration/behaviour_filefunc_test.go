package integration

import "testing"

// LOF, LOC, SEEK(), FREEFILE, the old OPEN syntax, KILL, NAME and RMDIR.
func TestBehaviourFileFunc(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "open_old_syntax", src: "OPEN \"O\", #1, \"t.txt\"\nPRINT #1, \"abc\"\nCLOSE #1\nF = FREEFILE\nOPEN \"t.txt\" FOR INPUT AS #F\nPRINT F; LOF(F)\n", want: "1 5"},
		{name: "freefile_two", src: "OPEN \"a.txt\" FOR OUTPUT AS #1\nPRINT FREEFILE\n", want: "2"},
		{name: "freefile_in_open", src: "OPEN \"a.txt\" FOR OUTPUT AS FREEFILE\nPRINT #1, \"x\"\nPRINT FREEFILE; LOF(1)\n", want: "2 3"},
		{name: "lof_before_close", src: "OPEN \"O\", #1, \"t.txt\"\nPRINT #1, \"abc\"\nPRINT LOF(1)\nCLOSE\n", want: "5"},
		{name: "open_default_random", vmSkip: vmNoFields, src: "OPEN \"r.dat\" AS #1 LEN = 4\nFIELD #1, 4 AS A$\nLSET A$ = \"val\"\nPUT #1, 1\nLSET A$ = \"zz\"\nGET #1, 1\nPRINT A$\n", want: "val"},
		{name: "open_old_random", vmSkip: vmNoFields, src: "OPEN \"R\", 1, \"r.dat\", 4\nFIELD #1, 4 AS A$\nLSET A$ = \"v\"\nPUT #1\nPUT #1\nPRINT LOF(1)\n", want: "8"},
		{name: "old_append_input", src: "OPEN \"O\", #1, \"t.txt\"\nPRINT #1, \"abc\"\nCLOSE\nOPEN \"A\", #1, \"t.txt\"\nPRINT #1, \"de\"\nCLOSE\nOPEN \"I\", #1, \"t.txt\"\nWHILE NOT EOF(1)\nLINE INPUT #1, A$\nPRINT A$; LOC(1); SEEK(1)\nWEND\nIF EOF(1) THEN PRINT \"end\"\n", want: "abc 5 6 de 9 10 end"},
		{name: "fre_string", src: "A$ = \"x\"\nB$ = \"y\"\nIF FRE(A$ + B$) >= 0 AND FRE(LEFT$(A$, 1)) >= 0 AND FRE(\"\") >= 0 THEN PRINT \"ok\"\n", want: "ok"},
		{name: "command_no_parens", src: "C$ = COMMAND$\nPRINT \"[\" + COMMAND$ + C$ + \"]\"\nIF COMMAND$ = \"\" THEN PRINT \"none\"\n", want: "[] none"},
		{name: "kill_wildcard", vmSkip: vmNoOnError, src: "FOR I = 1 TO 2\nOPEN \"f\" + CHR$(48 + I) + \".tmp\" FOR OUTPUT AS #1\nCLOSE\nNEXT I\nON ERROR GOTO H\nKILL \"f?.tmp\"\nPRINT \"deleted\"\nKILL \"*.tmp\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "deleted err 53"},
		{name: "kill_directory", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nMKDIR \"d\"\nKILL \"d\"\nPRINT \"not trapped\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "err 53"},
		{name: "name_existing", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nOPEN \"O\", #1, \"t.txt\"\nPRINT #1, \"abc\"\nCLOSE\nOPEN \"O\", #1, \"u.txt\"\nCLOSE\nNAME \"u.txt\" AS \"t.txt\"\nPRINT \"not trapped\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "err 58"},
		{name: "rmdir_file", vmSkip: vmNoOnError, src: "ON ERROR GOTO H\nOPEN \"O\", #1, \"t.txt\"\nPRINT #1, \"abc\"\nCLOSE\nRMDIR \"t.txt\"\nPRINT \"not trapped\"\nEND\nH:\nPRINT \"err\"; ERR\nEND\n", want: "err 76"},
	})
}

// Without an ON ERROR handler, the error of a file function is fatal.
func TestFileFuncNotOpenIsFatal(t *testing.T) {
	for _, fn := range []string{"EOF", "LOF", "LOC", "SEEK"} {
		t.Run(fn, func(t *testing.T) {
			t.Parallel()
			runFatal(t, "PRINT "+fn+"(1)\nPRINT \"finished\"\n", "Error 52: Bad file number", "finished")
		})
	}
	t.Run("while_not_eof", func(t *testing.T) {
		t.Parallel()
		runFatal(t, "WHILE NOT EOF(1)\nWEND\nPRINT \"finished\"\n", "Error 52: Bad file number", "finished")
	})
}
