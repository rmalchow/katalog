package manifest

import (
	_ "embed"
	"net/http"
)

// SchemaJSON is the JSON Schema (draft 2020-12) of manifest format version 1. Every limit in it
// matches the rules table; schema_test.go fails when the two drift apart.
//
//go:embed kata-manifest-v1.schema.json
var SchemaJSON []byte

// ServeSchema writes SchemaJSON. It needs no authentication, so editors can fetch it.
func ServeSchema(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/schema+json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(SchemaJSON)
}
