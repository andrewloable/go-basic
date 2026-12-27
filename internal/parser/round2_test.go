package parser

import (
	"strings"
	"testing"
)

func TestRound2Errors(t *testing.T) {
	for src, want := range map[string]string{
		"LOCK 1, 2\nF = 1: LOCK F\nUNLOCK 1\nLOCK = 5\nLOCK(1) = 4": "",
		"LOCK 1\nSUB LOCK (F)\nPRINT F\nEND SUB":                    "",
		"SUB A\nPRINT 1\nSUB B\nEND SUB":                            "3:1: SUB inside of another procedure",
		"SELECT CASE 1\nCASE IS AND 5\nEND SELECT":                  "2:9: expected =",
		"SELECT CASE 1\nCASE > 5\nCASE = 1, IS < 0\nEND SELECT":     "",
		"DIM":                                 "1:4: expected the name",
		"DIM A(3),":                           "1:10: expected the name",
		"DIM 5":                               "1:5: expected the name",
		"DIM POS(5)":                          "",
		"DIM B AS #":                          "1:10: expected the name of a type",
		"ERASE":                               "1:6: expected the name",
		"ON X GOTO":                           "1:10: expected a label",
		"OPEN \"a\" FOR RANDUM AS #1":         "1:14: OPEN mode must be",
		"OPEN \"a\" FOR INPUT #1":             "1:20: expected AS",
		"OPEN \"a\" FOR INPUT ACCESS X AS #1": "1:27: expected READ or WRITE",
		"OPEN \"a\" FOR RANDOM ACCESS READ WRITE LOCK READ AS #1 LEN = 5\nLOCK #1, 2\nUNLOCK #1, 2\nRESET": "",
		"OPEN \"a\" FOR BINARY SHARED AS 1":       "",
		"RESET: PRINT 1":                          "",
		"TYPE T\nX\nEND TYPE":                     "2:2: expected AS after the field name",
		"TYPE T\nA(3) AS INTEGER\nEND TYPE":       "2:2: expected AS after the field name",
		"LINE (1,2)-(3,4":                         "1:16: expected )",
		"PSET (1,2":                               "1:10: expected )",
		"CIRCLE (10,10 5":                         "1:15: expected )",
		"NAME \"a\" \"b\"":                        "1:10: expected AS",
		"FIELD #1, 5 A$":                          "1:13: expected AS",
		"DECLARE SUB":                             "1:12: expected the name",
		"PRINT FILEATTR(1, 1)":                    "1:7: FILEATTR is not supported",
		": PRINT 1\nIF 1 THEN\n: PRINT 2\nEND IF": "",
	} {
		_, errs := parse(src + "\n")
		got := strings.Join(errs, "\n")
		if want == "" && got != "" || !strings.HasPrefix(got, want) {
			t.Errorf("%q: %q, want %q", src, got, want)
		}
	}
}
