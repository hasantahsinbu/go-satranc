package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestTablebaseTB5MissingAndChess960Policy(t *testing.T) {
	t.Setenv("GO_SATRANC_TB_DIR", t.TempDir())
	p, err := chess.FromFEN("4k3/4p3/8/8/8/8/8/3QK3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	res := TablebaseProbe(&p, 100*time.Millisecond)
	if !res.Supported || res.Proven || res.Source != "missing" {
		t.Fatalf("missing TB5 result: %+v", res)
	}
	// Chess960 without castling/EP has standard geometry and is accepted.
	q, err := chess.FromFEN("4k3/8/8/8/8/8/8/3QK3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	q.Variant = string(chess.VariantChess960)
	if sig := TablebaseSignature(&q); sig != "KQvK" {
		t.Fatalf("castling-free Chess960 signature = %q", sig)
	}
	q.Castling = chess.CastleWK
	if sig := TablebaseSignature(&q); sig != "" {
		t.Fatalf("castling Chess960 signature = %q", sig)
	}
	// Cache diagnostics are part of the metrics surface.
	_ = TablebaseInfo(&p, time.Millisecond)
	_ = TablebaseCacheSummary()
}

func TestTablebaseScoreAndRejectionBranches(t *testing.T) {
	if _, ok := TablebaseScore(TablebaseResult{Supported: true, Proven: false}); ok {
		t.Fatal("unproven result scored")
	}
	if s, ok := TablebaseScore(TablebaseResult{Supported: true, Proven: true, WDL: 0}); !ok || s != 0 {
		t.Fatal("draw score")
	}
	if s, ok := TablebaseScore(TablebaseResult{Supported: true, Proven: true, WDL: 1, DTMPlies: 5}); !ok || s <= 0 {
		t.Fatal("win score")
	}
	if s, ok := TablebaseScore(TablebaseResult{Supported: true, Proven: true, WDL: -1, DTMPlies: 5}); !ok || s >= 0 {
		t.Fatal("loss score")
	}
	p, _ := chess.FromFEN("4k3/8/8/8/8/8/8/3QK3 w - - 0 1")
	p.Variant = string(chess.VariantAtomic)
	if TablebaseSignature(&p) != "" {
		t.Fatal("atomic variant accepted")
	}
	p.Variant = ""
	p.EP = chess.ParseSquare("e6")
	if TablebaseSignature(&p) != "" {
		t.Fatal("EP position accepted")
	}
	ClearTablebaseCache()
	small, _ := chess.FromFEN("4k3/8/8/8/8/8/8/4K3 w - - 0 1")
	if _, ok := TablebaseCached(&small); ok {
		t.Fatal("KVK unexpectedly cached")
	}
	res := TablebaseProbe(&small, time.Millisecond)
	if res.Supported {
		t.Fatalf("KVK supported: %+v", res)
	}
}
