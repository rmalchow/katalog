//go:build !unix

package cli

import "os"

// chownLike does nothing where there are no Unix owners; update refuses those platforms anyway.
func chownLike(*os.File, os.FileInfo) {}
