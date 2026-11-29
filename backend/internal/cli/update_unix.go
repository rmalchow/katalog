//go:build unix

package cli

import (
	"os"
	"syscall"
)

// chownLike gives f the owner and group of old when running as root, so sudo katalog update does
// not leave a root-owned binary in a user's directory. Best effort.
func chownLike(f *os.File, old os.FileInfo) {
	if os.Geteuid() != 0 {
		return
	}
	if st, ok := old.Sys().(*syscall.Stat_t); ok {
		_ = f.Chown(int(st.Uid), int(st.Gid))
	}
}
