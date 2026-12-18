//go:build !windows

package main

import "os"

// Non-Windows builds (development / testing on macOS or Linux): console mode.
func main() {
	runConsole(parseArgs(os.Args[1:]))
}
