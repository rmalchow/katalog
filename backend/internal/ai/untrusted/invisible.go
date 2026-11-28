package untrusted

import (
	"sort"
	"strings"
)

// Finding reports one removed invisible character: how often and on which lines (1-based).
type Finding struct {
	Rune  rune  `json:"rune"`
	Count int   `json:"count"`
	Lines []int `json:"lines"`
}

// invisible reports whether r is a character a human reader cannot see but a model reads: zero-width
// and formatting characters, bidirectional controls, Unicode tag characters and the soft hyphen.
func invisible(r rune) bool {
	switch {
	case r >= 0x200B && r <= 0x200F, // zero-width space/joiners, LRM, RLM
		r >= 0x2060 && r <= 0x2064,   // word joiner, invisible operators
		r == 0xFEFF,                  // zero-width no-break space (BOM)
		r >= 0x202A && r <= 0x202E,   // bidi embeddings and overrides
		r >= 0x2066 && r <= 0x2069,   // bidi isolates
		r >= 0xE0000 && r <= 0xE007F, // tag characters
		r == 0x00AD:                  // soft hyphen
		return true
	}
	return false
}

// StripInvisible returns text without invisible characters and one finding per removed character,
// ordered by code point. A hidden instruction a human cannot see does not reach the model either.
func StripInvisible(text string) (string, []Finding) {
	var b strings.Builder
	found := map[rune]*Finding{}
	line := 1
	for _, r := range text {
		if r == '\n' {
			line++
		}
		if !invisible(r) {
			b.WriteRune(r)
			continue
		}
		f := found[r]
		if f == nil {
			f = &Finding{Rune: r}
			found[r] = f
		}
		f.Count++
		if n := len(f.Lines); n == 0 || f.Lines[n-1] != line {
			f.Lines = append(f.Lines, line)
		}
	}
	if len(found) == 0 {
		return text, nil
	}
	out := make([]Finding, 0, len(found))
	for _, f := range found {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rune < out[j].Rune })
	return b.String(), out
}
