package ai

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

// tacticsProfile pins the engine to a fixed depth and a deterministic random
// source. The engine exposes fixed-depth search (not a node counter), so depth
// plus seed is the reproducibility contract for this corpus.
func tacticsProfile() Profile {
	p := Medium
	p.MaxDepth = 5
	p.TimeBudget = 3 * time.Second
	p.Randomness = 0
	return p
}

// TestTacticsSuite runs a curated corpus whose best move is objectively
// verifiable: mate, a knight fork of king and queen, capture of an undefended
// queen or rook, and unstoppable promotion. No expected move is invented —
// each one follows from the material/mate geometry of its position.
func TestTacticsSuite(t *testing.T) {
	cases := []struct {
		name string
		fen  string
		from string
		to   string
		why  string
	}{
		{
			name: "back_rank_mate",
			fen:  "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1",
			from: "a1", to: "a8",
			why: "Ra8# is a forced mate; no other move ends the game",
		},
		{
			name: "rook_mate_second_file",
			fen:  "6k1/5ppp/8/8/8/8/5PPP/2R3K1 w - - 0 1",
			from: "c1", to: "c8",
			why: "Rc8# is a forced mate on the back rank",
		},
		{
			name: "knight_fork_king_queen",
			fen:  "3q3k/8/3N4/8/8/8/8/6K1 w - - 0 1",
			from: "d6", to: "f7",
			why: "Nf7+ forks the king on h8 and the undefended queen on d8",
		},
		{
			name: "hanging_queen",
			fen:  "4k3/8/8/3q4/8/8/8/3RK3 w - - 0 1",
			from: "d1", to: "d5",
			why: "Rxd5 wins a queen that is not defended",
		},
		{
			name: "undefended_rook_on_e2",
			fen:  "4k3/8/8/8/8/8/4r3/3RK3 w - - 0 1",
			from: "e1", to: "e2",
			why: "Rxe2 wins the undefended rook; the black king is too far to recapture",
		},
		{
			name: "undefended_rook_on_a8",
			fen:  "r7/8/8/8/8/8/8/R3K2k w - - 0 1",
			from: "a1", to: "a8",
			why: "Rxa8 wins the only black piece",
		},
		{
			name: "promotion_to_queen",
			fen:  "8/P7/8/8/8/8/8/4K2k w - - 0 1",
			from: "a7", to: "a8",
			why: "a8=Q promotes unopposed; under-promotion leaves material on the table",
		},
	}
	cfg := tacticsProfile()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pos, err := chess.FromFEN(tc.fen)
			if err != nil {
				t.Fatal(err)
			}
			legal := chess.GenerateLegalMoves(&pos)
			want := chess.Move{From: chess.ParseSquare(tc.from), To: chess.ParseSquare(tc.to)}
			found := false
			for _, m := range legal {
				if m.From == want.From && m.To == want.To {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("expected best move %s%s is not legal (%s)", tc.from, tc.to, tc.why)
			}

			ClearTT()
			SetSearchSeed(1)
			got := SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil)
			if got.Move.From != want.From || got.Move.To != want.To {
				t.Fatalf("best move = %s%s, want %s%s (%s)",
					chess.SquareName(got.Move.From), chess.SquareName(got.Move.To), tc.from, tc.to, tc.why)
			}
			if tc.name == "promotion_to_queen" && got.Move.Promo != chess.Queen {
				t.Fatalf("promotion piece = %d, want queen", got.Move.Promo)
			}
		})
	}
}

// TestTacticsSuiteDeterministic guards the harness prerequisite: the same
// position, depth and seed must produce the same move twice.
func TestTacticsSuiteDeterministic(t *testing.T) {
	cfg := tacticsProfile()
	pos, err := chess.FromFEN("3q3k/8/3N4/8/8/8/8/6K1 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	moves := make([]chess.Move, 2)
	for i := range moves {
		ClearTT()
		SetSearchSeed(1)
		moves[i] = SearchDetailed(pos, cfg, time.Now().Add(cfg.TimeBudget), nil).Move
	}
	if moves[0] != moves[1] {
		t.Fatalf("fixed-depth search is not deterministic: %v then %v", moves[0], moves[1])
	}
}
