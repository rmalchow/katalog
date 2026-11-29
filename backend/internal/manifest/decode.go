package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

var yamlLinePrefix = regexp.MustCompile(`^yaml: line (\d+): `)

// parseYAML parses exactly one YAML document into its root node; nil means an empty document.
// Errors are Error values without File.
func parseYAML(data []byte) (*yaml.Node, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var doc yaml.Node
	if err := dec.Decode(&doc); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, yamlSyntaxError(err)
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, yamlSyntaxError(err)
		}
		return nil, Error{Line: extra.Line, Message: "more than one YAML document; a manifest is a single document"}
	}
	if len(doc.Content) == 0 {
		return nil, nil
	}
	return doc.Content[0], nil
}

func yamlSyntaxError(err error) error {
	msg := err.Error()
	if m := yamlLinePrefix.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		return Error{Line: line, Message: "syntax error: " + msg[len(m[0]):]}
	}
	return Error{Message: "syntax error: " + strings.TrimPrefix(msg, "yaml: ")}
}

// parseJSON turns a JSON document into the same node tree parseYAML produces, with tags and lines,
// so one walker validates both syntaxes. nil means an empty file.
func parseJSON(data []byte) (*yaml.Node, error) {
	p := jsonParser{dec: json.NewDecoder(bytes.NewReader(data)), data: data}
	p.dec.UseNumber()
	tok, err := p.dec.Token()
	if errors.Is(err, io.EOF) {
		return nil, nil
	}
	if err != nil {
		return nil, p.syntaxError(err)
	}
	root, err := p.node(tok)
	if err != nil {
		return nil, err
	}
	if _, err := p.dec.Token(); !errors.Is(err, io.EOF) {
		if err != nil {
			return nil, p.syntaxError(err)
		}
		return nil, Error{Line: p.line(p.dec.InputOffset()), Message: "syntax error: unexpected data after the top-level value"}
	}
	return root, nil
}

type jsonParser struct {
	dec  *json.Decoder
	data []byte
}

func (p *jsonParser) line(offset int64) int {
	return 1 + bytes.Count(p.data[:min(offset, int64(len(p.data)))], []byte("\n"))
}

func (p *jsonParser) syntaxError(err error) error {
	offset := p.dec.InputOffset()
	if se, ok := errors.AsType[*json.SyntaxError](err); ok {
		offset = se.Offset
	}
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return Error{Line: p.line(offset), Message: "syntax error: " + err.Error()}
}

// node converts tok, which was just read, and everything it opens. JSON tokens never span lines,
// so the line after the token is the token's line.
func (p *jsonParser) node(tok json.Token) (*yaml.Node, error) {
	line := p.line(p.dec.InputOffset())
	switch t := tok.(type) {
	case json.Delim:
		n := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Line: line}
		if t == '[' {
			n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		}
		for p.dec.More() {
			if n.Kind == yaml.MappingNode {
				k, err := p.dec.Token()
				if err != nil {
					return nil, p.syntaxError(err)
				}
				n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: k.(string), Line: p.line(p.dec.InputOffset())})
			}
			v, err := p.dec.Token()
			if err != nil {
				return nil, p.syntaxError(err)
			}
			c, err := p.node(v)
			if err != nil {
				return nil, err
			}
			n.Content = append(n.Content, c)
		}
		if _, err := p.dec.Token(); err != nil { // the closing delimiter
			return nil, p.syntaxError(err)
		}
		return n, nil
	case string:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: t, Line: line}, nil
	case json.Number:
		tag := "!!int"
		if strings.ContainsAny(string(t), ".eE") {
			tag = "!!float"
		}
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: string(t), Line: line}, nil
	case bool:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!bool", Value: strconv.FormatBool(t), Line: line}, nil
	default: // nil
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null", Value: "null", Line: line}, nil
	}
}

// decoder is the strict walk over the node tree: it fills a Manifest by reflection, applies the
// rules table, and records the line of every path it sees for later errors.
type decoder struct {
	rules   map[string]rule // kataRules, kataRulesV2, personaRules or agentRules
	lines   map[string]int
	errs    Errors
	version int            // the file's format version
	since   map[string]int // top-level field → first format version that has it
}

func (d *decoder) add(line int, path, format string, args ...any) {
	d.errs = append(d.errs, Error{Line: line, Path: path, Message: fmt.Sprintf(format, args...)})
}

// decode fills v from n. path is the error path ("objectives[1].title"), key the rules key
// ("objectives[].title"), line the line errors about this path use.
func (d *decoder) decode(n *yaml.Node, v reflect.Value, path, key string, line int) {
	d.lines[path] = line
	if n.Kind == yaml.AliasNode || n.Anchor != "" {
		d.add(line, path, "anchors and aliases are not supported")
		return
	}
	r := d.rules[key]
	if r.Required && n.Kind == yaml.ScalarNode && n.ShortTag() == "!!null" {
		d.add(line, path, "required")
		return
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.Type().Elem().Kind() != reflect.Struct {
			panic("manifest: unsupported kind " + v.Type().String())
		}
		v.Set(reflect.New(v.Type().Elem()))
		d.decode(n, v.Elem(), path, key, line)
	case reflect.Struct:
		d.decodeStruct(n, v, path, key, line)
	case reflect.Slice:
		d.decodeSlice(n, v, path, key, line, r)
	case reflect.String:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!str" {
			d.add(line, path, "must be a string")
			return
		}
		v.SetString(n.Value)
		d.checkString(n.Value, path, line, r)
	case reflect.Int:
		if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!int" {
			d.add(line, path, "must be an integer")
			return
		}
		i, err := strconv.ParseInt(n.Value, 0, 64) // base 0 accepts what the YAML resolver tagged !!int
		if err != nil {
			d.add(line, path, "must be an integer")
			return
		}
		v.SetInt(i)
		switch {
		case r.Const != nil && int(i) != *r.Const:
			d.add(line, path, "must be %d", *r.Const)
		case r.Min != 0 && int(i) < r.Min:
			d.add(line, path, "must be at least %d", r.Min)
		case r.Max != 0 && int(i) > r.Max:
			d.add(line, path, "must be at most %d", r.Max)
		}
	default:
		panic("manifest: unsupported kind " + v.Type().String())
	}
}

func (d *decoder) decodeStruct(n *yaml.Node, v reflect.Value, path, key string, line int) {
	if n.Kind != yaml.MappingNode {
		d.add(line, path, "must be an object")
		return
	}
	fields := map[string]int{} // format field name → struct field index
	for i := range v.NumField() {
		if name, _, _ := strings.Cut(v.Type().Field(i).Tag.Get("json"), ","); name != "" && name != "-" {
			fields[name] = i
		}
	}
	join := func(name string) (string, string) {
		if path == "" {
			return name, name
		}
		return path + "." + name, key + "." + name
	}
	seen := map[string]int{} // field name → line of its first occurrence
	for i := 0; i+1 < len(n.Content); i += 2 {
		kn, vn := n.Content[i], n.Content[i+1]
		childPath, childKey := join(kn.Value)
		if kn.Kind != yaml.ScalarNode || kn.Anchor != "" {
			d.add(kn.Line, path, "anchors and aliases are not supported")
			continue
		}
		if first, dup := seen[kn.Value]; dup {
			d.add(kn.Line, childPath, "duplicate key (first at line %d)", first)
			continue
		}
		seen[kn.Value] = kn.Line
		idx, ok := fields[kn.Value]
		if v, newer := d.since[kn.Value]; path == "" && newer && d.version < v {
			ok = false
		}
		if !ok {
			d.add(kn.Line, childPath, "unknown field")
			continue
		}
		d.decode(vn, v.Field(idx), childPath, childKey, kn.Line)
	}
	for name := range fields {
		if v, newer := d.since[name]; path == "" && newer && d.version < v {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		if childPath, childKey := join(name); d.rules[childKey].Required {
			d.add(n.Line, childPath, "required")
		}
	}
}

func (d *decoder) decodeSlice(n *yaml.Node, v reflect.Value, path, key string, line int, r rule) {
	if n.Kind != yaml.SequenceNode {
		d.add(line, path, "must be a list")
		return
	}
	switch count := len(n.Content); {
	case count < r.MinItems:
		d.add(line, path, "must have at least %s", plural(r.MinItems, "item"))
	case r.MaxItems != 0 && count > r.MaxItems:
		d.add(line, path, "must have at most %s", plural(r.MaxItems, "item"))
	}
	s := reflect.MakeSlice(v.Type(), len(n.Content), len(n.Content))
	first := map[string]int{} // value → index of its first occurrence, for Unique
	for i, item := range n.Content {
		itemPath := fmt.Sprintf("%s[%d]", path, i)
		before := len(d.errs)
		d.decode(item, s.Index(i), itemPath, key+"[]", item.Line)
		if !r.Unique || len(d.errs) != before || s.Index(i).Kind() != reflect.String {
			continue
		}
		val := s.Index(i).String()
		if j, dup := first[val]; dup {
			d.add(item.Line, itemPath, "must be unique (same as %s[%d])", path, j)
		} else {
			first[val] = i
		}
	}
	v.Set(s)
}

func (d *decoder) checkString(s, path string, line int, r rule) {
	n := utf8.RuneCountInString(s)
	switch {
	case n < r.MinLen && n == 0:
		d.add(line, path, "must not be empty")
	case n < r.MinLen:
		d.add(line, path, "must be at least %s", plural(r.MinLen, "character"))
	case r.MaxLen != 0 && n > r.MaxLen:
		d.add(line, path, "must be at most %s", plural(r.MaxLen, "character"))
	case r.Enum != nil && !slices.Contains(r.Enum, s):
		d.add(line, path, "must be one of %s", strings.Join(r.Enum, ", "))
	case r.Pattern != "" && !patterns[r.Pattern].MatchString(s):
		msg := "must be " + r.PatternHint
		if r.Pattern == singleLine && strings.HasSuffix(s, "\n") {
			msg += " (in YAML, use a plain scalar or >- instead of > or |)"
		}
		d.add(line, path, "%s", msg)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
