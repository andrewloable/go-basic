package runtime

import (
	"fmt"
	"os"
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// maxStackMemory is the size of the Go stacks at which a program has run out of
// memory. A normal program needs a few kilobytes; endless recursion passes it
// after about a million calls.
const maxStackMemory = 200 << 20

// watchStack ends the program with "Out of memory" when a recursion without end
// has filled the stack. Go gives a fatal error for that, which nothing can
// recover. A counter in every call would make calls slower, so a goroutine looks
// at the size of the stacks instead. ON ERROR cannot trap this error, and data
// that is still in the buffer of an open file is lost.
func watchStack() {
	debug.SetMaxStack(1<<31 - 1) // time to notice it
	sample := []metrics.Sample{{Name: "/memory/classes/heap/stacks:bytes"}}
	for range time.Tick(10 * time.Millisecond) {
		metrics.Read(sample)
		if v := sample[0].Value; v.Kind() == metrics.KindUint64 && v.Uint64() > maxStackMemory {
			RestoreTerminal()
			fmt.Fprintln(os.Stderr, newError(7).Error())
			os.Exit(1)
		}
	}
}
