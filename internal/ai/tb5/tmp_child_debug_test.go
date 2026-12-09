package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpChildDebug(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/q7/K6k w - - 0 2")
	if err != nil {
		t.Fatal(err)
	}
	m, idx, ok := fourQuery(&p)
	sk, wk, p1, p2, stm := decodeSlot(idx)
	pos, posOK := fourPositionFromSlot(m, sk, wk, p1, p2, stm)
	t.Logf("m=%s idx=%d ok=%v slots=%d,%d,%d,%d,%d posOK=%v legal=%v", m, idx, ok, sk, wk, p1, p2, stm, posOK, legalState(pos))
	if pos != nil {
		t.Logf("canonical=%s", pos.FEN())
	}
	t.Logf("orig=%s", p.FEN())
}
