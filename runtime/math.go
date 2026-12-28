// math.go — Mathematical built-in functions for the BASIC runtime.
//
// # Compiler Design Note: Wrapping a Host-Language Library
//
// Turbo BASIC provides a rich set of mathematical functions as part of the
// language itself (SIN, COS, LOG, SQR, …). When we transpile BASIC to Go we
// need those functions to exist somewhere in Go. The simplest strategy is to
// wrap Go's own math package.
//
// Type signatures here accept float64 — BASIC's double-precision type (#).
// The compiler inserts explicit type casts in the generated call sites when the
// BASIC source uses a narrower type (!, %, &), so this package never needs to
// handle them directly. This is a common transpiler technique: normalise to the
// widest type in the runtime to minimise the number of overloads needed.
//
// Each wrapping function also enforces the domain rules that BASIC mandates
// (e.g. SQR of a negative number is an error, not a NaN) and returns a Go
// error so the generated code can propagate it to the user.

package runtime

import (
	"math"
)

// BoolInt returns the BASIC value of a comparison: -1 for true, 0 for false.
func BoolInt(b bool) int {
	if b {
		return -1
	}
	return 0
}

// Abs returns the absolute value of x.
// BASIC: ABS(x) — always non-negative regardless of sign.
func Abs(x float64) float64 {
	return math.Abs(x)
}

// Single returns x as a SINGLE for a comparison: a value that is too large is infinite.
func Single(x float64) float32 { return float32(x) }

// Sgn returns the sign of x: -1 if x < 0, 0 if x == 0, 1 if x > 0.
// BASIC: SGN(x) — useful for normalising direction vectors in game code.
func Sgn(x float64) int {
	if x < 0 {
		return -1
	}
	if x > 0 {
		return 1
	}
	return 0
}

// IntFloor returns the largest integer less than or equal to x (BASIC's INT).
// INT(-2.5) = -3, INT(2.5) = 2
//
// Note that BASIC's INT floors toward negative infinity, not toward zero.
// This differs from most language truncation operators. The function is named
// IntFloor rather than Int to avoid shadowing Go's built-in int type.
func IntFloor(x float64) float64 {
	return math.Floor(x)
}

// Fix truncates the fractional part toward zero (BASIC's FIX).
// FIX(-2.5) = -2, FIX(2.5) = 2
//
// FIX and INT differ only for negative numbers. This distinction matters when
// implementing index calculations or range-checking in generated BASIC programs.
func Fix(x float64) float64 {
	return math.Trunc(x)
}

// Ceil returns the smallest integer >= x. Turbo BASIC extension.
// BASIC: CEIL(x) — the ceiling function, opposite of INT (floor).
func Ceil(x float64) float64 {
	return math.Ceil(x)
}

// Sqr returns the square root. Returns error for negative input.
// BASIC: SQR(x) — errors on negative numbers rather than returning NaN,
// matching Turbo BASIC's "Illegal function call" behaviour.
func Sqr(x float64) (float64, error) {
	if x < 0 {
		return 0, newError(5)
	}
	return math.Sqrt(x), nil
}

// Exp returns e^x (e raised to the power x).
// BASIC: EXP(x) — the natural exponential function, inverse of LOG.
func Exp(x float64) float64 {
	return checkOverflow(math.Exp(x))
}

// Exp2 returns 2^x. Turbo BASIC extension.
func Exp2(x float64) float64 {
	return checkOverflow(math.Exp2(x))
}

// Exp10 returns 10^x. Turbo BASIC extension.
func Exp10(x float64) float64 {
	return checkOverflow(math.Pow(10, x))
}

// Pow is the BASIC operator ^. A negative power of 0 is a division by zero, and
// a broken power of a negative number has no real result.
func Pow(x, y float64) float64 {
	if x == 0 && y < 0 {
		Raise(11)
	}
	if x < 0 && y != math.Trunc(y) {
		Raise(5)
	}
	return checkOverflow(math.Pow(x, y))
}

// checkOverflow returns x, or raises an Overflow error if a DOUBLE cannot hold it.
func checkOverflow(x float64) float64 {
	if math.IsInf(x, 0) {
		Raise(6)
	}
	return x
}

// Log returns the natural logarithm (base e). Returns error for x <= 0.
// BASIC: LOG(x) — used for exponential growth/decay calculations.
// The domain restriction (x > 0) is a mathematical requirement enforced here
// so the generated program gets a meaningful error instead of -Inf or NaN.
func Log(x float64) (float64, error) {
	if x <= 0 {
		return 0, newError(5)
	}
	return math.Log(x), nil
}

// Log2 returns the base-2 logarithm. Turbo BASIC extension.
// Returns error for x <= 0.
func Log2(x float64) (float64, error) {
	if x <= 0 {
		return 0, newError(5)
	}
	return math.Log2(x), nil
}

// Log10 returns the base-10 logarithm. Turbo BASIC extension.
// Returns error for x <= 0.
func Log10(x float64) (float64, error) {
	if x <= 0 {
		return 0, newError(5)
	}
	return math.Log10(x), nil
}

// Sin returns the sine of x (argument in radians).
// BASIC: SIN(x) — like all BASIC trig functions, expects radians, not degrees.
func Sin(x float64) float64 {
	return math.Sin(x)
}

// Cos returns the cosine of x (argument in radians).
// BASIC: COS(x) — often paired with SIN for circular/polar coordinate work.
func Cos(x float64) float64 {
	return math.Cos(x)
}

// Tan returns the tangent of x (argument in radians).
// BASIC: TAN(x) — undefined at odd multiples of π/2 (returns ±Inf there).
func Tan(x float64) float64 {
	return math.Tan(x)
}

// Atn returns the arctangent of x (result in radians, range -π/2 to +π/2).
// BASIC: ATN(x) — Turbo BASIC only provides ATN; other inverse trig functions
// (ASIN, ACOS) must be derived from ATN using trigonometric identities.
func Atn(x float64) float64 {
	return math.Atan(x)
}

// Cint converts a float64 to int16 with banker's rounding (round half to even).
// Returns error on overflow.
// BASIC: CINT(x) — converts to integer (%) type; overflow triggers error 6.
//
// Compiler design note: BASIC has four numeric types (%, &, !, #). The
// CINTx/CLNG/CSNG/CDBL family are the explicit type-cast functions that appear
// in the source. The code generator emits calls to these when the programmer
// writes CINT(expr), and also inserts them implicitly during type-coercion in
// assignments (e.g. assigning a float to an integer variable).
func Cint(x float64) (int16, error) {
	rounded := math.RoundToEven(x)
	if !(rounded >= -32768 && rounded <= 32767) { // also true for NaN
		return 0, newError(6)
	}
	return int16(rounded), nil
}

// Clng converts a float64 to int32 with banker's rounding. Returns error on overflow.
// BASIC: CLNG(x) — converts to long integer (&) type; range -2,147,483,648 to 2,147,483,647.
func Clng(x float64) (int32, error) {
	rounded := math.RoundToEven(x)
	if !(rounded >= -2147483648 && rounded <= 2147483647) { // also true for NaN
		return 0, newError(6)
	}
	return int32(rounded), nil
}

// ToInt16 converts a value for a store in an INTEGER. It rounds like CINT and
// panics with "Overflow" when the value does not fit. The helpers for integers
// are so short that Go inlines them.
func ToInt16(x float64) int16 {
	x = math.RoundToEven(x)
	if !(x >= -32768 && x <= 32767) { // also true for NaN
		return int16(Overflow())
	}
	return int16(x)
}

// ToInt32 converts a value for a store in a LONG; see ToInt16.
func ToInt32(x float64) int32 {
	if n := int32(x); float64(n) == x { // most subscripts are whole numbers
		return n
	}
	return roundToInt32(x)
}

// roundToInt32 is ToInt32 for a fraction, or a value that does not fit. It stays
// a call, see Raise.
//
//go:noinline
func roundToInt32(x float64) int32 {
	x = math.RoundToEven(x)
	if !(x >= -2147483648 && x <= 2147483647) { // also true for NaN
		return int32(Overflow())
	}
	return int32(x)
}

// IntToInt16 is ToInt16 for a whole number.
func IntToInt16(n int) int16 {
	if n != int(int16(n)) {
		return int16(Overflow())
	}
	return int16(n)
}

// IntToInt32 is ToInt32 for a whole number.
func IntToInt32(n int) int32 {
	if n != int(int32(n)) {
		return int32(Overflow())
	}
	return int32(n)
}

// number is any Go type of a BASIC number.
type number interface {
	int | int16 | int32 | float32 | float64
}

// ToSingle converts a value for a store in a SINGLE. It panics with "Overflow"
// when the value does not fit; x-x is not 0 for an infinity and for NaN. It is
// so short that Go inlines it.
func ToSingle[T number](x T) float32 {
	s := float32(x)
	if s-s != 0 {
		return float32(Overflow())
	}
	return s
}

// ToDouble is ToSingle for a DOUBLE.
func ToDouble[T number](x T) float64 {
	d := float64(x)
	if d-d != 0 {
		return Overflow()
	}
	return d
}

// Overflow raises error 6. The result is for its use in an expression. It stays a
// call, see Raise.
//
//go:noinline
func Overflow() float64 {
	Raise(6)
	return 0
}

// Incr adds amount to a variable (INCR and DECR).
func Incr[T int16 | int32 | float32 | float64](v *T, amount float64) {
	sum := float64(*v) + amount
	switch p := any(v).(type) {
	case *int16:
		*p = ToInt16(sum)
	case *int32:
		*p = ToInt32(sum)
	case *float32:
		*p = ToSingle(sum)
	case *float64:
		*p = ToDouble(sum)
	}
}

// IDiv is the \ operator. Both operands are rounded to a LONG first.
func IDiv(a, b float64) int {
	return IntDiv(int(ToInt32(a)), int(ToInt32(b)))
}

// Mod is the MOD operator. The result has the sign of a.
func Mod(a, b float64) int {
	return IntMod(int(ToInt32(a)), int(ToInt32(b)))
}

// IntDiv is IDiv for operands that are whole numbers in the range of a LONG.
func IntDiv(a, b int) int {
	if b == 0 {
		Raise(11)
	}
	return a / b
}

// IntMod is Mod for operands that are whole numbers in the range of a LONG.
func IntMod(a, b int) int {
	if b == 0 {
		Raise(11)
	}
	return a % b
}

// Csng converts a float64 to float32 (single precision).
// BASIC: CSNG(x) — converts to single-precision float (!) type; loses precision.
// A value that does not fit triggers error 6.
func Csng(x float64) float32 {
	return ToSingle(x)
}

// Cdbl converts to float64 (identity for an already-float64 value).
// BASIC: CDBL(x) — converts to double-precision float (#) type.
// Although this is a no-op at the Go level, having an explicit function keeps
// the code generator simple: it always emits rt.Cdbl(expr) for CDBL() calls
// without needing a special case for "already the right type."
func Cdbl(x float64) float64 {
	return x
}

// ---------------------------------------------------------------------------
// Random number generator (BASIC's RND / RANDOMIZE)
//
// Compiler design note: stateful runtime objects
//
// Most runtime functions are pure (given the same inputs they return the same
// output). RND is different — it maintains hidden state (the seed and last
// result) that persists across calls. The generated Go program creates a single
// *RNG at startup and passes it to every rt.Rnd() call site.
//
// This is a general pattern: whenever the source language has global mutable
// state (random number generator, open file table, screen mode, error handler),
// the runtime models it as a struct with methods and the code generator emits
// a global variable declaration in the program's main() initialisation block.
// ---------------------------------------------------------------------------

// RNG holds the state for BASIC's RND function. It is the 24-bit generator of
// QBasic and QuickBASIC, so that a program gets the same numbers as there: without
// RANDOMIZE the same sequence in every run, starting with .7055475.
type RNG struct {
	state uint32 // 24 bits; the last number is state / 2^24
}

// NewRNG creates a random number generator with the start value of QBasic.
func NewRNG() *RNG { return &RNG{state: 0x50000} }

// Rnd implements BASIC's RND function with its three distinct behaviours:
//   - RND or RND(positive): advance the sequence and return the next number in [0, 1).
//   - RND(0): return the last generated number without advancing the sequence.
//     This lets a program replay the same value, e.g. for animated retries.
//   - RND(negative): reseed the generator with the bits of the argument as a
//     SINGLE, then return the first number from the new sequence. This gives
//     deterministic results from code.
//
// The caller passes arg=1 when the BASIC source writes plain RND (no argument),
// because the code generator normalises zero-argument calls to RND(1).
func (r *RNG) Rnd(arg float64) float64 {
	if arg < 0 {
		bits := math.Float32bits(float32(arg))
		r.state = bits + bits>>24
	}
	if arg != 0 {
		r.state = (r.state*0xFD43FD + 0xC39EC3) & 0xFFFFFF
	}
	return float64(r.state) / (1 << 24)
}

// Randomize is RANDOMIZE seed. As in QBasic it replaces only the upper 16 bits of
// the state: a second RANDOMIZE with the same seed does not restart the sequence,
// but the same seed at the start of a program always gives the same one.
func (r *RNG) Randomize(seed float64) {
	high := uint32(math.Float64bits(seed) >> 32)
	r.state = r.state&0xFF | (high>>16^high&0xFFFF)<<8
}
