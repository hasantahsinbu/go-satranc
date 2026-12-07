package server

import (
	"testing"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

// TestDropStateHasNoOffBoardFrom guards the pocket-drop projection: a drop has
// From == NoSquare, and squareString(NoSquare) used to leak "h0" into state.
func TestDropStateHasNoOffBoardFrom(t *testing.T) {
	pos := chess.NewCrazyhouseGame()
	pos.AddPocket(chess.White, chess.Knight, 1)
	g := &Game{
		ID: "drop-state", pos: pos, playerColor: chess.White,
		hashes:    map[uint64]int{pos.Hash: 1},
		evalCache: map[uint64]ai.Evaluation{},
	}
	var drop chess.Move
	for _, m := range chess.GenerateLegalMoves(&g.pos) {
		if m.IsDrop() {
			drop = m
			break
		}
	}
	if drop == (chess.Move{}) {
		t.Fatal("no legal crazyhouse drop generated")
	}
	san := chess.MoveToSAN(&g.pos, drop)
	g.undos = append(g.undos, chess.MakeMove(&g.pos, drop))
	g.history = append(g.history, drop)
	g.san = append(g.san, san)
	g.hashes[g.pos.Hash]++

	st := g.stateLocked()
	if st.LastMove == nil {
		t.Fatal("missing last move")
	}
	if st.LastMove.From != "" {
		t.Fatalf("drop from = %q, want empty", st.LastMove.From)
	}
	if st.LastMove.Drop != chess.PieceLetter(drop.Promo) {
		t.Fatalf("drop letter = %q, want %q", st.LastMove.Drop, chess.PieceLetter(drop.Promo))
	}
	if st.LastMove.To != chess.SquareName(drop.To) {
		t.Fatalf("drop to = %q, want %q", st.LastMove.To, chess.SquareName(drop.To))
	}
}
