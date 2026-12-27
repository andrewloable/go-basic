package lexer

import (
	"strings"
	"testing"
)

// words returns the tokens of src as "NAME" or "NAME:literal" for names and
// numbers, without the last EOF.
func words(src string) string {
	var out []string
	for _, tok := range New(src).AllTokens() {
		s := TokenName(tok.Type)
		switch tok.Type {
		case TOKEN_EOF:
			continue
		case TOKEN_IDENTIFIER, TOKEN_LABEL, TOKEN_INTEGER, TOKEN_SINGLE, TOKEN_DOUBLE, TOKEN_HEX,
			TOKEN_STRING, TOKEN_COMMENT:
			s += ":" + tok.Literal
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestOldSpellings(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"print_file", `PRINT#1,"a"`, "PRINT HASH INTEGER:1 COMMA STRING:a"},
		{"print_file_lower", `print#1`, "PRINT HASH INTEGER:1"},
		{"line_input_file", `LINE INPUT#1`, "LINE INPUT HASH INTEGER:1"},
		{"write_close_file", `WRITE#1:CLOSE#1`, "WRITE HASH INTEGER:1 COLON CLOSE HASH INTEGER:1"},
		{"get_put_file", `GET#1:PUT#1`, "GET HASH INTEGER:1 COLON PUT HASH INTEGER:1"},
		{"field_seek_file", `FIELD#1:SEEK#1`, "FIELD HASH INTEGER:1 COLON SEEK HASH INTEGER:1"},
		{"as_file", `AS#1`, "AS HASH INTEGER:1"},
		{"double_name", `A# = 1`, "IDENTIFIER:A# EQ INTEGER:1"},
		{"print_double", `PRINT A#`, "PRINT IDENTIFIER:A#"},
		{"double_then_number", `X = B#1`, "IDENTIFIER:X EQ IDENTIFIER:B# INTEGER:1"},
		{"input_dollar", `INPUT$(1)`, "IDENTIFIER:INPUT$ LPAREN INTEGER:1 RPAREN"},

		{"question", `? "A":?#1`, "PRINT STRING:A COLON PRINT HASH INTEGER:1"},
		{"question_text", `REM ?` + "\n" + `DATA ?`, "COMMENT:? EOL DATA STRING:?"},

		{"go_to", `GO TO 100`, "GOTO INTEGER:100"},
		{"go_sub", "go  sub X", "GOSUB IDENTIFIER:X"},
		{"go_to_then", `IF A THEN GO TO 5 ELSE GO SUB 6`, "IF IDENTIFIER:A THEN GOTO INTEGER:5 ELSE GOSUB INTEGER:6"},
		{"go_to_on", `ON X GO TO 5,6`, "ON IDENTIFIER:X GOTO INTEGER:5 COMMA INTEGER:6"},
		{"go_variable", `GO = 5`, "IDENTIFIER:GO EQ INTEGER:5"},
		{"go_for", `FOR I = GO TO 9`, "FOR IDENTIFIER:I EQ IDENTIFIER:GO TO INTEGER:9"},
		{"go_case", `CASE GO TO 9`, "CASE IDENTIFIER:GO TO INTEGER:9"},
		{"go_name", `GO TOP`, "IDENTIFIER:GO IDENTIFIER:TOP"},
		{"go_label", `GO: X`, "LABEL:GO IDENTIFIER:X"},
		{"go_end", `GO`, "IDENTIFIER:GO"},

		{"continue", "A = 1 + _\n 2", "IDENTIFIER:A EQ INTEGER:1 PLUS INTEGER:2"},
		{"continue_crlf_twice", "A = _ \r\n _\r\n2\r\nB", "IDENTIFIER:A EQ INTEGER:2 EOL IDENTIFIER:B"},
		{"continue_comment", "REM a _\nB", "COMMENT:a _ EOL IDENTIFIER:B"},
		{"continue_quote_comment", "'a _\nB", "COMMENT:a _ EOL IDENTIFIER:B"},
		{"continue_string", "\"a _\"\nB", "STRING:a _ EOL IDENTIFIER:B"},
		{"continue_name", "A_\nB", "IDENTIFIER:A_ EOL IDENTIFIER:B"},
		{"continue_data", "DATA 1, a _\nB", "DATA INTEGER:1 COMMA STRING:a _ EOL IDENTIFIER:B"},

		{"dim_colon", `DIM A(5:8), B(1:F(2):3): X`, "DIM IDENTIFIER:A LPAREN INTEGER:5 TO INTEGER:8 RPAREN COMMA " +
			"IDENTIFIER:B LPAREN INTEGER:1 TO IDENTIFIER:F LPAREN INTEGER:2 RPAREN TO INTEGER:3 RPAREN COLON IDENTIFIER:X"},
		{"colon_no_dim", `DIM A(1): B = (1:C`, "DIM IDENTIFIER:A LPAREN INTEGER:1 RPAREN COLON " +
			"IDENTIFIER:B EQ LPAREN INTEGER:1 COLON IDENTIFIER:C"},

		{"to_glued", `I=1TO5STEP2`, "IDENTIFIER:I EQ INTEGER:1 TO INTEGER:5 STEP INTEGER:2"},
		{"to_exponent", `1D5TO7`, "DOUBLE:1D5 TO INTEGER:7"},
		{"to_exponent_e", `1E5TO7`, "SINGLE:1E5 TO INTEGER:7"},
		{"hex_digits", `&H1E`, "HEX:1E"},
		{"hex_to", `&H1ETO5`, "HEX:1E TO INTEGER:5"},
		{"else_no_exponent", `4ELSE 5`, "INTEGER:4 ELSE INTEGER:5"},
		{"mod_glued", `=7MOD4`, "EQ INTEGER:7 MOD INTEGER:4"},
		{"then_glued", "IF A=4THEN8", "IF IDENTIFIER:A EQ INTEGER:4 THEN INTEGER:8"},
		{"then_line", "IF A THEN100ELSE200\n100 X\n200 Y",
			"IF IDENTIFIER:A THEN INTEGER:100 ELSE INTEGER:200 EOL INTEGER:100 IDENTIFIER:X EOL INTEGER:200 IDENTIFIER:Y"},
		{"goto_line", "10 GOTO10\n20 GOSUB10", "INTEGER:10 GOTO INTEGER:10 EOL INTEGER:20 GOSUB INTEGER:10"},
		{"then_name", "THEN100 = 1", "IDENTIFIER:THEN100 EQ INTEGER:1"},
		{"goto_suffix_name", "10 GOTO10% = 1", "INTEGER:10 IDENTIFIER:GOTO10% EQ INTEGER:1"},
		{"to_name", "TO5 = 1", "IDENTIFIER:TO5 EQ INTEGER:1"},
		{"name_after_line_number", "10STEP1 = 5", "INTEGER:10 IDENTIFIER:STEP1 EQ INTEGER:5"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := words(tc.src); got != tc.want {
				t.Errorf("got  %s\nwant %s", got, tc.want)
			}
		})
	}
}

// The tokens after a changed spelling must keep their positions.
func TestOldSpellingPositions(t *testing.T) {
	for _, tc := range []struct {
		src       string
		line, col int
	}{
		{"X = _\n _\n  Z", 3, 3},
		{"PRINT#Z", 1, 7},
		{"GO TO Z", 1, 7},
		{"I=1TO5 Z", 1, 8},
		{"GOTO5 Z\n5 X", 1, 7},
	} {
		found := false
		for _, tok := range New(tc.src).AllTokens() {
			if tok.Literal == "Z" {
				found = true
				if tok.Line != tc.line || tok.Column != tc.col {
					t.Errorf("%q: Z at %d:%d, want %d:%d", tc.src, tok.Line, tok.Column, tc.line, tc.col)
				}
			}
		}
		if !found {
			t.Errorf("%q: no token Z", tc.src)
		}
	}
}
