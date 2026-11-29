package gitserver

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestReadLog(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Three commits on top of f.commit, as in the worked example: answer files, the answer, the fix.
	parent := f.commit
	var ids []string
	for i, c := range []struct{ msg, path, date string }{
		{"Add quiz answer files", "answers/prediction.yaml", "2026-11-29T10:31:00+01:00"},
		{"Answer quiz prediction", "answers/prediction.yaml", "2026-11-29T10:42:09Z"},
		{"Handle nil maps in Count", "zero/zero.go", "2026-11-29T10:55:40Z"},
	} {
		blob := gitIn(t, f.repo, fmt.Sprintf("v%d\n", i), nil, "hash-object", "-w", "--stdin")
		dir, file, _ := strings.Cut(c.path, "/")
		sub := gitIn(t, f.repo, "100644 blob "+blob+"\t"+file+"\n", nil, "mktree")
		root := gitIn(t, f.repo, "100644 blob "+f.blobs["katalog.yaml"]+"\tkatalog.yaml\n040000 tree "+sub+"\t"+dir+"\n", nil, "mktree")
		parent = gitIn(t, f.repo, "", []string{"GIT_AUTHOR_DATE=" + c.date}, "commit-tree", "-p", parent, "-m", c.msg, root)
		ids = append(ids, parent)
	}
	type commit struct {
		Short, Subject string
		Time           time.Time
		Paths          []string
	}
	var r struct {
		Commits []commit
		Total   int
	}
	w := f.ok(t, f.id+"/log?from="+f.commit+"&to="+ids[2])
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Total != 3 || len(r.Commits) != 3 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if c := r.Commits[1]; c.Subject != "Answer quiz prediction" || !strings.HasPrefix(ids[1], c.Short) ||
		!c.Time.Equal(time.Date(2026, 11, 29, 10, 42, 9, 0, time.UTC)) || len(c.Paths) != 1 || c.Paths[0] != "answers/prediction.yaml" {
		t.Errorf("answer commit %+v", c)
	}
	// Each fixture tree holds only katalog.yaml and its one file, so the first commit also removes the
	// files of f.commit and the last one answers/.
	if r.Commits[0].Time.Location() != time.UTC || r.Commits[0].Time.Hour() != 9 || !slices.Contains(r.Commits[2].Paths, "zero/zero.go") {
		t.Errorf("first/last %+v %+v", r.Commits[0], r.Commits[2])
	}
	// max keeps the newest, oldest first.
	w = f.ok(t, f.id+"/log?from="+f.commit+"&to="+ids[2]+"&max=2")
	if json.Unmarshal(w.Body.Bytes(), &r) != nil || r.Total != 3 || len(r.Commits) != 2 || r.Commits[0].Subject != "Answer quiz prediction" {
		t.Errorf("max=2: %s", w.Body)
	}
	for _, q := range []string{"from=x&to=" + ids[0], "from=" + f.commit + "&to=" + ids[0] + "&max=101", "from=" + f.commit + "&to=" + ids[0] + "&max=0"} {
		if w := f.ok(t, f.id+"/log?"+q); w.Code != 400 {
			t.Errorf("%s: %d", q, w.Code)
		}
	}
	if w := f.ok(t, f.id+"/log?from="+f.blobs["notes"]+"&to="+ids[0]); w.Code != 422 {
		t.Errorf("blob: %d", w.Code)
	}
	if w := f.get(f.id+"/log?from="+f.commit+"&to="+ids[0], ""); w.Code != 401 && w.Code != 403 && w.Code != 404 {
		t.Errorf("no secret: %d", w.Code)
	}
}
