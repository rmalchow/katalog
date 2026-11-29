package manifest

import (
	_ "embed"
	"net/http"
)

// SchemaJSON is the JSON Schema (draft 2020-12) of manifest format version 1, SchemaV2JSON that of
// format version 2. Every limit in them matches the rules table of their version; schema_test.go
// fails when they drift apart.
var (
	//go:embed kata-manifest-v1.schema.json
	SchemaJSON []byte
	//go:embed kata-manifest-v2.schema.json
	SchemaV2JSON []byte
)

// Schemas maps each supported format version to its JSON Schema.
var Schemas = map[int][]byte{1: SchemaJSON, 2: SchemaV2JSON}

// ServeSchema writes SchemaJSON (format version 1). It needs no authentication, so editors can
// fetch it.
func ServeSchema(w http.ResponseWriter, r *http.Request) { serveSchema(w, SchemaJSON) }

// ServeSchemaV2 writes SchemaV2JSON (format version 2), like ServeSchema.
func ServeSchemaV2(w http.ResponseWriter, r *http.Request) { serveSchema(w, SchemaV2JSON) }

func serveSchema(w http.ResponseWriter, schema []byte) {
	w.Header().Set("Content-Type", "application/schema+json")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	_, _ = w.Write(schema)
}
