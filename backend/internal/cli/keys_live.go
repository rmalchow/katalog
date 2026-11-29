//go:build !katalogdev

package cli

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// progName is the name this client is installed and run as; a dev build is katalog-dev.
const progName = "katalog"

// buildKind is the kind of version this build updates to.
const buildKind = release.KindRelease

// liveKeys are the committed public release keys, trustedkeys/live/<id>.pub.
//
//go:embed trustedkeys/live
var liveKeys embed.FS

func init() {
	keys, err := parseLiveKeys(liveKeys)
	if err != nil {
		panic(err) // a broken key file must not ship
	}
	trusted = keys
}

// parseLiveKeys parses every *.pub in trustedkeys/live; other files are ignored.
func parseLiveKeys(fsys fs.FS) ([]release.PublicKey, error) {
	entries, err := fs.ReadDir(fsys, "trustedkeys/live")
	if err != nil {
		return nil, err
	}
	var keys []release.PublicKey
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".pub")
		if e.IsDir() || !ok {
			continue
		}
		if strings.HasPrefix(id, "dev-") {
			return nil, fmt.Errorf("cli: live key %s has a dev key id", e.Name())
		}
		b, err := fs.ReadFile(fsys, path.Join("trustedkeys/live", e.Name()))
		if err != nil {
			return nil, err
		}
		k, err := release.ParsePublicKeyFile(id, b)
		if err != nil {
			return nil, err
		}
		keys = append(keys, k)
	}
	return keys, nil
}
