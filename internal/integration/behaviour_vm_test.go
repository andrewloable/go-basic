package integration

import "testing"

// Differences between the VM and compiled programs that were fixed.
func TestBehaviourVM(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "vm_product_is_float", src: "T = 1: D# = 1\nFOR I = 1 TO 30\nT = T * I: D# = D# * I\nNEXT\nPRINT T > 1E+30; D# > 1D+30\n", want: "-1 -1"},
		{name: "vm_static_redim", src: "CALL S\nCALL S\nSUB S\nSTATIC A()\nREDIM A(20)\nA(15) = A(15) + 1\nPRINT A(15)\nEND SUB\n", want: "1 1"},
		{name: "vm_implicit_string_array", src: "PRINT \"[\"; A$(3); \"]\"\nREAD B$(10)\nPRINT B$(10)\nDATA x\n", want: "[] x"},
		{name: "vm_erase_local", src: "CALL S\nSUB S\nDIM A(3)\nA(1) = 4\nERASE A\nREDIM A(20)\nPRINT A(1); A(20)\nEND SUB\n", want: "0 0"},
		{name: "vm_const_expression", src: "CONST A = 7 MOD 4\nCONST B = A * 2 ^ 3\nCONST C$ = \"a\" + \"b\"\nPRINT A; B; C$; -B\n", want: "3 24 ab-24"},
		{name: "vm_result_suffix", src: "PRINT F(1)\nFUNCTION F (N)\nF! = N + 1\nF$ = \"x\"\nEND FUNCTION\n", want: "2"},
	})
}
