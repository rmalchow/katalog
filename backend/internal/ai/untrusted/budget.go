package untrusted

// EstimateTokens is a conservative token estimate for code: ⌈bytes / 3.5⌉.
func EstimateTokens(s string) int {
	return (len(s)*2 + 6) / 7
}

// Budget counts tokens against Max. Kinds use it to refuse rather than truncate: material that must
// be judged and does not fit fails the request before any call; optional material that does not fit
// is listed by name.
type Budget struct {
	Max  int
	used int
}

// Take reserves n tokens and reports whether they fit; a refused Take reserves nothing.
func (b *Budget) Take(n int) bool {
	if n < 0 || b.used+n > b.Max {
		return false
	}
	b.used += n
	return true
}

// Used returns the tokens reserved so far.
func (b *Budget) Used() int { return b.used }
