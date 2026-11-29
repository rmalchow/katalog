//go:build katalogdev

package cli

import (
	"fmt"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// progName is the name this client is installed and run as: a dev build is the separate client
// katalog-dev, with its own config directory and git helper (cli-self-update design.md Decision 21).
const progName = "katalog-dev"

// buildKind is the kind of version this build updates to.
const buildKind = release.KindDev

// devKey is the local dev public key "<id>:<base64>", stamped by development/dev with
// -ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.devKey=…". It exists only in
// dev builds, so the flag cannot make an official build trust it. Empty: nothing is trusted.
var devKey string

func init() {
	keys, err := parseDevKey(devKey)
	if err != nil {
		panic(err)
	}
	trusted = keys
}

func parseDevKey(s string) ([]release.PublicKey, error) {
	if s == "" {
		return nil, nil
	}
	k, err := release.ParseDevKey(s)
	if err != nil {
		return nil, err
	}
	if !strings.HasPrefix(k.ID, "dev-") {
		return nil, fmt.Errorf("cli: dev key id %s does not start with dev-", k.ID)
	}
	return []release.PublicKey{k}, nil
}
