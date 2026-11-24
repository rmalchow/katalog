package search

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var nonSlug = regexp.MustCompile(`[^a-z0-9]+`)

// collectionName is katas_<slug>_<hash>: the slug (model lowercased, runs of other characters as _,
// cut to 40) is for humans, the hash of model and document prefix keeps variants apart.
func collectionName(model, documentPrefix string) string {
	slug := nonSlug.ReplaceAllString(strings.ToLower(model), "_")
	if len(slug) > 40 {
		slug = slug[:40]
	}
	sum := sha256.Sum256([]byte(model + "\n" + documentPrefix))
	return "katas_" + slug + "_" + hex.EncodeToString(sum[:])[:8]
}
