package aireview

import (
	"fmt"
	"strings"
)

// MaxDiffLines caps the edit script of the whole diff: beyond it the diff is replaced by DiffOmitted.
const MaxDiffLines = 4000

// DiffOmitted replaces a diff whose edit script exceeds MaxDiffLines.
const DiffOmitted = "(diff omitted: too many changes; the full text is above)"

const diffContext = 3

type opKind byte

const (
	opEqual opKind = iota
	opDelete
	opInsert
)

type op struct {
	kind opKind
	a, b int // line index in a (equal, delete) and b (equal, insert)
}

// splitLines splits text into lines without their newline; "" has no lines.
func splitLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// lineDiff is Myers' O(ND) diff of a and b. It returns the edit script as ops and false when more
// than maxEdits lines would be inserted or deleted.
func lineDiff(a, b []string, maxEdits int) ([]op, bool) {
	// Common prefix and suffix need no search.
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	mid, ok := myers(ma, mb, maxEdits)
	if !ok {
		return nil, false
	}
	out := make([]op, 0, pre+len(mid)+suf)
	for i := 0; i < pre; i++ {
		out = append(out, op{opEqual, i, i})
	}
	for _, o := range mid {
		o.a += pre
		o.b += pre
		out = append(out, o)
	}
	for i := 0; i < suf; i++ {
		out = append(out, op{opEqual, len(a) - suf + i, len(b) - suf + i})
	}
	return out, true
}

// myers finds a shortest edit script of a into b with at most maxD edits.
func myers(a, b []string, maxD int) ([]op, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, true
	}
	if maxD > n+m {
		maxD = n + m
	}
	offset := maxD + 1
	v := make([]int32, 2*maxD+3)
	var trace [][]int32
	for d := 0; d <= maxD; d++ {
		// Keep only the band the step uses: diagonals -d … d.
		snap := make([]int32, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = int(v[offset+k+1])
			} else {
				x = int(v[offset+k-1]) + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = int32(x)
			if x >= n && y >= m {
				return backtrack(trace, a, b, d), true
			}
		}
	}
	return nil, false
}

// backtrack walks the saved bands from (n, m) back to (0, 0). trace[d] is v before step d.
func backtrack(trace [][]int32, a, b []string, dEnd int) []op {
	x, y := len(a), len(b)
	var rev []op
	for d := dEnd; d > 0; d-- {
		prev := trace[d] // v after step d-1, diagonals -d … d of the band saved at step d
		at := func(k int) int { return int(prev[k+d]) }
		k := x - y
		var pk int
		if k == -d || (k != d && at(k-1) < at(k+1)) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := at(pk)
		py := px - pk
		for x > px && y > py {
			x--
			y--
			rev = append(rev, op{opEqual, x, y})
		}
		if x == px {
			y--
			rev = append(rev, op{opInsert, x, y})
		} else {
			x--
			rev = append(rev, op{opDelete, x, y})
		}
	}
	for x > 0 && y > 0 {
		x--
		y--
		rev = append(rev, op{opEqual, x, y})
	}
	out := make([]op, len(rev))
	for i := range rev {
		out[len(rev)-1-i] = rev[i]
	}
	return out
}

// FileDiff is the unified diff of one file and its counts.
type FileDiff struct {
	Path           string
	Added, Removed int
	Text           string // "" when the files are equal
	TooManyChanges bool
	editLines      int
}

// Diff renders the unified diff of oldText (at version) and newText (at submission) with 3 lines
// of context and the headers "--- <oldLabel>/<path>" and "+++ <newLabel>/<path>". maxEdits bounds
// the edit script; beyond it TooManyChanges is set and Text is empty.
func Diff(path, oldLabel, newLabel, oldText, newText string, maxEdits int) FileDiff {
	a, b := splitLines(oldText), splitLines(newText)
	ops, ok := lineDiff(a, b, maxEdits)
	fd := FileDiff{Path: path}
	if !ok {
		fd.TooManyChanges = true
		return fd
	}
	for _, o := range ops {
		switch o.kind {
		case opInsert:
			fd.Added++
		case opDelete:
			fd.Removed++
		}
	}
	fd.editLines = fd.Added + fd.Removed
	if fd.editLines == 0 {
		return fd
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "--- %s/%s\n+++ %s/%s\n", oldLabel, path, newLabel, path)
	for _, h := range hunks(ops) {
		writeHunk(&sb, ops[h[0]:h[1]], a, b)
	}
	fd.Text = sb.String()
	return fd
}

// hunks groups ops into [start, end) ranges around changes with diffContext lines of context;
// changes closer than 2×context share a hunk.
func hunks(ops []op) [][2]int {
	var out [][2]int
	i := 0
	for i < len(ops) {
		for i < len(ops) && ops[i].kind == opEqual {
			i++
		}
		if i == len(ops) {
			break
		}
		start := max(i-diffContext, 0)
		end := i
		for end < len(ops) {
			if ops[end].kind != opEqual {
				end++
				continue
			}
			run := end
			for run < len(ops) && ops[run].kind == opEqual {
				run++
			}
			if run == len(ops) || run-end > 2*diffContext {
				end = min(end+diffContext, len(ops))
				break
			}
			end = run
		}
		out = append(out, [2]int{start, end})
		i = end
	}
	return out
}

func writeHunk(sb *strings.Builder, ops []op, a, b []string) {
	var aStart, aLen, bStart, bLen int
	aStart, bStart = -1, -1
	for _, o := range ops {
		if o.kind != opInsert {
			if aStart < 0 {
				aStart = o.a
			}
			aLen++
		}
		if o.kind != opDelete {
			if bStart < 0 {
				bStart = o.b
			}
			bLen++
		}
	}
	// An empty side names the line before it (0 at the start), as diff -u does.
	if aStart < 0 {
		aStart = ops[0].a
	} else {
		aStart++
	}
	if bStart < 0 {
		bStart = ops[0].b
	} else {
		bStart++
	}
	fmt.Fprintf(sb, "@@ -%s +%s @@\n", hunkRange(aStart, aLen), hunkRange(bStart, bLen))
	for _, o := range ops {
		switch o.kind {
		case opEqual:
			sb.WriteString(" " + a[o.a] + "\n")
		case opDelete:
			sb.WriteString("-" + a[o.a] + "\n")
		case opInsert:
			sb.WriteString("+" + b[o.b] + "\n")
		}
	}
}

func hunkRange(start, n int) string {
	if n == 1 {
		return fmt.Sprint(start)
	}
	return fmt.Sprintf("%d,%d", start, n)
}

// JoinDiffs concatenates file diffs under the shared cap: when their edit scripts together exceed
// MaxDiffLines, or one file had too many changes, the whole diff is DiffOmitted.
func JoinDiffs(diffs []FileDiff) string {
	total := 0
	var sb strings.Builder
	for _, d := range diffs {
		if d.TooManyChanges {
			return DiffOmitted
		}
		total += d.editLines
		if total > MaxDiffLines {
			return DiffOmitted
		}
		sb.WriteString(d.Text)
	}
	return sb.String()
}
