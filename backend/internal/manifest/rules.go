package manifest

import "regexp"

// rule holds the limits of one path, keyed in a rules table by the path with list indices replaced
// by "[]". Every limit in kataRules appears with the identical value in
// kata-manifest-v1.schema.json; the schema sync test compares the two.
type rule struct {
	Required           bool
	MinLen, MaxLen     int    // strings, in code points; 0 = no limit
	Pattern            string // anchored where needed; same string as in the schema
	PatternHint        string // completes "must be …" in the error message
	MinItems, MaxItems int    // lists; 0 = no limit
	Unique             bool   // lists of strings
	Enum               []string
	Min, Max           int // integers; 0 = no limit
	Const              *int
}

// Patterns use only explicit character classes and RE2-compatible syntax, so they mean the same
// in Go and in the ECMAScript regular expressions of JSON Schema.
const (
	singleLine = `^[^\t\n\r ](?:[^\n\r]*[^\t\n\r ])?$`
	text       = `[^\t\n\r ]`
	slug       = `^[a-z0-9]+(?:-[a-z0-9]+)*$`
	techSlug   = `^[a-z0-9][a-z0-9+#.-]*$`
	license    = `^[A-Za-z0-9][A-Za-z0-9.+-]*$`
	filePath   = `^[^/\\]+(?:/[^/\\]+)*$`
	persona    = `^(?:[a-z0-9]+(?:-[a-z0-9]+)*/)?[a-z0-9]+(?:-[a-z0-9]+)*$`

	hintSingleLine = "a single line without leading or trailing whitespace"
	hintText       = "text that is not blank"
	hintSlug       = "a slug (lowercase letters, digits and single hyphens)"
	hintTechSlug   = "a lowercase slug (letters, digits and + # . -, starting with a letter or digit)"
	hintLicense    = "an SPDX license id (letters, digits, '.', '+' and '-')"
	hintFilePath   = "a relative path with / as separator"
	hintPersona    = "a persona slug, optionally prefixed by an owner handle and / (alice/strict-reviewer)"
)

var formatVersion1 = 1

var kataRules = map[string]rule{
	"$schema":          {Pattern: singleLine, PatternHint: hintSingleLine},
	"formatVersion":    {Required: true, Const: &formatVersion1},
	"title":            {Required: true, MinLen: 1, MaxLen: 80, Pattern: singleLine, PatternHint: hintSingleLine},
	"summary":          {Required: true, MinLen: 1, MaxLen: 280, Pattern: singleLine, PatternHint: hintSingleLine},
	"authors":          {Required: true, MinItems: 1, MaxItems: 10},
	"authors[].name":   {Required: true, MinLen: 1, MaxLen: 100, Pattern: singleLine, PatternHint: hintSingleLine},
	"authors[].email":  {MaxLen: 254, Pattern: singleLine, PatternHint: hintSingleLine},
	"authors[].url":    {MaxLen: 2048, Pattern: singleLine, PatternHint: hintSingleLine},
	"license":          {Required: true, MaxLen: 64, Pattern: license, PatternHint: hintLicense},
	"languages":        {MaxItems: 5, Unique: true},
	"languages[]":      {MaxLen: 40, Pattern: techSlug, PatternHint: hintTechSlug},
	"tools":            {MaxItems: 10, Unique: true},
	"tools[]":          {MaxLen: 40, Pattern: techSlug, PatternHint: hintTechSlug},
	"topics":           {Required: true, MinItems: 1, MaxItems: 10, Unique: true},
	"topics[]":         {MaxLen: 40, Pattern: slug, PatternHint: hintSlug},
	"difficulty":       {Required: true, Enum: []string{string(Beginner), string(Intermediate), string(Advanced)}},
	"estimatedMinutes": {Required: true, Min: 1, Max: 480},
	"prerequisites":    {MaxItems: 10, Unique: true},
	"prerequisites[]":  {MinLen: 1, MaxLen: 200, Pattern: singleLine, PatternHint: hintSingleLine},
	"instructions":     {Required: true},

	"instructions.learner":      {Required: true},
	"instructions.learner.file": {MaxLen: 255, Pattern: filePath, PatternHint: hintFilePath},
	"instructions.learner.text": {MinLen: 1, MaxLen: 65536, Pattern: text, PatternHint: hintText},
	"instructions.teacher.file": {MaxLen: 255, Pattern: filePath, PatternHint: hintFilePath},
	"instructions.teacher.text": {MinLen: 1, MaxLen: 65536, Pattern: text, PatternHint: hintText},

	"objectives":               {Required: true, MinItems: 1, MaxItems: 20},
	"objectives[].id":          {Required: true, MinLen: 1, MaxLen: 40, Pattern: slug, PatternHint: hintSlug},
	"objectives[].title":       {Required: true, MinLen: 1, MaxLen: 100, Pattern: singleLine, PatternHint: hintSingleLine},
	"objectives[].description": {MinLen: 1, MaxLen: 4000, Pattern: text, PatternHint: hintText},
	"objectives[].checks":      {Required: true, MinItems: 1, MaxItems: 10, Unique: true},
	"objectives[].checks[]":    {MinLen: 1, MaxLen: 500, Pattern: singleLine, PatternHint: hintSingleLine},
	"suggestedPersona":         {MaxLen: 80, Pattern: persona, PatternHint: hintPersona},
}

// personaRules is the rules table of persona.yaml.
var personaRules = map[string]rule{
	"$schema":           {Pattern: singleLine, PatternHint: hintSingleLine},
	"formatVersion":     {Required: true, Const: &formatVersion1},
	"title":             {Required: true, MinLen: 1, MaxLen: 80, Pattern: singleLine, PatternHint: hintSingleLine},
	"summary":           {Required: true, MinLen: 1, MaxLen: 280, Pattern: singleLine, PatternHint: hintSingleLine},
	"instructions":      {Required: true},
	"instructions.file": {MaxLen: 255, Pattern: filePath, PatternHint: hintFilePath},
	"instructions.text": {MinLen: 1, MaxLen: 65536, Pattern: text, PatternHint: hintText},
}

// agentRules is the rules table of agent.yaml.
var agentRules = map[string]rule{
	"$schema":          {Pattern: singleLine, PatternHint: hintSingleLine},
	"formatVersion":    {Required: true, Const: &formatVersion1},
	"title":            {Required: true, MinLen: 1, MaxLen: 80, Pattern: singleLine, PatternHint: hintSingleLine},
	"summary":          {Required: true, MinLen: 1, MaxLen: 280, Pattern: singleLine, PatternHint: hintSingleLine},
	"skillsDir":        {MaxLen: 100, Pattern: filePath, PatternHint: hintFilePath},
	"files":            {Required: true, MinItems: 1, MaxItems: 50},
	"files[].path":     {Required: true, MaxLen: 255, Pattern: filePath, PatternHint: hintFilePath},
	"files[].template": {Required: true, MaxLen: 255, Pattern: filePath, PatternHint: hintFilePath},
}

// patterns holds every rule pattern of the three tables, compiled once.
var patterns = func() map[string]*regexp.Regexp {
	m := map[string]*regexp.Regexp{}
	for _, table := range []map[string]rule{kataRules, personaRules, agentRules} {
		for _, r := range table {
			if r.Pattern != "" && m[r.Pattern] == nil {
				m[r.Pattern] = regexp.MustCompile(r.Pattern)
			}
		}
	}
	return m
}()
