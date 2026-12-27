package vm

import (
	"strings"
	"testing"
)

// ---------------------------------------------------------------------------
// Test: basic push/pop
// ---------------------------------------------------------------------------

func TestPushPop(t *testing.T) {
	chunk := makeChunk(
		[]Value{IntVal(42), FloatVal(3.14), StringVal("hello")},
		[]Instruction{
			{Op: OpPush, Operand: 0},  // push 42
			{Op: OpPush, Operand: 1},  // push 3.14
			{Op: OpPush, Operand: 2},  // push "hello"
			{Op: OpPop},               // pop "hello"
			{Op: OpPop},               // pop 3.14
			{Op: OpHalt},
		},
	)

	vm := NewVM(chunk)
	var buf strings.Builder
	vm.SetOutput(&buf)
	err := vm.Run()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// After execution, stack should have one item: 42
	if vm.sp != 1 {
		t.Fatalf("expected sp=1, got %d", vm.sp)
	}
	v := vm.stack[0]
	if v.Type != ValInt || v.Int != 42 {
		t.Fatalf("expected Int(42), got %s", v)
	}
}

func TestDup(t *testing.T) {
	chunk := makeChunk(
		[]Value{IntVal(7)},
		[]Instruction{
			{Op: OpPush, Operand: 0}, // push 7
			{Op: OpDup},              // dup -> 7, 7
			{Op: OpHalt},
		},
	)

	vm := NewVM(chunk)
	var buf strings.Builder
	vm.SetOutput(&buf)
	err := vm.Run()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if vm.sp != 2 {
		t.Fatalf("expected sp=2, got %d", vm.sp)
	}
	if vm.stack[0].Int != 7 || vm.stack[1].Int != 7 {
		t.Fatal("DUP did not duplicate the value correctly")
	}
}

// ---------------------------------------------------------------------------
// Test: variables (LOAD/STORE)
// ---------------------------------------------------------------------------

func TestLoadStore(t *testing.T) {
	chunk := makeChunk(
		[]Value{IntVal(42), StringVal("x")},
		[]Instruction{
			{Op: OpPush, Operand: 0},   // push 42
			{Op: OpStore, Operand: 1},  // store into "x"
			{Op: OpLoad, Operand: 1},   // load "x"
			{Op: OpHalt},
		},
	)
	vm, _ := runVM(t, chunk)
	if vm.sp != 1 {
		t.Fatalf("expected sp=1, got %d", vm.sp)
	}
	if vm.stack[0].Int != 42 {
		t.Fatalf("expected 42, got %s", vm.stack[0])
	}
}

func TestLoadUninitialized(t *testing.T) {
	// Loading an uninitialized variable should return 0.
	chunk := makeChunk(
		[]Value{StringVal("y")},
		[]Instruction{
			{Op: OpLoad, Operand: 0},
			{Op: OpHalt},
		},
	)
	vm, _ := runVM(t, chunk)
	if vm.stack[0].Type != ValInt || vm.stack[0].Int != 0 {
		t.Fatalf("expected Int(0), got %s", vm.stack[0])
	}
}

// ---------------------------------------------------------------------------
// Test: NOP and LINE
// ---------------------------------------------------------------------------

func TestNopAndLine(t *testing.T) {
	chunk := makeChunk(
		[]Value{IntVal(1)},
		[]Instruction{
			{Op: OpNop},
			{Op: OpLine, Operand: 100},
			{Op: OpPush, Operand: 0},
			{Op: OpHalt},
		},
	)
	vm, _ := runVM(t, chunk)
	if vm.sp != 1 || vm.stack[0].Int != 1 {
		t.Fatal("NOP/LINE should not affect execution")
	}
}

// ---------------------------------------------------------------------------
// Test: error includes line number
// ---------------------------------------------------------------------------

func TestRuntimeErrorLineNumber(t *testing.T) {
	chunk := &Chunk{
		Code: []Instruction{
			{Op: OpPush, Operand: 0},
			{Op: OpPush, Operand: 1},
			{Op: OpDiv},
			{Op: OpHalt},
		},
		Constants: []Value{FloatVal(1.0), FloatVal(0.0)},
		Lines:     []int{10, 10, 10, 20},
	}
	vm := NewVM(chunk)
	err := vm.Run()
	if err == nil {
		t.Fatal("expected error")
	}
	if !strings.Contains(err.Error(), "line 10") {
		t.Fatalf("expected 'line 10' in error, got: %s", err)
	}
}

// ---------------------------------------------------------------------------
// Test: execNeg — float path
// ---------------------------------------------------------------------------

func TestExecNegFloat(t *testing.T) {
	// Negating a float variable exercises the float branch in execNeg.
	src := `
x = 3.5
PRINT -x
`
	out := compileAndRun(t, src)
	if !strings.Contains(out, "-3.5") && !strings.Contains(out, "-3") {
		t.Errorf("-x where x=3.5: expected '-3.5', got %q", out)
	}
}

// ---------------------------------------------------------------------------
// Test: conversion to INTEGER and LONG, array bounds
// ---------------------------------------------------------------------------

func TestVMIntegerConversionAndBounds(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"conv_literal", "A% = 2.7\nPRINT A%", "3"},
		{"conv_round", "X = 2.7\nA% = X\nPRINT A%\nPRINT 7.6 \\ 2; 7.6 MOD 3; 2.5 AND 1; NOT 2.7\n" +
			"FOR I% = 32766 TO 32767\nC% = C% + 1\nNEXT I%\nPRINT C%", "3 4 2 0 -4 2"},
		{"for_down_long", "DIM I AS LONG\nFOR I = -2147483647 TO -2147483648 STEP -1\nC = C + 1\nNEXT\nPRINT C", "2"},
		{"neg_lower", "DIM A(-5 TO 5)\nA(-3) = 9\nPRINT A(-3); LBOUND(A); UBOUND(A)", "9 -5 5"},
		{"lower_2d", "DIM G(1 TO 2, 3 TO 4)\nG(2,3) = 8\nPRINT G(2,3); UBOUND(G,2)", "8 4"},
		{"option_base", "OPTION BASE 1\nDIM A(3)\nPRINT LBOUND(A); UBOUND(A)", "1 3"},
		{"ubound_default", "DIM A(7)\nPRINT UBOUND(A)", "7"},
		{"lower_param", "DIM A(2 TO 4)\nA(2) = 6\nCALL S(A())\nSUB S(M())\nPRINT M(2); LBOUND(M()); UBOUND(M)\nEND SUB", "6 2 4"},
		{"clear_array", "DIM A(3)\nA(1) = 5\nCLEAR\nPRINT A(1)", "0"},
	} {
		if got := strings.Join(strings.Fields(compileAndRun(t, tc.src)), " "); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestVMIntegerErrors(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"store", "A% = 40000", "Error 6: Overflow in line 1"},
		{"and", "PRINT 1E10 AND 1", "Error 6: Overflow in line 1"},
		{"idiv", "PRINT 1 \\ 0.4", "Error 11: Division by zero in line 1"},
		{"below_lower", "DIM A(2 TO 4)\nPRINT A(1)", "Error 9: Subscript out of range in line 2"},
		{"dimension", "DIM A(2)\nPRINT UBOUND(A, 2)", "Error 9: Subscript out of range in line 2"},
	} {
		err := NewVM(mustParse(t, tc.src)).Run()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: got error %v, want %q", tc.name, err, tc.want)
		}
	}
}
