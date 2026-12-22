//go:build !windows

package main

import (
	"fmt"
	"os"
)

// Everything but the window itself builds and is tested on every system.
func main() {
	fmt.Fprintln(os.Stderr, "This window runs on Windows.")
	os.Exit(1)
}
