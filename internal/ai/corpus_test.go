package ai

import (
	"strings"
	"testing"
)

func TestCorpus(t *testing.T) {
	if len(Corpus()) < 6 {
		t.Fatal("corpus too small")
	}
	if err := VerifyCorpus(); err != nil {
		t.Fatalf("unverified corpus position: %v", err)
	}
	hash := CorpusHash()
	if len(hash) != 64 || hash != CorpusHash() {
		t.Fatalf("unstable corpus hash %q", hash)
	}
	for _, p := range Corpus() {
		if strings.TrimSpace(p.Source) == "" || strings.TrimSpace(p.FEN) == "" {
			t.Fatalf("unattributed corpus entry: %+v", p)
		}
	}
}
