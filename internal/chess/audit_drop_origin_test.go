package chess

import "testing"

// TestAuditCrazyhouseDropHasNoOriginSquare documents and guards the audit
// finding that drop moves carry From == NoSquare (-1). Every consumer that
// indexes the board or move history by a move's origin must skip drops first.
func TestAuditCrazyhouseDropHasNoOriginSquare(t *testing.T) {
	p := NewCrazyhouseGame()
	p.AddPocket(White, Knight, 1)
	p.STM = White
	mv := DropMove(Knight, ParseSquare("f3"))
	if mv.From != NoSquare {
		t.Fatalf("drop From = %d, want NoSquare", mv.From)
	}
	if !mv.IsDrop() {
		t.Fatal("drop flag not set")
	}
	// The SAN conflict scan for ordinary moves must survive a position that
	// also contains legal drops (previously indexed p.Board[-1]).
	for _, m := range GenerateLegalMoves(&p) {
		if m.IsDrop() {
			continue
		}
		_ = MoveToSAN(&p, m)
	}
}
