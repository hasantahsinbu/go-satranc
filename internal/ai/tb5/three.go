package tb5

import (
	"sync"

	"go-satranc/internal/chess"
)

// Three-piece exact tables are needed to resolve every capture edge out of the
// five-piece materials. They are small enough to build in memory once and are
// cached for the process lifetime.
const (
	threeN       = 64 * 64 * 64 * 2
	threeUnknown = int8(9)
	threeInvalid = int8(8)
	threeDraw    = int8(0)
	threeWin     = int8(1)
	threeLoss    = int8(-1)
	dtmNone      = uint16(0xffff)
)

type threeTable struct {
	kind chess.Piece // strong non-king piece (Q,R,B,N,P)
	wdl  []int8
	dtm  []uint16
}

var (
	threeMu    sync.Mutex
	threeCache = map[chess.Piece]*threeTable{}
)

func sq64(sq chess.Square) int {
	return (int(sq)>>4)*8 + int(sq)&7
}

func square64(i int) chess.Square {
	if i < 0 || i >= 64 {
		return chess.NoSquare
	}
	return chess.Square((i/8)*16 + i%8)
}

func threeIndex(sk, wk, piece, stm int) int {
	return (((sk*64+wk)*64+piece)*2 + stm)
}

func threeDecode(i int) (sk, wk, piece, stm int) {
	stm = i & 1
	i >>= 1
	piece = i % 64
	i /= 64
	wk = i % 64
	i /= 64
	sk = i % 64
	return
}

func buildThree(kind chess.Piece) *threeTable {
	threeMu.Lock()
	if t, ok := threeCache[kind]; ok {
		threeMu.Unlock()
		return t
	}
	threeMu.Unlock()
	// Build dependencies first: pawn promotions need Q/R/B/N.
	if kind == chess.Pawn {
		for _, dep := range []chess.Piece{chess.Queen, chess.Rook, chess.Bishop, chess.Knight} {
			if dep != kind {
				_ = buildThree(dep)
			}
		}
	}
	t := buildThreeLegacy(kind)
	threeMu.Lock()
	threeCache[kind] = t
	threeMu.Unlock()
	return t
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func fileOf(sq chess.Square) int { return int(sq) & 7 }
func rankOf(sq chess.Square) int { return int(sq) >> 4 }
func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// threeResult returns (wdl, dtm) for a 3-piece position in the canonical
// strong-White orientation.
func threeResult(kind chess.Piece, p *chess.Position) (int8, uint16, bool) {
	t := buildThree(kind)
	pieceSq := chess.NoSquare
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		if chess.PieceType(p.Board[sq]) == kind && kind != chess.King {
			pieceSq = sq
			break
		}
	}
	if pieceSq == chess.NoSquare {
		return threeDraw, dtmNone, true
	}
	idx := threeIndex(sq64(p.KingSq[0]), sq64(p.KingSq[1]), sq64(pieceSq), boolToInt(p.STM == chess.Black))
	w, d := t.wdl[idx], t.dtm[idx]
	if w == threeInvalid || w == threeUnknown {
		return threeUnknown, dtmNone, false
	}
	return w, d, true
}
