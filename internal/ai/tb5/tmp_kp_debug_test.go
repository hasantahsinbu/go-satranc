package tb5

import (
	"go-satranc/internal/chess"
	"testing"
)

func TestTmpKPDebug(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/p7/K2k4 w - - 0 2")
	if err != nil {
		t.Fatal(err)
	}
	sk, wk, ps := p.KingSq[0], p.KingSq[1], chess.Square(16)
	if true {
		sk = square64(rotate180(sq64(p.KingSq[1])))
		wk = square64(rotate180(sq64(p.KingSq[0])))
		ps = square64(rotate180(sq64(ps)))
	}
	cs, cw, cp := legacyTBCanonCoords(sq64(sk), sq64(wk), sq64(ps), chess.Pawn)
	idx := legacyTB3Index(cs, cw, cp, 1)
	legacy := legacyGetTB3(chess.Pawn)
	t.Logf("orig=%v,%v,%v canon=%d,%d,%d idx=%d valid=%v wdl=%d dtm=%d", sk, wk, ps, cs, cw, cp, idx, legacy.valid[idx], legacy.wdl[idx], legacy.dtm[idx])
	full := threeIndex(sq64(sk), sq64(wk), sq64(ps), 1)
	a, b, c, d := threeDecode(full)
	t.Logf("full=%d decoded=%d,%d,%d,%d", full, a, b, c, d)
}
