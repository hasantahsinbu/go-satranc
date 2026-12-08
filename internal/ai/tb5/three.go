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
	t := &threeTable{kind: kind, wdl: make([]int8, threeN), dtm: make([]uint16, threeN)}
	for i := 0; i < threeN; i++ {
		sk, wk, piece, stm := threeDecode(i)
		p, ok := threePosition(kind, sk, wk, piece, chess.Color(1-2*stm))
		if !ok || !threeLegal(p, stm) {
			t.wdl[i] = threeInvalid
			t.dtm[i] = dtmNone
			continue
		}
		moves := chess.GenerateLegalMoves(p)
		if len(moves) == 0 {
			if chess.InCheck(p) {
				t.wdl[i], t.dtm[i] = threeLoss, 0
			} else {
				t.wdl[i], t.dtm[i] = threeDraw, dtmNone
			}
			continue
		}
		if kind == chess.Bishop || kind == chess.Knight {
			// K+B/K+N versus K cannot force mate.
			t.wdl[i], t.dtm[i] = threeDraw, dtmNone
			continue
		}
		t.wdl[i] = threeUnknown
		t.dtm[i] = dtmNone
	}
	for pass := 0; pass < 256; pass++ {
		changed := false
		for i := 0; i < threeN; i++ {
			if t.wdl[i] != threeUnknown {
				continue
			}
			sk, wk, piece, stm := threeDecode(i)
			p, _ := threePosition(kind, sk, wk, piece, chess.Color(1-2*stm))
			moves := chess.GenerateLegalMoves(p)
			winDTM := int(1 << 30)
			maxWinDTM := 0
			allKnown, anyLoss, anyDraw, anyWin := true, false, false, false
			for _, m := range moves {
				cw, cd := t.childAfter(p, m)
				if cw == threeUnknown || cw == threeInvalid {
					allKnown = false
					continue
				}
				switch cw {
				case threeLoss:
					anyLoss = true
					if int(cd) < winDTM {
						winDTM = int(cd)
					}
				case threeWin:
					anyWin = true
					if int(cd) > maxWinDTM {
						maxWinDTM = int(cd)
					}
				default:
					anyDraw = true
				}
			}
			if anyLoss {
				t.wdl[i] = threeWin
				t.dtm[i] = uint16(winDTM + 1)
				changed = true
				continue
			}
			if allKnown && len(moves) > 0 {
				if anyDraw {
					t.wdl[i], t.dtm[i] = threeDraw, dtmNone
				} else if anyWin {
					t.wdl[i] = threeLoss
					t.dtm[i] = uint16(maxWinDTM + 1)
				} else {
					t.wdl[i], t.dtm[i] = threeDraw, dtmNone
				}
				changed = true
			}
		}
		if !changed {
			break
		}
	}
	for i := 0; i < threeN; i++ {
		if t.wdl[i] == threeUnknown {
			t.wdl[i], t.dtm[i] = threeDraw, dtmNone
		}
	}
	threeMu.Lock()
	threeCache[kind] = t
	threeMu.Unlock()
	return t
}

// childAfter resolves one successor. Capturing the strong piece reaches KVK
// (draw); promotion reaches the promoted piece's exact table.
func (t *threeTable) childAfter(p *chess.Position, m chess.Move) (int8, uint16) {
	target := p.Board[m.To]
	if target != chess.Empty && target > 0 && chess.PieceType(target) == t.kind {
		return threeDraw, dtmNone
	}
	child := p.Clone()
	chess.MakeMove(&child, m)
	pk := t.kind
	if t.kind == chess.Pawn && m.Flags.Has(chess.FlagPromotion) {
		pk = chess.PieceType(m.Promo)
	}
	pieceSq := chess.NoSquare
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := child.Board[sq]
		if pc > 0 && chess.PieceType(pc) == pk {
			pieceSq = sq
			break
		}
	}
	if pieceSq == chess.NoSquare {
		return threeDraw, dtmNone
	}
	table := t
	if pk != t.kind {
		table = buildThree(pk)
	}
	idx := threeIndex(sq64(child.KingSq[0]), sq64(child.KingSq[1]), sq64(pieceSq), boolToInt(child.STM == chess.Black))
	return table.wdl[idx], table.dtm[idx]
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func threePosition(kind chess.Piece, sk, wk, piece int, stm chess.Color) (*chess.Position, bool) {
	if sk == wk || sk == piece || wk == piece {
		return nil, false
	}
	p := &chess.Position{STM: stm}
	for i := range p.Board {
		p.Board[i] = chess.Empty
	}
	p.Board[square64(sk)] = chess.WK
	p.Board[square64(wk)] = chess.BK
	p.Board[square64(piece)] = chess.WP
	if kind != chess.Pawn {
		p.Board[square64(piece)] = kind
	}
	p.KingSq[0] = square64(sk)
	p.KingSq[1] = square64(wk)
	p.Hash = p.ComputeHash()
	return p, true
}

func threeLegal(p *chess.Position, stm int) bool {
	sk, wk := p.KingSq[0], p.KingSq[1]
	if !sk.Valid() || !wk.Valid() {
		return false
	}
	if abs(fileOf(sk)-fileOf(wk)) <= 1 && abs(rankOf(sk)-rankOf(wk)) <= 1 {
		return false
	}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		if p.Board[sq] == chess.WP || p.Board[sq] == chess.BP {
			if rankOf(sq) == 0 || rankOf(sq) == 7 {
				return false
			}
		}
	}
	// The side that just moved may not be in check.
	sideNotToMove := chess.Color(2*stm - 1)
	king := p.KingSq[0]
	if sideNotToMove == chess.Black {
		king = p.KingSq[1]
	}
	if chess.IsSquareAttacked(p, king, sideNotToMove.Opponent()) {
		return false
	}
	return true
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
