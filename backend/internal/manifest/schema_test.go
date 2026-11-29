package manifest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// compared are the keywords that must equal the rules table (absent in the schema ⇔ zero value).
var compared = []string{"minLength", "maxLength", "pattern", "minItems", "maxItems", "uniqueItems", "enum", "minimum", "maximum", "const"}

// allowed are all keywords the schema may use; anything else is likely a typo the editor ignores.
var allowed = append([]string{"$schema", "title", "$defs", "description", "type", "properties",
	"additionalProperties", "required", "items", "$ref", "oneOf", "anyOf", "format"}, compared...)

// TestSchemaInSync walks the schema of each format version and the Manifest type side by side
// (decision 13), leaving out the top-level fields a version does not have yet. It ignores
// oneOf/anyOf (checked by review) and format (an annotation).
func TestSchemaInSync(t *testing.T) {
	for version, rules := range kataVersions {
		t.Run(fmt.Sprintf("v%d", version), func(t *testing.T) {
			schemaInSync(t, Schemas[version], rules, version)
		})
	}
}

func schemaInSync(t *testing.T, schema []byte, kataRules map[string]rule, version int) {
	var root map[string]any
	if err := json.Unmarshal(schema, &root); err != nil {
		t.Fatal(err)
	}
	defs, _ := root["$defs"].(map[string]any)
	seen := map[string]bool{}

	var walk func(key string, node map[string]any, typ reflect.Type, property bool)
	walk = func(key string, node map[string]any, typ reflect.Type, property bool) {
		if ref, ok := node["$ref"].(string); ok {
			def, ok := defs[strings.TrimPrefix(ref, "#/$defs/")].(map[string]any)
			if !ok {
				t.Errorf("%s: unresolved $ref %q", key, ref)
				return
			}
			merged := map[string]any{}
			for k, v := range def {
				merged[k] = v
			}
			for k, v := range node {
				if k != "$ref" {
					merged[k] = v
				}
			}
			node = merged
		}
		seen[key] = true
		for k := range node {
			if !slices.Contains(allowed, k) {
				t.Errorf("%s: unexpected keyword %q", key, k)
			}
		}
		if d, _ := node["description"].(string); property && d == "" {
			t.Errorf("%s: no description", key)
		}
		if p, ok := node["pattern"].(string); ok {
			if _, err := regexp.Compile(p); err != nil {
				t.Errorf("%s: pattern does not compile in Go: %v", key, err)
			}
		}
		if want, got := expectedKeywords(t, kataRules[key]), pick(node, compared); !reflect.DeepEqual(want, got) {
			t.Errorf("%s: schema has %v, rules table has %v", key, got, want)
		}

		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		var wantType string
		switch typ.Kind() {
		case reflect.String:
			wantType = "string"
		case reflect.Int:
			wantType = "integer"
		case reflect.Slice:
			wantType = "array"
			items, _ := node["items"].(map[string]any)
			walk(key+"[]", items, typ.Elem(), false)
		case reflect.Struct:
			wantType = "object"
			if node["additionalProperties"] != false {
				t.Errorf("%s: additionalProperties must be false", key)
			}
			props, _ := node["properties"].(map[string]any)
			var fields, required []string
			for f := range typ.Fields() {
				name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
				if name == "-" || name == "" {
					continue
				}
				if v, newer := kataSince[name]; key == "" && newer && version < v {
					continue
				}
				child := name
				if key != "" {
					child = key + "." + name
				}
				fields = append(fields, name)
				if kataRules[child].Required {
					required = append(required, name)
				}
				if p, ok := props[name].(map[string]any); ok {
					walk(child, p, f.Type, true)
				}
			}
			if got := sortedKeys(props); !slices.Equal(sorted(fields), got) {
				t.Errorf("%s: schema properties %v, Go fields %v", key, got, sorted(fields))
			}
			var got []string
			for _, r := range anySlice(node["required"]) {
				got = append(got, r.(string))
			}
			if !slices.Equal(sorted(required), sorted(got)) {
				t.Errorf("%s: schema required %v, rules table %v", key, sorted(got), sorted(required))
			}
		default:
			t.Fatalf("%s: unsupported Go kind %s", key, typ.Kind())
		}
		if node["type"] != wantType {
			t.Errorf("%s: schema type %v, Go type is %s", key, node["type"], wantType)
		}
	}
	walk("", root, reflect.TypeFor[Manifest](), false)

	for key := range kataRules {
		if !seen[key] {
			t.Errorf("rules table key %q names no path in the schema and the Go type", key)
		}
	}
}

// expectedKeywords renders a rule as the schema keywords it implies, JSON-normalised.
func expectedKeywords(t *testing.T, r rule) map[string]any {
	m := map[string]any{}
	set := func(k string, v int) {
		if v != 0 {
			m[k] = v
		}
	}
	set("minLength", r.MinLen)
	set("maxLength", r.MaxLen)
	set("minItems", r.MinItems)
	set("maxItems", r.MaxItems)
	set("minimum", r.Min)
	set("maximum", r.Max)
	if r.Pattern != "" {
		m["pattern"] = r.Pattern
	}
	if r.Unique {
		m["uniqueItems"] = true
	}
	if r.Enum != nil {
		m["enum"] = r.Enum
	}
	if r.Const != nil {
		m["const"] = *r.Const
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func pick(node map[string]any, keys []string) map[string]any {
	m := map[string]any{}
	for _, k := range keys {
		if v, ok := node[k]; ok {
			m[k] = v
		}
	}
	return m
}

func anySlice(v any) []any { s, _ := v.([]any); return s }

func sortedKeys(m map[string]any) []string {
	var s []string
	for k := range m {
		s = append(s, k)
	}
	return sorted(s)
}

func sorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

func TestServeSchema(t *testing.T) {
	for _, tc := range []struct {
		serve      http.HandlerFunc
		want       []byte
		path       string
		hasQuizzes bool
	}{
		{ServeSchema, SchemaJSON, "/api/v1/schemas/kata-manifest/v1.json", false},
		{ServeSchemaV2, SchemaV2JSON, "/api/v1/schemas/kata-manifest/v2.json", true},
	} {
		rec := httptest.NewRecorder()
		tc.serve(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("%s: status %d", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Content-Type"); got != "application/schema+json" {
			t.Errorf("%s: Content-Type %q", tc.path, got)
		}
		if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
			t.Errorf("%s: Cache-Control %q", tc.path, got)
		}
		if !bytes.Equal(rec.Body.Bytes(), tc.want) {
			t.Errorf("%s: body differs from the schema", tc.path)
		}
		var schema struct{ Properties map[string]any }
		if err := json.Unmarshal(rec.Body.Bytes(), &schema); err != nil {
			t.Fatal(err)
		}
		if _, ok := schema.Properties["quizzes"]; ok != tc.hasQuizzes {
			t.Errorf("%s: describes quizzes %v, want %v", tc.path, ok, tc.hasQuizzes)
		}
	}
}
