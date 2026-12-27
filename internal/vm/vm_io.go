package vm

import "github.com/loabletech/go-basic/internal/runtime"

// ---------------------------------------------------------------------------
// I/O opcode handlers
// ---------------------------------------------------------------------------

// Kinds of PRINT items.
const (
	printValue = iota
	printTab   // TAB(n)
	printSpc   // SPC(n)
)

func printItem(p *runtime.Printer, kind byte, v Value) {
	switch kind {
	case printTab:
		p.Tab(int(v.toLong()))
	case printSpc:
		p.Spc(int(v.toLong()))
	default:
		p.Item(v.printable())
	}
}

func (vm *VM) execPrintNewline() {
	vm.out.Newline()
}

func (vm *VM) execPrintTab() {
	vm.out.Comma()
}

func (vm *VM) execPrintSemicolon() {
	// No-op spacer — prevents newline in PRINT but doesn't emit output.
}

// execInput reads a whole line (LINE INPUT).
func (vm *VM) execInput(inst Instruction) error {
	line, err := vm.readLine(inst.Operand)
	if err != nil {
		return err
	}
	vm.push(StringVal(line))
	return nil
}
