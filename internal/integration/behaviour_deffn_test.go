package integration

import "testing"

func TestBehaviourDefFn(t *testing.T) {
	const assignAndArgs = `DEF FNT(N)
FNT = N
IF N > 10 THEN FNT = 10
END DEF
DEF FNH#(A#, B#) = A# + B#
X! = 1.5
Y% = 2
PRINT FNT(20); FNH#(X!, Y%)
`
	runBehaviour(t, []behaviourCase{
		{name: "deffn_assign_and_args", want: "10 3.5", src: assignAndArgs},
		{name: "deffn_space", want: "8", src: "DEF FN Foo%(N) = N * 2\nPRINT FN Foo%(4)\n"},
		{name: "deffn_space_mixed", want: "8 10 6", src: "DEF FN Foo%(N) = N * 2\nPRINT FNFOO%(4); FN foo%(5)\nDEF FNBar%(N)\nFN Bar% = N * 2\nEND DEF\nPRINT FN bar%(3)\n"},
		{name: "deffn_space_no_args", want: "7 hi", src: "DEF FN Seven = 7\nDEF FN Hi$\nFN Hi$ = \"hi\"\nEND DEF\nPRINT FN Seven; FN Hi$\n"},
		{name: "deffn_space_statement", want: "in x", src: "DEF FN Say$(A$)\nPRINT \"in \"; A$\nFN Say$ = A$\nEND DEF\nFN Say$(\"x\")\n"},
		{name: "deffn_exit", want: "1 2", src: "DEF FNE(N)\nFNE = 1\nIF N = 0 THEN EXIT DEF\nFNE = 2\nEND DEF\nPRINT FNE(0); FNE(1)\n"},
		{name: "deffn_exit_in_gosub", want: "1 3", src: "DEF FNE(N)\nFNE = 1\nGOSUB Check\nFNE = 3\nEXIT DEF\nCheck:\nIF N = 0 THEN EXIT DEF\nRETURN\nEND DEF\nPRINT FNE(0); FNE(1)\n"},
		{name: "deffn_recursive", want: "120", src: "DEF FNFact#(N%)\nIF N% < 2 THEN\nFNFact# = 1\nELSE\nFNFact# = N% * FNFact#(N% - 1)\nEND IF\nEND DEF\nPRINT FNFact#(5)\n"},
		{name: "deffn_recursive_no_suffix", want: "3", src: "DEF FNR(N)\nIF N > 3 THEN\nFNR = FNR(N - 1)\nELSE\nFNR = N\nEND IF\nEND DEF\nPRINT FNR(6)\n"},
		{name: "deffn_by_value", want: "6 5", src: "DEF FNV(N)\nN = N + 1\nFNV = N\nEND DEF\nA = 5\nPRINT FNV(A); A\n"},
		{name: "deffn_unread_local", want: "3", src: "DEF FNU(N)\nK = 4\nFNU = N\nEND DEF\nPRINT FNU(3)\n"},
		{name: "deffn_string", want: "[x] <y>", src: "DEF FNS$(A$) = \"[\" + A$ + \"]\"\nDEF FNM$(A$)\nFNM$ = \"<\" + A$\nFNM$ = FNM$ + \">\"\nEND DEF\nPRINT FNS$(\"x\"); \" \"; FNM$(\"y\")\n"},
	})
}
