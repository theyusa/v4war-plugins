//go:build windows

package common

import "fmt"

// ExecEngine is unsupported on Windows; stubbed so cross-platform Go tests compile cleanly.
func ExecEngine(binPath string, _ []string) error {
	return fmt.Errorf("exec not supported on windows: %s", binPath)
}
