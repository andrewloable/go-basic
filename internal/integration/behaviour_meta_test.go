package integration

import "testing"

func TestBehaviourMeta(t *testing.T) {
	const debug = "$IF %DEBUG\nPRINT \"debug\"\n$ELSE\nPRINT \"release\"\n$ENDIF\n"
	runBehaviour(t, []behaviourCase{
		{name: "meta_false", src: "%DEBUG = 0\n" + debug, want: "release"},
		{name: "meta_true", src: "%DEBUG = -1\n" + debug, want: "debug"},
		{name: "meta_compare", src: "%S = 2\n$IF %S = 1\nPRINT \"one\"\n$ELSEIF %S = 2\nPRINT \"two\"\n$ELSE\nPRINT \"x\"\n$ENDIF\n", want: "two"},
		{name: "meta_first_match_only", src: "%S = 1\n$IF %S = 1\nPRINT \"one\"\n$ELSEIF %S = 1\nPRINT \"two\"\n$ELSE\nPRINT \"x\"\n$ENDIF\nPRINT \"end\"\n", want: "one end"},
		{name: "meta_nested", src: "$IF 0\nPRINT \"a\"\n$IF 1\nPRINT \"b\"\n$ELSE\nPRINT \"c\"\n$ENDIF\nPRINT \"d\"\n$ENDIF\nPRINT \"end\"\n", want: "end"},
		{name: "meta_nested_true", src: "$IF 1\nPRINT \"a\"\n$IF 0\nPRINT \"b\"\n$ELSE\nPRINT \"c\"\n$ENDIF\nPRINT \"d\"\n$ELSE\nPRINT \"e\"\n$ENDIF\n", want: "a c d"},
		{name: "meta_in_blocks", src: "%A = 0\nFOR I = 1 TO 2\n$IF %A\nPRINT \"no\"\n$ELSE ' comment\nPRINT I\n$ENDIF\nNEXT I\nCALL S\nEND\nSUB S\n$IF %A\nPRINT \"no\"\n$ELSE\nPRINT \"sub\"\n$ENDIF\nEND SUB\n", want: "1 2 sub"},
		{name: "meta_line_numbers", src: "10 %A = 0\n20 $IF %A\n30 PRINT \"no\"\n40 $ELSE\n50 PRINT \"yes\"\n60 $ENDIF\n", want: "yes"},
		{name: "meta_undefined", src: debug, want: "release"},
		{name: "const_in_expr", src: "%N = 5\nPRINT %N + 1\n", want: "6"},
		{name: "const_negative", src: "%N = -5\nPRINT -%N; 3 - %N; %n\n", want: "5 8 -5"},
		{name: "const_long", src: "%N = 100000\nA& = %N\nPRINT A&\n", want: "100000"},
		{name: "const_keyword_name", src: "%SCREEN = 2\nPRINT \"s\" %SCREEN\n", want: "s 2"},
	})
}
