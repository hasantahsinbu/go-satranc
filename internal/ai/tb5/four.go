package tb5

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"go-satranc/internal/chess"
)

// Four-piece pawnless tables are required for pawn-promotion edges out of
// KQvKP/KRvKP. They share the same four-slot canonical index as the two
// feasible five-piece (actually four-slot) materials.
type fourMaterial string

const (
	fKQvKQ fourMaterial = "KQvKQ"
	fKQvKR fourMaterial = "KQvKR"
	fKQvKB fourMaterial = "KQvKB"
	fKQvKN fourMaterial = "KQvKN"
	fKRvKQ fourMaterial = "KRvKQ"
	fKRvKR fourMaterial = "KRvKR"
	fKRvKB fourMaterial = "KRvKB"
	fKRvKN fourMaterial = "KRvKN"
)

type fourSpec struct {
	p1, p2 chess.Piece
	equal  bool
}

var fourSpecs = map[fourMaterial]fourSpec{
	fKQvKQ: {chess.Queen, chess.Queen, true},
	fKQvKR: {chess.Queen, chess.Rook, false},
	fKQvKB: {chess.Queen, chess.Bishop, false},
	fKQvKN: {chess.Queen, chess.Knight, false},
	fKRvKQ: {chess.Rook, chess.Queen, false},
	fKRvKR: {chess.Rook, chess.Rook, true},
	fKRvKB: {chess.Rook, chess.Bishop, false},
	fKRvKN: {chess.Rook, chess.Knight, false},
}

type fourTable struct {
	material fourMaterial
	spec     fourSpec
	wdl      []int8
	dtm      []uint16
}

var (
	fourMu    sync.Mutex
	fourCache = map[fourMaterial]*fourTable{}
)

func fourMaterialFor(p *chess.Position) (fourMaterial, chess.Color, bool) {
	var pieces [2]struct {
		kind  chess.Piece
		sq    chess.Square
		color chess.Color
	}
	n := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		if n >= 2 {
			return "", 0, false
		}
		c := chess.White
		if pc < 0 {
			c = chess.Black
		}
		pieces[n] = struct {
			kind  chess.Piece
			sq    chess.Square
			color chess.Color
		}{chess.PieceType(pc), sq, c}
		n++
	}
	if n != 2 || pieces[0].color == pieces[1].color {
		return "", 0, false
	}
	w, b := pieces[0], pieces[1]
	if w.color == chess.Black {
		w, b = b, w
	}
	wVal, bVal := chess.Piece(0), chess.Piece(0)
	switch w.kind {
	case chess.Queen:
		wVal = chess.Queen
	case chess.Rook:
		wVal = chess.Rook
	}
	switch b.kind {
	case chess.Queen:
		bVal = chess.Queen
	case chess.Rook:
		bVal = chess.Rook
	case chess.Bishop:
		bVal = chess.Bishop
	case chess.Knight:
		bVal = chess.Knight
	}
	if wVal == 0 || bVal == 0 {
		return "", 0, false
	}
	if wVal == bVal {
		// Equal material: canonical representative is the lexicographically
		// smaller of the direct and colour-swapped orientations.
		if w.sq < b.sq {
			m := fourMaterialName(w.kind, b.kind)
			return m, chess.White, m != ""
		}
		m := fourMaterialName(w.kind, b.kind)
		return m, chess.Black, m != ""
	}
	if wVal > bVal {
		m := fourMaterialName(w.kind, b.kind)
		return m, chess.White, m != ""
	}
	// Black has the stronger piece; canonical material is named from White's
	// perspective with that piece first.
	m := fourMaterialName(b.kind, w.kind)
	return m, chess.Black, m != ""
}

func fourMaterialName(strong, weak chess.Piece) fourMaterial {
	var s, w byte
	switch strong {
	case chess.Queen:
		s = 'Q'
	case chess.Rook:
		s = 'R'
	}
	switch weak {
	case chess.Queen:
		w = 'Q'
	case chess.Rook:
		w = 'R'
	case chess.Bishop:
		w = 'B'
	case chess.Knight:
		w = 'N'
	}
	if s == 0 || w == 0 {
		return ""
	}
	return fourMaterial("K" + string(s) + "vK" + string(w))
}

func fourQuery(p *chess.Position) (fourMaterial, int, bool) {
	m, strong, ok := fourMaterialFor(p)
	if !ok {
		return "", 0, false
	}
	spec := fourSpecs[m]
	var wSq, bSq chess.Square
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		if pc > 0 {
			wSq = sq
		} else {
			bSq = sq
		}
	}
	if wSq == chess.NoSquare || bSq == chess.NoSquare {
		return "", 0, false
	}
	var sk, wk, p1, p2, stm int
	if strong == chess.White {
		sk, wk = sq64(p.KingSq[0]), sq64(p.KingSq[1])
		p1, p2 = sq64(wSq), sq64(bSq)
		stm = boolToInt(p.STM == chess.Black)
	} else {
		sk = rotate180(sq64(p.KingSq[1]))
		wk = rotate180(sq64(p.KingSq[0]))
		p1 = rotate180(sq64(bSq))
		p2 = rotate180(sq64(wSq))
		stm = boolToInt(p.STM == chess.White)
	}
	sk, wk, p1, p2, _ = canonicalSlots(sk, wk, p1, p2)
	idx := slotIndex(sk, wk, p1, p2, stm)
	if spec.equal {
		// Try the colour-swapped representative too and pick the smaller slot.
		sk2 := rotate180(sq64(p.KingSq[1]))
		wk2 := rotate180(sq64(p.KingSq[0]))
		p12 := rotate180(sq64(wSq))
		p22 := rotate180(sq64(bSq))
		sk2, wk2, p12, p22, _ = canonicalSlots(sk2, wk2, p12, p22)
		idx2 := slotIndex(sk2, wk2, p12, p22, boolToInt(p.STM == chess.White))
		if idx2 < idx {
			idx = idx2
		}
	}
	return m, idx, true
}

func fourPositionFromSlot(m fourMaterial, sk, wk, p1, p2, stm int) (*chess.Position, bool) {
	if sk == wk || sk == p1 || sk == p2 || wk == p1 || wk == p2 || p1 == p2 {
		return nil, false
	}
	spec, ok := fourSpecs[m]
	if !ok {
		return nil, false
	}
	p := &chess.Position{STM: chess.Color(1 - 2*stm)}
	for i := range p.Board {
		p.Board[i] = chess.Empty
	}
	p.Board[square64(sk)] = chess.WK
	p.Board[square64(wk)] = chess.BK
	p.KingSq[0], p.KingSq[1] = square64(sk), square64(wk)
	p.Board[square64(p1)] = spec.p1
	p.Board[square64(p2)] = -spec.p2
	p.Hash = p.ComputeHash()
	return p, true
}

func buildFour(ctx context.Context, m fourMaterial) (*fourTable, error) {
	fourMu.Lock()
	if t, ok := fourCache[m]; ok {
		fourMu.Unlock()
		return t, nil
	}
	fourMu.Unlock()
	spec, ok := fourSpecs[m]
	if !ok {
		return nil, fmt.Errorf("unknown four-piece material %s", m)
	}
	n := int(stateCount(KQvKP) * 2)
	wdl := make([]int8, n)
	dtm := make([]uint16, n)
	rem := make([]uint8, n)
	hasDraw := make([]uint8, n)
	scratch := make([]uint16, n)
	for i := range wdl {
		wdl[i] = threeUnknown
		dtm[i] = dtmNone
	}
	buckets := make([][]int32, 16)
	push := func(d int, idx int32) error {
		if d < 0 || d > 65534 {
			return errors.New("four-piece DTM overflow")
		}
		for d >= len(buckets) {
			buckets = append(buckets, nil)
		}
		buckets[d] = append(buckets[d], idx)
		return nil
	}
	for i := 0; i < n; i++ {
		if ctx != nil && i&0xffff == 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			default:
			}
		}
		sk, wk, p1, p2, stm := decodeSlot(i)
		p, ok := fourPositionFromSlot(m, sk, wk, p1, p2, stm)
		if !ok || !legalState(p) {
			wdl[i] = threeInvalid
			continue
		}
		moves := chess.GenerateLegalMoves(p)
		if len(moves) == 0 {
			if chess.InCheck(p) {
				wdl[i], dtm[i] = threeLoss, 0
				_ = push(0, int32(i))
			} else {
				wdl[i], dtm[i] = threeDraw, dtmNone
			}
			continue
		}
		unknown, draw := 0, 0
		winMin, maxWin := 1<<30, 0
		immediate := false
		for _, mv := range moves {
			if mv.Flags.Has(chess.FlagCapture) {
				cw, cd, ok := fourCaptureResult(p, mv)
				if !ok {
					return nil, unsupportedMaterialError("capture in " + Material(m))
				}
				switch cw {
				case threeLoss:
					immediate = true
					if int(cd)+1 < winMin {
						winMin = int(cd) + 1
					}
				case threeDraw:
					draw = 1
				case threeWin:
					if int(cd)+1 > maxWin {
						maxWin = int(cd) + 1
					}
				}
				continue
			}
			unknown++
		}
		scratch[i] = uint16(maxWin)
		if immediate {
			wdl[i] = threeWin
			dtm[i] = uint16(winMin)
			_ = push(winMin, int32(i))
			continue
		}
		if unknown == 0 {
			if draw != 0 {
				wdl[i], dtm[i] = threeDraw, dtmNone
			} else {
				wdl[i] = threeLoss
				dtm[i] = uint16(maxWin)
				_ = push(maxWin, int32(i))
			}
			continue
		}
		rem[i] = uint8(minInt(unknown, 255))
		hasDraw[i] = uint8(draw)
	}
	for cur := 0; cur < len(buckets); cur++ {
		for _, idx32 := range buckets[cur] {
			idx := int(idx32)
			if wdl[idx] != threeWin && wdl[idx] != threeLoss {
				continue
			}
			sk, wk, p1, p2, stm := decodeSlot(idx)
			p, ok := fourPositionFromSlot(m, sk, wk, p1, p2, stm)
			if !ok {
				continue
			}
			forEachPredecessor(p, func(pred int) {
				if pred < 0 || pred >= n {
					return
				}
				if wdl[pred] == threeWin && wdl[idx] == threeLoss && cur+1 < int(dtm[pred]) {
					dtm[pred] = uint16(cur + 1)
					_ = push(cur+1, int32(pred))
					return
				}
				if wdl[pred] != threeUnknown {
					return
				}
				if wdl[idx] == threeLoss {
					wdl[pred] = threeWin
					dtm[pred] = uint16(cur + 1)
					_ = push(cur+1, int32(pred))
					return
				}
				if rem[pred] == 0 {
					return
				}
				rem[pred]--
				if uint16(cur+1) > scratch[pred] {
					scratch[pred] = uint16(cur + 1)
				}
				if rem[pred] == 0 {
					if hasDraw[pred] != 0 {
						wdl[pred], dtm[pred] = threeDraw, dtmNone
					} else {
						wdl[pred] = threeLoss
						dtm[pred] = scratch[pred]
						_ = push(int(dtm[pred]), int32(pred))
					}
				}
			})
		}
	}
	for i := 0; i < n; i++ {
		if wdl[i] == threeUnknown {
			wdl[i], dtm[i] = threeDraw, dtmNone
		}
	}
	t := &fourTable{material: m, spec: spec, wdl: wdl, dtm: dtm}
	fourMu.Lock()
	fourCache[m] = t
	fourMu.Unlock()
	return t, nil
}

func fourCaptureResult(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
	child := p.Clone()
	chess.MakeMove(&child, mv)
	return threeFromBoard(&child)
}

// threeFromBoard resolves a position with exactly two kings and one non-king
// piece through the canonical three-piece tables.
func threeFromBoard(p *chess.Position) (int8, uint16, bool) {
	var pieceSq chess.Square = chess.NoSquare
	var kind chess.Piece
	var color chess.Color
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		if pieceSq != chess.NoSquare {
			return threeUnknown, dtmNone, false
		}
		pieceSq = sq
		kind = chess.PieceType(pc)
		color = chess.White
		if pc < 0 {
			color = chess.Black
		}
	}
	if pieceSq == chess.NoSquare {
		return threeDraw, dtmNone, true
	}
	canon := &chess.Position{STM: p.STM}
	for i := range canon.Board {
		canon.Board[i] = chess.Empty
	}
	sk, wk, ps := p.KingSq[0], p.KingSq[1], pieceSq
	if color == chess.Black {
		sk = square64(rotate180(sq64(p.KingSq[1])))
		wk = square64(rotate180(sq64(p.KingSq[0])))
		ps = square64(rotate180(sq64(pieceSq)))
		if p.STM == chess.White {
			canon.STM = chess.Black
		} else {
			canon.STM = chess.White
		}
	}
	canon.Board[sk] = chess.WK
	canon.Board[wk] = chess.BK
	if kind == chess.Pawn {
		canon.Board[ps] = chess.WP
	} else {
		canon.Board[ps] = kind
	}
	canon.KingSq[0], canon.KingSq[1] = sk, wk
	canon.Hash = canon.ComputeHash()
	return threeResult(kind, canon)
}

func fourLookup(m fourMaterial, p *chess.Position) (int8, uint16, bool) {
	t, err := buildFour(nil, m)
	if err != nil {
		return threeUnknown, dtmNone, false
	}
	return fourLookupTable(t, p)
}

// fourLookupCached never starts a multi-minute table build; probe best-move
// selection uses it so an HTTP request cannot block on generation.
func fourLookupCached(m fourMaterial, p *chess.Position) (int8, uint16, bool) {
	fourMu.Lock()
	t := fourCache[m]
	fourMu.Unlock()
	if t == nil {
		return threeUnknown, dtmNone, false
	}
	return fourLookupTable(t, p)
}

func fourLookupTable(t *fourTable, p *chess.Position) (int8, uint16, bool) {
	_, idx, ok := fourQuery(p)
	if !ok {
		return threeUnknown, dtmNone, false
	}
	w := t.wdl[idx]
	if w == threeUnknown || w == threeInvalid {
		return threeUnknown, dtmNone, false
	}
	return w, t.dtm[idx], true
}

func clearFourCache() {
	fourMu.Lock()
	fourCache = map[fourMaterial]*fourTable{}
	fourMu.Unlock()
}
