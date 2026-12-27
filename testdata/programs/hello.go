package main

import (
	"fmt"
	"os"

	rt "github.com/andrewloable/go-basic/runtime"
)

// Suppress unused import warnings.
var _ = fmt.Sprintf
var _ = os.Exit
var _ = rt.Abs

func main() {
	fmt.Println("Hello, World!")
	os.Exit(0)
}
