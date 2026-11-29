//go:build !unix

package cli

import (
	"errors"
	"os"
	"os/exec"
)

// execProcess runs the harness as a child with the CLI's terminal and exits with its code, where
// the process cannot be replaced.
func execProcess(path string, argv, env []string, dir string) error {
	cmd := &exec.Cmd{Path: path, Args: argv, Env: env, Dir: dir, Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr}
	err := cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		os.Exit(ee.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}
