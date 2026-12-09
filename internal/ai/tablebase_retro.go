package ai

import (
	"sync"

	"go-satranc/internal/chess"
)

// tb3Table is a complete retrograde table for three-piece endgames (two kings
// and one non-king piece). States are indexed by strong-king, weak-king and
// piece squares plus side to move; both kings are always present and the
// non-king piece belongs to White after canonicalisation.
type tb3Table struct {
	wdl       []int8
	dtm       []int16
	remaining []int16
	maxDtm    []int16
	pre       [][]uint32
	valid     []bool
}

const tb3States = 64 * 64 * 64 * 2

var tb3Store = struct {
	sync.Mutex
	tables map[string]*tb3Table
}{tables: make(map[string]*tb3Table)}

func tb3Index(sk, wk, ps int, stm int) int {
	return ((sk*64+wk)*64+ps)*2 + stm
}

func tbCanonicalKing(sk int, piece chess.Piece) bool {
	file, rank := sk%8, sk/8
	if file > 3 {
		return false
	}
	if piece != chess.WP && rank > 3 {
		return false
	}
	return true
}

// tbCanonCoords applies the board symmetries used by the retrograde builder.
// Non-pawn positions are symmetric under file and rank reflection; pawns only
// admit horizontal reflection because rank reflection reverses their travel.
func tbCanonCoords(sk, wk, ps int, piece chess.Piece) (int, int, int) {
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

func tbSquare64(sq chess.Square) int {
	return (int(sq)>>4)*8 + (int(sq) & 7)
}

func tbSquare0x88(n int) chess.Square {
	return chess.Square((n/8)*16 + n%8)
}

func tbPieceFor(name string) chess.Piece {
	switch name {
	case "KQvK":
		return chess.WQ
	case "KRvK":
		return chess.WR
	case "KPvK":
		return chess.WP
	}
	return chess.Empty
}

func tbPosition(sk, wk, ps int, piece chess.Piece, whiteToMove bool) chess.Position {
	var p chess.Position
	p.Board[chess.Square(0)] = chess.Empty
	// Clear the whole 0x88 board explicitly.
	for sq := chess.Square(0); sq < 128; sq++ {
		p.Board[sq] = chess.Empty
	}
	skSq, wkSq, psSq := tbSquare0x88(sk), tbSquare0x88(wk), tbSquare0x88(ps)
	p.Board[skSq] = chess.WK
	p.Board[wkSq] = chess.BK
	p.Board[psSq] = piece
	p.KingSq[0], p.KingSq[1] = skSq, wkSq
	if whiteToMove {
		p.STM = chess.White
	} else {
		p.STM = chess.Black
	}
	p.Hash = p.ComputeHash()
	return p
}

func tb3Valid(sk, wk, ps int, piece chess.Piece, whiteToMove bool) bool {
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
		return false // kings may not touch
	}
	if piece == chess.WP {
		if psR == 0 || psR == 7 { // a pawn cannot stand on its first or last rank
			return false
		}
	}
	p := tbPosition(sk, wk, ps, piece, whiteToMove)
	if whiteToMove {
		// Strong side to move: the weak king (side not to move) may not already
		// be in check. Being in check is legal when the weak side is to move.
		weakKing := p.KingSq[1]
		if chess.IsSquareAttacked(&p, weakKing, chess.White) {
			return false
		}
	}
	return true
}

// getTB3 builds (once) the complete retrograde table for a three-piece
// signature. Construction is O(states × legal moves) and is cached for the
// process lifetime; subsequent probes are O(1).
func getTB3(name string) *tb3Table {
	tb3Store.Lock()
	defer tb3Store.Unlock()
	if t, ok := tb3Store.tables[name]; ok {
		return t
	}
	piece := tbPieceFor(name)
	if piece == chess.Empty {
		return nil
	}
	t := &tb3Table{
		wdl: make([]int8, tb3States), dtm: make([]int16, tb3States),
		remaining: make([]int16, tb3States), maxDtm: make([]int16, tb3States),
		pre: make([][]uint32, tb3States), valid: make([]bool, tb3States),
	}
	queue := make([]uint32, 0, 4096)
	for sk := 0; sk < 64; sk++ {
		if !tbCanonicalKing(sk, piece) {
			continue
		}
		for wk := 0; wk < 64; wk++ {
			for ps := 0; ps < 64; ps++ {
				for stm := 0; stm < 2; stm++ {
					idx := tb3Index(sk, wk, ps, stm)
					if !tb3Valid(sk, wk, ps, piece, stm == 0) {
						continue
					}
					t.valid[idx] = true
					p := tbPosition(sk, wk, ps, piece, stm == 0)
					moves := chess.GenerateLegalMoves(&p)
					if len(moves) == 0 {
						if chess.InCheck(&p) {
							t.wdl[idx] = -1
							t.dtm[idx] = 0
							queue = append(queue, uint32(idx))
						}
						continue
					}
					// A weak-side capture of the last piece is an immediate draw;
					// such a state can never be a forced loss.
					drawOption := false
					specialWin := false
					normal := int16(0)
					for _, mv := range moves {
						if mv.Flags.Has(chess.FlagPromotion) {
							// Promoting the pawn creates a different material
							// signature. A new queen/rook is winning, so treat the
							// state as a win for the strong side.
							specialWin = true
							continue
						}
						if p.Board[mv.To] != chess.Empty {
							// Only the weak king can capture (the strong side has no
							// opposing non-king piece to capture).
							drawOption = true
							continue
						}
						normal++
						// The successor index is derived by replaying this one move.
						q := p
						chess.MakeMove(&q, mv)
						ns := tbSquare64(q.KingSq[0])
						nw := tbSquare64(q.KingSq[1])
						np := -1
						for sq := chess.Square(0); sq < 128; sq++ {
							if sq&0x88 != 0 || q.Board[sq] == chess.Empty || chess.PieceType(q.Board[sq]) == chess.King {
								continue
							}
							np = tbSquare64(sq)
							break
						}
						if np < 0 || !tb3Valid(ns, nw, np, piece, q.STM == chess.White) {
							continue
						}
						cs, cw, cp := tbCanonCoords(ns, nw, np, piece)
						nidx := tb3Index(cs, cw, cp, boolIndex(q.STM == chess.White))
						t.pre[nidx] = append(t.pre[nidx], uint32(idx))
					}
					if drawOption {
						// Already a draw; do not enqueue and do not make it a loss.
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
	// Retrograde propagation: a predecessor of a losing position wins; a
	// predecessor whose every reply loses is itself losing.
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
	tb3Store.tables[name] = t
	return t
}

func boolIndex(b bool) int {
	if b {
		return 0
	}
	return 1
}

// canonicalThreePiece returns a strong-side-White position for a three-piece
// supported endgame. If the original strong side was Black the board is
// mirrored vertically and colours are swapped; mate distances are unchanged.
func canonicalThreePiece(p chess.Position) (chess.Position, bool) {
	strong := chess.Empty
	var strongColor chess.Color
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		strong = chess.PieceType(pc)
		strongColor = chess.White
		if pc < 0 {
			strongColor = chess.Black
		}
		break
	}
	if strong == chess.Empty {
		return p, false
	}
	if strongColor == chess.White {
		return p, true
	}
	var q chess.Position
	for sq := chess.Square(0); sq < 128; sq++ {
		q.Board[sq] = chess.Empty
	}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == chess.Empty {
			continue
		}
		from := tbSquare64(sq)
		to := tbSquare0x88((7-from/8)*8 + from%8)
		pc := p.Board[sq]
		if pc > 0 {
			pc = -pc
		} else {
			pc = -pc
		}
		q.Board[to] = pc
	}
	// Recompute king slots and side to move.
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		switch q.Board[sq] {
		case chess.WK:
			q.KingSq[0] = sq
		case chess.BK:
			q.KingSq[1] = sq
		}
	}
	if p.STM == chess.White {
		q.STM = chess.Black
	} else {
		q.STM = chess.White
	}
	q.Hash = q.ComputeHash()
	return q, true
}

// probeThreePiece reads a complete retrograde table. It never starts a search.
func probeThreePiece(name string, p *chess.Position) (TablebaseResult, bool) {
	q, ok := canonicalThreePiece(*p)
	if !ok {
		return TablebaseResult{}, false
	}
	piece := tbPieceFor(name)
	if piece == chess.Empty {
		return TablebaseResult{}, false
	}
	var sk, wk, ps int
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		switch q.Board[sq] {
		case chess.WK:
			sk = tbSquare64(sq)
		case chess.BK:
			wk = tbSquare64(sq)
		default:
			if chess.PieceType(q.Board[sq]) != chess.Empty {
				ps = tbSquare64(sq)
			}
		}
	}
	if !tb3Valid(sk, wk, ps, piece, q.STM == chess.White) {
		return TablebaseResult{Supported: true, Signature: name}, false
	}
	sk, wk, ps = tbCanonCoords(sk, wk, ps, piece)
	t := getTB3(name)
	if t == nil {
		return TablebaseResult{}, false
	}
	idx := tb3Index(sk, wk, ps, boolIndex(q.STM == chess.White))
	if !t.valid[idx] {
		return TablebaseResult{Supported: true, Signature: name}, false
	}
	wdl := int(t.wdl[idx])
	dtm := int(t.dtm[idx])
	return TablebaseResult{Supported: true, Proven: true, Signature: name,
		WDL: wdl, DTMPlies: dtm, DTMMoves: (dtm + 1) / 2, Source: "retrograde"}, true
}
