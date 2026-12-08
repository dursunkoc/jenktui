//go:build windows

package tokencmd

import "os"

// interruptSelf ends the helper process the way Ctrl+C does: with the exit
// status STATUS_CONTROL_C_EXIT.
func interruptSelf() { os.Exit(0xC000013A) }
