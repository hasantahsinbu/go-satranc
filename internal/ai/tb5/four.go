package tb5

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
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
	// Dense 2-bit WDL and byte DTM keep all four promotion prerequisites well
	// below the Termux budget. 0xFF means no DTM (draw/invalid).
	wdlPacked []byte
	dtm8      []byte
	maxDTM    uint16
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
		p12 := rotate180(sq64(bSq))
		p22 := rotate180(sq64(wSq))
		sk2, wk2, p12, p22, _ = canonicalSlots(sk2, wk2, p12, p22)
		idx2 := slotIndex(sk2, wk2, p12, p22, boolToInt(p.STM == chess.White))
		if idx2 < idx {
			idx = idx2
		}
	}
	return m, idx, true
}

func fourPositionFromSlot(m fourMaterial, sk, wk, p1, p2, stm int) (*chess.Position, bool) {
	p := &chess.Position{}
	if !fourPositionFromSlotInto(p, m, sk, wk, p1, p2, stm) {
		return nil, false
	}
	return p, true
}

func fourPositionFromSlotInto(p *chess.Position, m fourMaterial, sk, wk, p1, p2, stm int) bool {
	if sk == wk || sk == p1 || sk == p2 || wk == p1 || wk == p2 || p1 == p2 {
		return false
	}
	spec, ok := fourSpecs[m]
	if !ok {
		return false
	}
	for i := range p.Board {
		p.Board[i] = chess.Empty
	}
	p.STM = chess.Color(1 - 2*stm)
	p.Castling = 0
	p.EP = chess.NoSquare
	p.Halfmove, p.Fullmove = 0, 1
	p.Variant = ""
	p.WhiteChecks, p.BlackChecks = 0, 0
	p.Pockets = [2][6]int8{}
	p.Promoted = [128]bool{}
	p.Hash = 0
	p.Board[square64(sk)] = chess.WK
	p.Board[square64(wk)] = chess.BK
	p.KingSq[0], p.KingSq[1] = square64(sk), square64(wk)
	p.Board[square64(p1)] = spec.p1
	p.Board[square64(p2)] = -spec.p2
	return true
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
	if cached, err := readFourDisk(m); err == nil {
		fourMu.Lock()
		fourCache[m] = cached
		fourMu.Unlock()
		return cached, nil
	}
	n := int(stateCount(KQvKP) * 2)
	wdl := make([]int8, n)
	dtm := make([]uint16, n)
	rem := make([]uint8, n)
	hasDraw := newBitSet(n)
	seenWin := newBitSet(n)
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
	// Initialise independent indices in parallel. Each worker owns private
	// bucket slices; merging them after the join avoids locking the hot push
	// path. Values are written by exactly one worker.
	workers := runtime.GOMAXPROCS(0)
	if workers < 1 {
		workers = 1
	}
	if workers > 4 {
		workers = 4
	}
	local := make([][][]int32, workers)
	var wg sync.WaitGroup
	var initErr error
	var errMu sync.Mutex
	for w := 0; w < workers; w++ {
		start := n * w / workers
		end := n * (w + 1) / workers
		wg.Add(1)
		go func(w, start, end int) {
			defer wg.Done()
			buckets := make([][]int32, 16)
			pushLocal := func(d int, idx int32) error {
				if d < 0 || d > 65534 {
					return errors.New("four-piece DTM overflow")
				}
				for d >= len(buckets) {
					buckets = append(buckets, nil)
				}
				buckets[d] = append(buckets[d], idx)
				return nil
			}
			moveBuf := make([]chess.Move, 0, 64)
			var pos chess.Position
			for i := start; i < end; i++ {
				if ctx != nil && i&0xffff == 0 {
					select {
					case <-ctx.Done():
						errMu.Lock()
						initErr = ctx.Err()
						errMu.Unlock()
						return
					default:
					}
				}
				sk, wk, p1, p2, stm := decodeSlot(i)
				if !fourPositionFromSlotInto(&pos, m, sk, wk, p1, p2, stm) || !legalState(&pos) {
					wdl[i] = threeInvalid
					continue
				}
				moves := chess.GenerateLegalMovesInto(&pos, moveBuf)
				if len(moves) == 0 {
					if chess.InCheck(&pos) {
						wdl[i], dtm[i] = threeLoss, 0
						_ = pushLocal(0, int32(i))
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
						cw, cd, ok := fourCaptureResult(&pos, mv)
						if !ok {
							errMu.Lock()
							initErr = unsupportedMaterialError("capture in " + Material(m))
							errMu.Unlock()
							return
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
				if immediate {
					wdl[i] = threeWin
					dtm[i] = uint16(winMin)
					_ = pushLocal(winMin, int32(i))
					continue
				}
				if unknown == 0 {
					if draw != 0 {
						wdl[i], dtm[i] = threeDraw, dtmNone
					} else {
						wdl[i] = threeLoss
						dtm[i] = uint16(maxWin)
						_ = pushLocal(maxWin, int32(i))
					}
					continue
				}
				rem[i] = uint8(minInt(unknown, 255))
				if draw != 0 {
					hasDraw.set(i)
				}
			}
			local[w] = buckets
		}(w, start, end)
	}
	wg.Wait()
	if initErr != nil {
		return nil, initErr
	}
	var pos chess.Position
	moveBuf := make([]chess.Move, 0, 64)
	process := func(cur int, idx32 int32) {
		idx := int(idx32)
		if wdl[idx] != threeWin && wdl[idx] != threeLoss {
			return
		}
		sk, wk, p1, p2, stm := decodeSlot(idx)
		if !fourPositionFromSlotInto(&pos, m, sk, wk, p1, p2, stm) {
			return
		}
		repeat := seenWin.get(idx)
		forEachPredecessor(&pos, func(pred int) {
			if pred < 0 || pred >= n {
				return
			}
			// A child can be revisited with a shorter DTM. It still updates the
			// predecessor's DTM, but it must never decrement rem twice.
			if wdl[pred] == threeWin && wdl[idx] == threeLoss && cur+1 < int(dtm[pred]) {
				dtm[pred] = uint16(cur + 1)
				_ = push(cur+1, int32(pred))
				return
			}
			if wdl[pred] == threeLoss && wdl[idx] == threeWin && cur+1 < int(dtm[pred]) {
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
			if wdl[idx] == threeWin && !repeat {
				if rem[pred] > 0 {
					rem[pred]--
				}
				if rem[pred] == 0 {
					if hasDraw.get(pred) {
						wdl[pred], dtm[pred] = threeDraw, dtmNone
					} else {
						wdl[pred], dtm[pred] = outcomeFromChildren(&pos, wdl, dtm, moveBuf, func(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
							return fourCaptureResult(p, mv)
						})
						if wdl[pred] == threeWin || wdl[pred] == threeLoss {
							_ = push(int(dtm[pred]), int32(pred))
						}
					}
				}
			}
		})
		seenWin.set(idx)
	}
	// Distances are processed in global order but initial states remain in
	// per-worker bucket slices. This avoids a second full copy of the worklist.
	for cur := 0; ; cur++ {
		maxLen := len(buckets)
		for _, worker := range local {
			if len(worker) > maxLen {
				maxLen = len(worker)
			}
		}
		if cur >= maxLen {
			break
		}
		if cur < len(buckets) {
			for _, idx := range buckets[cur] {
				process(cur, idx)
			}
		}
		for _, worker := range local {
			if cur < len(worker) {
				for _, idx := range worker[cur] {
					process(cur, idx)
				}
			}
		}
	}
	for i := 0; i < n; i++ {
		if wdl[i] == threeUnknown {
			wdl[i], dtm[i] = threeDraw, dtmNone
		}
	}
	maxDTM := uint16(0)
	for i := 0; i < n; i++ {
		if (wdl[i] == threeWin || wdl[i] == threeLoss) && dtm[i] != dtmNone {
			if dtm[i] > maxDTM {
				maxDTM = dtm[i]
			}
		}
	}
	if maxDTM > 254 {
		return nil, errors.New("four-piece DTM exceeds compact byte range")
	}
	wdlPacked := packWDL(wdl)
	dtm8 := make([]byte, n)
	for i := range dtm8 {
		dtm8[i] = 0xff
		if dtm[i] != dtmNone {
			dtm8[i] = byte(dtm[i])
		}
	}
	t := &fourTable{material: m, spec: spec, wdlPacked: wdlPacked, dtm8: dtm8, maxDTM: maxDTM}
	if err := writeFourDisk(t); err != nil {
		return nil, err
	}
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
	return fourLookupCtx(nil, m, p)
}

func fourLookupCtx(ctx context.Context, m fourMaterial, p *chess.Position) (int8, uint16, bool) {
	t, err := buildFour(ctx, m)
	if err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "tb5: prerequisite %s failed: %v\n", m, err)
		return threeUnknown, dtmNone, false
	}
	w, d, ok := fourLookupTable(t, p)
	if !ok {
		_, _ = fmt.Fprintf(os.Stderr, "tb5: %s unresolved at %s\n", m, p.FEN())
	}
	return w, d, ok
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
	if !ok || idx < 0 || idx/4 >= len(t.wdlPacked) {
		return threeUnknown, dtmNone, false
	}
	code := (t.wdlPacked[idx/4] >> uint((idx%4)*2)) & 3
	var w int8
	switch code {
	case 0:
		w = threeLoss
	case 1:
		w = threeDraw
	case 2:
		w = threeWin
	default:
		return threeUnknown, dtmNone, false
	}
	d := uint16(dtmNone)
	if (w == threeWin || w == threeLoss) && idx < len(t.dtm8) && t.dtm8[idx] != 0xff {
		d = uint16(t.dtm8[idx])
	}
	return w, d, true
}

func clearFourCache() {
	fourMu.Lock()
	fourCache = map[fourMaterial]*fourTable{}
	fourMu.Unlock()
}
