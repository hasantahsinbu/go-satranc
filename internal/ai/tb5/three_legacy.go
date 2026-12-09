package tb5

import (
	"sync"

	"go-satranc/internal/chess"
)

// legacyTB3Table mirrors the proven retrograde implementation in
// internal/ai/tablebase_retro.go, adapted to the tb5 full-square index.
type legacyTB3Table struct {
	wdl       []int8
	dtm       []int16
	remaining []int16
	maxDtm    []int16
	pre       [][]uint32
	valid     []bool
}

var legacyTB3Store = struct {
	sync.Mutex
	tables map[chess.Piece]*legacyTB3Table
}{tables: make(map[chess.Piece]*legacyTB3Table)}

func legacyTB3Index(sk, wk, ps, stm int) int { return ((sk*64+wk)*64+ps)*2 + stm }

func legacyTBCanonicalKing(sk int, piece chess.Piece) bool {
	file, rank := sk%8, sk/8
	if file > 3 {
		return false
	}
	if piece != chess.WP && rank > 3 {
		return false
	}
	return true
}

func legacyTBCanonCoords(sk, wk, ps int, piece chess.Piece) (int, int, int) {
	file, rank := sk%8, sk/8
	flipFile := file > 3
	flipRank := piece != chess.WP && rank > 3
	mapSq := func(n int) int {
		f, r := n%8, n/8
		if flipFile {
			f = 7 - f
		}
		if flipRank {
			r = 7 - r
		}
		return r*8 + f
	}
	return mapSq(sk), mapSq(wk), mapSq(ps)
}

func legacyTBPosition(sk, wk, ps int, piece chess.Piece, whiteToMove bool) chess.Position {
	var p chess.Position
	for sq := chess.Square(0); sq < 128; sq++ {
		p.Board[sq] = chess.Empty
	}
	skSq, wkSq, psSq := square64(sk), square64(wk), square64(ps)
	p.Board[skSq] = chess.WK
	p.Board[wkSq] = chess.BK
	p.Board[psSq] = piece
	p.KingSq[0], p.KingSq[1] = skSq, wkSq
	p.EP = chess.NoSquare
	if whiteToMove {
		p.STM = chess.White
	} else {
		p.STM = chess.Black
	}
	p.Hash = p.ComputeHash()
	return p
}

func legacyTB3Valid(sk, wk, ps int, piece chess.Piece, whiteToMove bool) bool {
	if sk == wk || sk == ps || wk == ps {
		return false
	}
	skF, skR := sk%8, sk/8
	wkF, wkR := wk%8, wk/8
	psR := ps / 8
	df, dr := skF-wkF, skR-wkR
	if df < 0 {
		df = -df
	}
	if dr < 0 {
		dr = -dr
	}
	if df <= 1 && dr <= 1 {
		return false
	}
	if piece == chess.WP && (psR == 0 || psR == 7) {
		return false
	}
	p := legacyTBPosition(sk, wk, ps, piece, whiteToMove)
	if whiteToMove && chess.IsSquareAttacked(&p, p.KingSq[1], chess.White) {
		return false
	}
	return true
}

func legacyGetTB3(kind chess.Piece) *legacyTB3Table {
	legacyTB3Store.Lock()
	defer legacyTB3Store.Unlock()
	if t, ok := legacyTB3Store.tables[kind]; ok {
		return t
	}
	piece := kind
	if piece != chess.Pawn {
		piece = kind
	}
	t := &legacyTB3Table{
		wdl: make([]int8, threeN), dtm: make([]int16, threeN),
		remaining: make([]int16, threeN), maxDtm: make([]int16, threeN),
		pre: make([][]uint32, threeN), valid: make([]bool, threeN),
	}
	queue := make([]uint32, 0, 4096)
	for sk := 0; sk < 64; sk++ {
		if !legacyTBCanonicalKing(sk, piece) {
			continue
		}
		for wk := 0; wk < 64; wk++ {
			for ps := 0; ps < 64; ps++ {
				for stm := 0; stm < 2; stm++ {
					idx := legacyTB3Index(sk, wk, ps, stm)
					if !legacyTB3Valid(sk, wk, ps, piece, stm == 0) {
						continue
					}
					t.valid[idx] = true
					p := legacyTBPosition(sk, wk, ps, piece, stm == 0)
					moves := chess.GenerateLegalMoves(&p)
					if len(moves) == 0 {
						if chess.InCheck(&p) {
							t.wdl[idx] = -1
							t.dtm[idx] = 0
							queue = append(queue, uint32(idx))
						}
						continue
					}
					drawOption, specialWin := false, false
					normal := int16(0)
					for _, mv := range moves {
						if mv.Flags.Has(chess.FlagPromotion) {
							specialWin = true
							continue
						}
						if p.Board[mv.To] != chess.Empty {
							drawOption = true
							continue
						}
						normal++
						q := p
						chess.MakeMove(&q, mv)
						ns := sq64(q.KingSq[0])
						nw := sq64(q.KingSq[1])
						np := -1
						for sq := chess.Square(0); sq < 128; sq++ {
							if sq&0x88 != 0 || q.Board[sq] == chess.Empty || chess.PieceType(q.Board[sq]) == chess.King {
								continue
							}
							np = sq64(sq)
							break
						}
						if np < 0 || !legacyTB3Valid(ns, nw, np, piece, q.STM == chess.White) {
							continue
						}
						cs, cw, cp := legacyTBCanonCoords(ns, nw, np, piece)
						nidx := legacyTB3Index(cs, cw, cp, boolToInt(q.STM == chess.Black))
						t.pre[nidx] = append(t.pre[nidx], uint32(idx))
					}
					if drawOption {
						t.wdl[idx] = 0
						t.remaining[idx] = -1
					} else if specialWin {
						t.wdl[idx] = 1
						t.dtm[idx] = 1
						queue = append(queue, uint32(idx))
					} else {
						t.remaining[idx] = normal
						if normal == 0 {
							t.wdl[idx] = 0
						}
					}
				}
			}
		}
	}
	for head := 0; head < len(queue); head++ {
		cur := int(queue[head])
		switch t.wdl[cur] {
		case -1:
			for _, p := range t.pre[cur] {
				pi := int(p)
				if t.wdl[pi] != 0 || t.remaining[pi] < 0 {
					continue
				}
				t.wdl[pi] = 1
				t.dtm[pi] = t.dtm[cur] + 1
				queue = append(queue, p)
			}
		case 1:
			for _, p := range t.pre[cur] {
				pi := int(p)
				if t.wdl[pi] != 0 || t.remaining[pi] < 0 {
					continue
				}
				t.remaining[pi]--
				if t.dtm[cur] > t.maxDtm[pi] {
					t.maxDtm[pi] = t.dtm[cur]
				}
				if t.remaining[pi] <= 0 {
					t.wdl[pi] = -1
					t.dtm[pi] = t.maxDtm[pi] + 1
					queue = append(queue, p)
				}
			}
		}
	}
	legacyTB3Store.tables[kind] = t
	return t
}

func buildThreeLegacy(kind chess.Piece) *threeTable {
	t := &threeTable{kind: kind, wdl: make([]int8, threeN), dtm: make([]uint16, threeN)}
	for i := range t.wdl {
		t.wdl[i] = threeInvalid
		t.dtm[i] = dtmNone
	}
	if kind == chess.Bishop || kind == chess.Knight {
		for i := range t.wdl {
			t.wdl[i] = threeDraw
		}
		return t
	}
	legacy := legacyGetTB3(kind)
	for i := 0; i < threeN; i++ {
		sk, wk, ps, stm := threeDecode(i)
		if !legacyTB3Valid(sk, wk, ps, kind, stm == 0) {
			continue
		}
		cs, cw, cp := legacyTBCanonCoords(sk, wk, ps, kind)
		idx := legacyTB3Index(cs, cw, cp, boolToInt(stm == 1))
		if !legacy.valid[idx] {
			continue
		}
		t.wdl[i] = legacy.wdl[idx]
		t.dtm[i] = uint16(legacy.dtm[idx])
		if legacy.wdl[idx] == 0 && legacy.dtm[idx] == 0 {
			t.dtm[i] = dtmNone
		}
	}
	return t
}
