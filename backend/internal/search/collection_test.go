package search

import (
	"regexp"
	"strings"
	"testing"
)

func TestCollectionName(t *testing.T) {
	t.Parallel()
	n := collectionName("nomic-embed-text", "search_document: ")
	if !regexp.MustCompile(`^katas_nomic_embed_text_[0-9a-f]{8}$`).MatchString(n) {
		t.Fatal(n)
	}
	if n != collectionName("nomic-embed-text", "search_document: ") {
		t.Error("not deterministic")
	}
	if n == collectionName("nomic-embed-text", "") || n == collectionName("nomic-embed-text:latest", "search_document: ") {
		t.Error("prefix and model must change the hash")
	}
	long := collectionName(strings.Repeat("a", 60), "")
	if len(long) != len("katas_")+40+1+8 {
		t.Errorf("long: %s", long)
	}
	if got := collectionName("Text-Embedding-3-Small", ""); !strings.HasPrefix(got, "katas_text_embedding_3_small_") {
		t.Error(got)
	}
}
