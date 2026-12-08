package coach

import (
	"bytes"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func foolsMate() Request {
	pos := chess.NewGame()
	ucis := []string{"f2f3", "e7e5", "g2g4", "d8h4"}
	req := Request{White: "Beyaz", Black: "Siyah", Result: "0-1", StartFEN: pos.FEN()}
	for _, uci := range ucis {
		var mv chess.Move
		for _, m := range chess.GenerateLegalMoves(&pos) {
			name := chess.SquareName(m.From) + chess.SquareName(m.To)
			if len(uci) == 5 {
				name += strings.ToLower(chess.PieceLetter(m.Promo))
			}
			if name == uci {
				mv = m
				break
			}
		}
		req.SANs = append(req.SANs, chess.MoveToSAN(&pos, mv))
		req.Moves = append(req.Moves, mv)
		chess.MakeMove(&pos, mv)
	}
	return req
}

func TestDeterministicReportAndTurkish(t *testing.T) {
	req := foolsMate()
	first := Build(req)
	if first.Version != Version {
		t.Fatalf("version %q", first.Version)
	}
	a, err := MarshalReport(first)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 100; i++ {
		rep := Build(req)
		b, _ := MarshalReport(rep)
		if !bytes.Equal(a, b) {
			t.Fatalf("report %d is not deterministic", i)
		}
		if rep.ContentHash != first.ContentHash {
			t.Fatal("content hash drifted")
		}
	}
	if !strings.Contains(first.Summary[0], "Beyaz") || !strings.Contains(string(a), "hamle") {
		t.Fatalf("Turkish narrative missing: %s", a)
	}
	if len(first.Features) == 0 && len(first.KeyMoments) == 0 {
		t.Fatal("no features or key moments extracted")
	}
}

func TestFeatureExtractorOpenFileOutpostPassedPawn(t *testing.T) {
	fen := "4k3/8/8/3N4/8/8/4P3/R3K3 w - - 0 1"
	p, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatal(err)
	}
	features := ExtractFeatures(12, chess.White, &p)
	kinds := map[string]bool{}
	for _, f := range features {
		kinds[f.Kind] = true
		if strings.Contains(f.Text, "<") || strings.Contains(f.Text, "&") {
			t.Fatalf("unescaped feature text %q", f.Text)
		}
	}
	if !kinds["outpost"] {
		t.Error("outpost not detected")
	}
	if !kinds["openFile"] {
		t.Error("open file not detected")
	}
	if !kinds["passedPawn"] {
		t.Error("passed pawn not detected")
	}
}

func TestTruncatedAt400Plies(t *testing.T) {
	req := foolsMate()
	for len(req.Moves) < 401 {
		req.Moves = append(req.Moves, req.Moves[len(req.Moves)-1])
	}
	rep := Build(req)
	if !rep.Truncated {
		t.Fatal("400-ply cap not reported")
	}
	if len(rep.Features) > 400*40 {
		t.Fatal("unbounded feature list")
	}
}
