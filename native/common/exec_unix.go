//go:build unix || android || linux || darwin

package common

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// ExecEngine replaces the current process with binPath, adding binPath's directory to LD_LIBRARY_PATH.
func ExecEngine(binPath string, args []string) error {
	dir := filepath.Dir(binPath)
	env := os.Environ()
	updatedLD := false
	for i, kv := range env {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			env[i] = kv + ":" + dir
			updatedLD = true
			break
		}
	}
	if !updatedLD {
		env = append(env, "LD_LIBRARY_PATH="+dir)
	}
	argv := append([]string{binPath}, args...)
	return syscall.Exec(binPath, argv, env)
}
