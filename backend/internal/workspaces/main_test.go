package workspaces

import (
	"os"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
)

// TestMain lets the test binary act as its own git hook: the end-to-end test passes HookCommand
// {os.Args[0], "hook"}, so git runs "<test binary> hook pre-receive".
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "hook" {
		os.Exit(gitserver.RunHook(os.Args[2], os.Stdin, os.Stderr, os.Getenv, nil))
	}
	os.Exit(m.Run())
}
