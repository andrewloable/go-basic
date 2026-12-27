package integration

import "testing"

// A BASIC string is a sequence of bytes, also for codes 128 to 255.
func TestBehaviourBytes(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "chr_high", src: "A$ = CHR$(200)\nPRINT LEN(A$); ASC(A$); LEN(STRING$(3, 200))\nB$ = \"x\"\nPRINT STRING$(3, B$)\n", want: "1 200 3 xxx"},
		{name: "chr_file_roundtrip", src: "OPEN \"t.bin\" FOR BINARY AS #1\nPUT$ 1, CHR$(0) + CHR$(128) + CHR$(255)\nCLOSE #1\nOPEN \"t.bin\" FOR BINARY AS #1\nGET$ 1, 3, R$\nCLOSE #1\nPRINT ASC(MID$(R$, 1, 1)); ASC(MID$(R$, 2, 1)); ASC(MID$(R$, 3, 1))\n", want: "0 128 255"},
		{name: "chr_print_raw", src: "PRINT CHR$(200);\n", want: "\xc8", exact: true},
		{name: "string_args", src: "E$ = \"\"\nPRINT STRING$(2, \"*-\")\nPRINT STRING$(2, LEFT$(\"ab\", 1))\nPRINT LEN(STRING$(2, E$)); ASC(STRING$(2, E$))\n", want: "** aa 2 0"},
		{name: "ucase_binary", src: "A$ = UCASE$(MKI$(200))\nPRINT LEN(A$); CVI(A$)\nPRINT UCASE$(\"abC\")\nPRINT LCASE$(\"ABc\")\n", want: "2 200 ABC abc"},
	})
}
