package cli

import "gitlab.rand0m.me/share/katalog/backend/internal/release"

// trusted are the release keys katalog update accepts a manifest from. Exactly one of keys_live.go
// (official build) and keys_dev.go (-tags katalogdev) fills it in init; tests may replace it.
// Together with progName and buildKind it is everything the build tag decides (cli-self-update
// design.md Decisions 6 and 21).
var trusted []release.PublicKey

// trustedIDs are the ids of the trusted keys, for messages.
func trustedIDs() []string {
	ids := make([]string, 0, len(trusted))
	for _, k := range trusted {
		ids = append(ids, k.ID)
	}
	return ids
}
