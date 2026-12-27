package integration

import "testing"

// BASIC names that the generated Go code uses itself. LEN, STRING and
// APPEND are not variables here, because they are keywords of BASIC.
func TestBehaviourNames(t *testing.T) {
	runBehaviour(t, []behaviourCase{
		{name: "reserved_make", want: "3", src: "make = 3\nDIM a(3)\na(1) = make\nPRINT a(1)\n"},
		{name: "reserved_all", want: "8 2", src: "rt = 1: fmt = 1: math = 1: os = 1: cap = 1: panic = 1: fm = 1: rng = 1\n" +
			"DIM a(3)\nPRINT rt + fmt + math + os + cap + panic + fm + rng\na(1) = SQR(4)\nPRINT a(1)\n"},
		{name: "reserved_prefix", want: "5", src: "end_0 = 5\nFOR I = 1 TO 2\nNEXT I\nPRINT end_0\n"},
		{name: "reserved_data", want: "4 2 3", src: "dataIdx = 4\ndataPool = 2\nREAD A\nPRINT dataIdx; dataPool; A\nDATA 3\n"},
		{name: "reserved_temp", want: "9 7", src: "v_ = 9\ntv_ = 3\nREAD tv_\nPRINT v_; tv_\nDATA 7\n"},
		{name: "reserved_procs", want: "1 2 5", src: "CALL init\nCALL main(2)\nPRINT new(4)\nSUB init\nPRINT 1\nEND SUB\nSUB main(print_)\nPRINT print_\nEND SUB\nFUNCTION new(copy)\nnew = copy + 1\nEND FUNCTION\n"},
		{name: "reserved_array", want: "6 2", src: "DIM byte(4), int16%(2)\nbyte(2) = 6\nint16%(1) = 2\nPRINT byte(2); int16%(1)\n"},
		{name: "reserved_field", want: "3", src: "TYPE T\nmin AS INTEGER\nEND TYPE\nDIM max AS T\nmax.min = 3\nPRINT max.min\n"},
	})
}
