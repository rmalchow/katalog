// Command katalog is the Katalog command-line client.
package main

import (
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:], cli.OS())) }
