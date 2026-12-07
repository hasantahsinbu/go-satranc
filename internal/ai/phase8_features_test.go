package ai

import (
	"os"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestOpeningDrillsAreShortAndLegal(t *testing.T) {
	if len(OpeningDrills) < 12 {
		t.Fatalf("drill bank too small: %d", len(OpeningDrills))
	}
	for _, d := range OpeningDrills {
		if len(d.Moves) == 0 || len(d.Moves) > 10 || len(d.Moves)%2 != 0 {
			t.Fatalf("%s has %d plies", d.ID, len(d.Moves))
		}
		if d.AnaFikir == "" || d.Target == "" {
			t.Fatalf("%s missing Turkish idea", d.ID)
		}
		if d.States[0] == "" || len(d.States) != len(d.Moves)+1 {
			t.Fatalf("%s state count", d.ID)
		}
	}
}

func TestVerifyOpeningDrill(t *testing.T) {
	d := OpeningDrills[0]
	good := VerifyOpeningDrill(d.ID, d.Moves, 8*time.Second)
	if !good.OK || !good.Completed || good.Stars != 3 {
		t.Fatalf("full line not graded: %+v", good)
	}
	partial := VerifyOpeningDrill(d.ID, d.Moves[:5], time.Second)
	if !partial.OK || partial.Completed || partial.CorrectPrefix != 5 || partial.Stars != 1 {
		t.Fatalf("partial line: %+v", partial)
	}
	wrong := append([]string(nil), d.Moves[:2]...)
	wrong[1] = "a7a6"
	v := VerifyOpeningDrill(d.ID, wrong, time.Second)
	if v.CorrectPrefix != 1 || v.MissedUCI == "" {
		t.Fatalf("wrong line not detected: %+v", v)
	}
	if bad := VerifyOpeningDrill("nope", nil, 0); bad.OK {
		t.Fatal("unknown drill accepted")
	}
}

func TestParallelSearchIsLegalAndCancellable(t *testing.T) {
	SetSearchSeed(7)
	pos := chess.NewGame()
	cfg := Levels[4]
	cfg.MaxDepth = 5
	cfg.TimeBudget = 500 * time.Millisecond
	cfg.Workers = 4
	res := SearchParallelWithHistory(pos, cfg, time.Now().Add(500*time.Millisecond), nil, nil, 4)
	if res.Move == (chess.Move{}) {
		t.Fatal("parallel search returned no move")
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&pos) {
		if m == res.Move {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("parallel search returned illegal move %v", res.Move)
	}
	cancel := make(chan struct{})
	close(cancel)
	start := time.Now()
	fallback := SearchParallelWithHistory(pos, cfg, time.Now().Add(2*time.Second), cancel, nil, 4)
	if time.Since(start) > time.Second {
		t.Fatal("cancelled parallel search did not return promptly")
	}
	if fallback.Move == (chess.Move{}) {
		t.Fatal("cancelled search must return a legal fallback")
	}
}

func TestTablebaseThreePiece(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GO_SATRANC_TB_DIR", dir)
	t.Setenv("GO_SATRANC_DATA_DIR", dir)
	ClearTablebaseCache()
	cases := []struct {
		fen string
		wdl int
	}{
		{"7k/8/8/8/8/8/8/KQ6 w - - 0 1", 1},
		{"7k/8/8/8/8/8/8/KR6 w - - 0 1", 1},
		{"8/8/8/8/8/4k3/4P3/4K3 w - - 0 1", 0},
	}
	for _, tc := range cases {
		p, err := chess.FromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		r := TablebaseProbe(&p, 10*time.Second)
		if !r.Supported || !r.Proven || r.WDL != tc.wdl {
			t.Fatalf("%s: %+v", tc.fen, r)
		}
		if r.WDL != 0 && r.DTMPlies <= 0 {
			t.Fatalf("%s: missing DTM: %+v", tc.fen, r)
		}
		if cached, ok := TablebaseCached(&p); !ok || cached.WDL != r.WDL {
			t.Fatalf("%s: cached probe mismatch: %+v %v", tc.fen, cached, ok)
		}
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("tablebase cache dir missing: %v", err)
	}
	// Unsupported material must be reported honestly and never as a draw.
	p, _ := chess.FromFEN("8/8/8/8/8/8/4k3/4K3 w - - 0 1")
	if r := TablebaseProbe(&p, time.Second); r.Supported || r.Proven {
		t.Fatalf("bare kings reported supported: %+v", r)
	}
}

func TestTablebaseFourPieceSignatureAndPending(t *testing.T) {
	t.Setenv("GO_SATRANC_TB_DIR", t.TempDir())
	p, err := chess.FromFEN("7k/8/8/8/8/8/8/KBB5 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if sig := TablebaseSignature(&p); sig != "KBBvK" {
		t.Fatalf("signature = %q", sig)
	}
	// Do not start the long background proof in the unit suite; the HTTP
	// contract is exercised separately with a short request.
	if r, ok := TablebaseCached(&p); ok && !r.Supported {
		t.Fatalf("unexpected cached four-piece result: %+v", r)
	}
}
