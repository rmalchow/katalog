package mcpserver

import (
	"strings"
	"testing"
)

func TestParseKata(t *testing.T) {
	ok := map[string][2]string{"Alice/Go-Worker-Pool": {"alice", "go-worker-pool"}, "a/b": {"a", "b"}}
	for in, want := range ok {
		o, n, err := parseKata(in)
		if err != nil || o != want[0] || n != want[1] {
			t.Errorf("%q: got %q %q %v", in, o, n, err)
		}
	}
	long := strings.Repeat("a", 70) + "/" + strings.Repeat("b", 70) // 141
	for _, in := range []string{"../x", "a/b/c", "alice/", "a--b/x", "", "alice", long} {
		if _, _, err := parseKata(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestParseVersion(t *testing.T) {
	for in, want := range map[string]string{"": "latest", "latest": "latest", "v1.0.0": "v1.0.0", "v10.20.30": "v10.20.30"} {
		if got, err := parseVersion(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, in := range []string{"v01.0.0", "1.0.0", "v1.0", "Latest", "v1.0.0-rc1"} {
		if _, err := parseVersion(in); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestParseID(t *testing.T) {
	got, err := parseID("attempt_id", "123E4567-E89B-12D3-A456-426614174000")
	if err != nil || got != "123e4567-e89b-12d3-a456-426614174000" {
		t.Errorf("got %q %v", got, err)
	}
	_, err = parseID("attempt_id", "nope")
	if err == nil || !strings.Contains(err.Error(), "attempt_id") {
		t.Errorf("err %v", err)
	}
}

func TestParseCommit(t *testing.T) {
	h40 := strings.Repeat("aB", 20)
	if got, err := parseCommit(h40); err != nil || got != strings.ToLower(h40) {
		t.Errorf("got %q %v", got, err)
	}
	if _, err := parseCommit(strings.Repeat("a", 64)); err != nil {
		t.Error(err)
	}
	for _, n := range []int{39, 41} {
		if _, err := parseCommit(strings.Repeat("a", n)); err == nil {
			t.Errorf("%d accepted", n)
		}
	}
	if _, err := parseCommit(strings.Repeat("g", 40)); err == nil {
		t.Error("non-hex accepted")
	}
}
