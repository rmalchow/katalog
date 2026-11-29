//go:build unix

package cli

import (
	"os"
	"syscall"
)

// execProcess replaces the CLI with the harness: the harness then owns the terminal and its exit
// ends the session (guided-setup design.md Decision 8).
func execProcess(path string, argv, env []string, dir string) error {
	if err := os.Chdir(dir); err != nil {
		return err
	}
	return syscall.Exec(path, argv, env)
}
