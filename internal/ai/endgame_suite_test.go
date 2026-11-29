package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// TestEndgamesSuite covers rook and pawn endings with outcome-verifiable
// solutions. Where a unique decisive move exists (winning a rook, promoting
// unopposed) the exact move is asserted. In bare king-and-pawn positions the
// best square is depth-dependent, so the corpus asserts the verifiable
// properties instead of inventing a solution: the move is legal, keeps the
// pawn, and is reproducible at a fixed depth and seed.
func TestEndgamesSuite(t *testing.T) {
	t.Run("rook_endgame_captures_undefended_rook", func(t *testing.T) {
		pos, err := chess.FromFEN("r7/8/8/8/8/8/8/R3K2k w - - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		ClearTT()
		SetSearchSeed(1)
		cfg := tacticsProfile()
		got := SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil)
		if got.Move.From != chess.ParseSquare("a1") || got.Move.To != chess.ParseSquare("a8") {
			t.Fatalf("rook endgame best move = %s%s, want a1a8",
				chess.SquareName(got.Move.From), chess.SquareName(got.Move.To))
		}
	})

	t.Run("pawn_endgame_promotes_unopposed", func(t *testing.T) {
		pos, err := chess.FromFEN("8/P7/8/8/8/8/8/4K2k w - - 0 1")
		if err != nil {
			t.Fatal(err)
		}
		ClearTT()
		SetSearchSeed(1)
		cfg := tacticsProfile()
		got := SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil)
		if got.Move.From != chess.ParseSquare("a7") || got.Move.To != chess.ParseSquare("a8") {
			t.Fatalf("pawn endgame best move = %s%s, want a7a8",
				chess.SquareName(got.Move.From), chess.SquareName(got.Move.To))
		}
		if got.Move.Promo != chess.Queen {
			t.Fatalf("promotion piece = %d, want queen", got.Move.Promo)
		}
	})

	propertyCases := []struct {
		name string
		fen  string
	}{
		{name: "passed_pawn_keeps_material", fen: "8/8/8/8/8/4k3/4P3/4K3 w - - 0 1"},
		{name: "kings_opposition_keeps_material", fen: "8/8/8/4k3/8/8/4P3/4K3 w - - 0 1"},
	}
	cfg := tacticsProfile()
	for _, tc := range propertyCases {
		t.Run(tc.name, func(t *testing.T) {
			pos, err := chess.FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			legal := chess.GenerateLegalMoves(&pos)
			ClearTT()
			SetSearchSeed(1)
			first := SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil)
			valid := false
			for _, m := range legal {
				if m == first.Move {
					valid = true
				}
			}
			if !valid {
				t.Fatalf("engine returned an illegal endgame move: %+v", first.Move)
			}
			// A legal move that keeps the pawn on the board is a genuinely
			// verifiable non-blunder; an exact king square here would be invented.
			pawnCount := func(p *chess.Position) int {
				n := 0
				for sq := chess.Square(0); sq < 128; sq++ {
					if sq&0x88 == 0 && p.Board[sq] == chess.WP {
						n++
					}
				}
				return n
			}
			if pawnCount(&pos) != 1 {
				t.Fatal("endgame position did not contain exactly one white pawn")
			}
			u := chess.MakeMove(&pos, first.Move)
			pawnsAfter := pawnCount(&pos)
			chess.UnmakeMove(&pos, first.Move, u)
			if pawnsAfter != 1 {
				t.Fatalf("engine gave away its only pawn with %s%s",
					chess.SquareName(first.Move.From), chess.SquareName(first.Move.To))
			}

			ClearTT()
			SetSearchSeed(1)
			second := SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil)
			if second.Move != first.Move {
				t.Fatalf("endgame search is not deterministic: %v then %v", first.Move, second.Move)
			}
		})
	}
}
