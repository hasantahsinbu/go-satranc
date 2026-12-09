package tb5

import (
	"errors"
	"fmt"
	"strings"

	"go-satranc/internal/chess"
)

// Material is one of the five exact five-piece materials.
type Material string

const (
	KQvKP  Material = "KQvKP"
	KRvKP  Material = "KRvKP"
	KRPvKR Material = "KRPvKR"
	KBBvKN Material = "KBBvKN"
	KQPvKQ Material = "KQPvKQ"
)

// WDL is the exact result from the side to move.
type WDL int8

const (
	Loss    WDL = -1
	Draw    WDL = 0
	Win     WDL = 1
	Invalid WDL = 2
)

// Materials lists the supported materials in canonical order.
func Materials() []Material { return []Material{KQvKP, KRvKP, KRPvKR, KBBvKN, KQPvKQ} }

// IsMaterial reports whether name is a supported material.
func IsMaterial(name string) bool { return validMaterial(Material(strings.TrimSpace(name))) }

func validMaterial(m Material) bool {
	for _, x := range Materials() {
		if x == m {
			return true
		}
	}
	return false
}

// materialSpec describes the canonical strong-White piece layout.
type materialSpec struct {
	strongExtra []chess.Piece // in slot order
	weakExtra   []chess.Piece
	pawn        bool
	duplicate   bool
}

var materialSpecs = map[Material]materialSpec{
	KQvKP:  {strongExtra: []chess.Piece{chess.Queen}, weakExtra: []chess.Piece{chess.Pawn}, pawn: true},
	KRvKP:  {strongExtra: []chess.Piece{chess.Rook}, weakExtra: []chess.Piece{chess.Pawn}, pawn: true},
	KRPvKR: {strongExtra: []chess.Piece{chess.Rook, chess.Pawn}, weakExtra: []chess.Piece{chess.Rook}, pawn: true},
	KBBvKN: {strongExtra: []chess.Piece{chess.Bishop, chess.Bishop}, weakExtra: []chess.Piece{chess.Knight}, duplicate: true},
	KQPvKQ: {strongExtra: []chess.Piece{chess.Queen, chess.Pawn}, weakExtra: []chess.Piece{chess.Queen}, pawn: true},
}

// materialFor returns the canonical material and which colour is strong.
func materialFor(p *chess.Position) (Material, chess.Color, bool) {
	if p == nil {
		return "", 0, false
	}
	if p.Variant != "" && p.Variant != string(chess.VariantStandard) && p.Variant != string(chess.VariantChess960) {
		return "", 0, false
	}
	if p.Castling != 0 || p.EP.Valid() || p.IsCrazyhouse() || p.WhiteChecks != 0 || p.BlackChecks != 0 {
		return "", 0, false
	}
	for _, promoted := range p.Promoted {
		if promoted {
			return "", 0, false
		}
	}
	type count struct{ q, r, b, n, p int }
	var c [2]count
	total := 0
	kings := [2]int{}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty {
			continue
		}
		total++
		ci := 0
		if pc < 0 {
			ci = 1
		}
		switch chess.PieceType(pc) {
		case chess.King:
			kings[ci]++
		case chess.Queen:
			c[ci].q++
		case chess.Rook:
			c[ci].r++
		case chess.Bishop:
			c[ci].b++
		case chess.Knight:
			c[ci].n++
		case chess.Pawn:
			c[ci].p++
		default:
			return "", 0, false
		}
	}
	if total < 4 || total > 5 || kings[0] != 1 || kings[1] != 1 {
		return "", 0, false
	}
	for strong := 0; strong < 2; strong++ {
		weak := 1 - strong
		s, w := c[strong], c[weak]
		switch {
		case s.q == 1 && s.r == 0 && s.b == 0 && s.n == 0 && s.p == 0 &&
			w.q == 0 && w.r == 0 && w.b == 0 && w.n == 0 && w.p == 1:
			return KQvKP, chess.Color(1 - 2*strong), true
		case s.r == 1 && s.q == 0 && s.b == 0 && s.n == 0 && s.p == 0 &&
			w.q == 0 && w.r == 0 && w.b == 0 && w.n == 0 && w.p == 1:
			return KRvKP, chess.Color(1 - 2*strong), true
		case s.r == 1 && s.p == 1 && s.q == 0 && s.b == 0 && s.n == 0 &&
			w.r == 1 && w.q == 0 && w.b == 0 && w.n == 0 && w.p == 0:
			return KRPvKR, chess.Color(1 - 2*strong), true
		case s.b == 2 && s.q == 0 && s.r == 0 && s.n == 0 && s.p == 0 &&
			w.n == 1 && w.q == 0 && w.r == 0 && w.b == 0 && w.p == 0:
			return KBBvKN, chess.Color(1 - 2*strong), true
		case s.q == 1 && s.p == 1 && s.r == 0 && s.b == 0 && s.n == 0 &&
			w.q == 1 && w.r == 0 && w.b == 0 && w.n == 0 && w.p == 0:
			return KQPvKQ, chess.Color(1 - 2*strong), true
		}
	}
	return "", 0, false
}

// MaterialFor reports the canonical material of a five-piece position.
func MaterialFor(p *chess.Position) (Material, bool) {
	m, _, ok := materialFor(p)
	return m, ok
}

// canonicalSlots mirrors files until the strong king is on files a..d.
func canonicalSlots(sk, wk, p1, p2 int) (int, int, int, int, bool) {
	mirrored := false
	if sk%8 > 3 {
		sk, wk, p1, p2 = mirror64(sk), mirror64(wk), mirror64(p1), mirror64(p2)
		mirrored = true
	}
	return sk, wk, p1, p2, mirrored
}

func mirror64(sq int) int {
	f, r := sq%8, sq/8
	return r*8 + (7 - f)
}

func rotate180(sq int) int {
	f, r := sq%8, sq/8
	return (7-r)*8 + (7 - f)
}

// slotIndex is a bijection over the canonical four-square tuple and side bit.
func slotIndex(sk, wk, p1, p2, stm int) int {
	skIdx := (sk/8)*4 + sk%8
	return ((((skIdx*64+wk)*64+p1)*64+p2)*2 + stm)
}

func decodeSlot(idx int) (sk, wk, p1, p2, stm int) {
	stm = idx & 1
	idx >>= 1
	p2 = idx % 64
	idx /= 64
	p1 = idx % 64
	idx /= 64
	wk = idx % 64
	idx /= 64
	skIdx := idx % 32
	sk = (skIdx/4)*8 + skIdx%4
	return
}

// stateCount is the number of canonical slots per material; only the first two
// materials currently have a feasible state space on the target device.
func stateCount(m Material) uint64 {
	return uint64(32) * 64 * 64 * 64 * 2
}

func materialFromPos(p *chess.Position, strong chess.Color) (Material, bool) {
	m, sc, ok := materialFor(p)
	if !ok || sc != strong {
		return "", false
	}
	return m, true
}

// positionFromSlot builds the canonical strong-White board. It returns nil for
// structurally impossible slots.
func positionFromSlot(m Material, sk, wk, p1, p2, stm int) (*chess.Position, bool) {
	p := &chess.Position{}
	if !positionFromSlotInto(p, m, sk, wk, p1, p2, stm) {
		return nil, false
	}
	return p, true
}

// positionFromSlotInto reuses p for allocation-free generation loops. The
// Zobrist hash is intentionally not computed: retrograde legality and slot
// mapping never read it, and computing it for every slot dominated the build.
func positionFromSlotInto(p *chess.Position, m Material, sk, wk, p1, p2, stm int) bool {
	if sk == wk || sk == p1 || sk == p2 || wk == p1 || wk == p2 || p1 == p2 {
		return false
	}
	// Pawn slots must not be on the first or last rank.
	if m == KQvKP || m == KRvKP || m == KRPvKR || m == KQPvKQ {
		if p2/8 == 0 || p2/8 == 7 {
			return false
		}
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
	p.KingSq[0] = square64(sk)
	p.KingSq[1] = square64(wk)
	switch m {
	case KQvKP:
		p.Board[square64(p1)] = chess.WQ
		p.Board[square64(p2)] = chess.BP
	case KRvKP:
		p.Board[square64(p1)] = chess.WR
		p.Board[square64(p2)] = chess.BP
	case KRPvKR:
		// The weak rook uses the next slot; not representable in four slots.
		return false
	case KBBvKN:
		return false
	case KQPvKQ:
		return false
	default:
		return false
	}
	return true
}

// legalState applies the legality predicates shared by generation and probe.
func legalState(p *chess.Position) bool {
	if p == nil {
		return false
	}
	// Kings may not be adjacent.
	sk, wk := p.KingSq[0], p.KingSq[1]
	if !sk.Valid() || !wk.Valid() {
		return false
	}
	if abs(fileOf(sk)-fileOf(wk)) <= 1 && abs(rankOf(sk)-rankOf(wk)) <= 1 {
		return false
	}
	// Pawns cannot stand on the first or last rank.
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty {
			continue
		}
		if chess.PieceType(pc) == chess.Pawn && (rankOf(sq) == 0 || rankOf(sq) == 7) {
			return false
		}
	}
	// The side that just moved may not be in check.
	sideNotToMove := p.STM.Opponent()
	king := p.KingSq[0]
	if sideNotToMove == chess.Black {
		king = p.KingSq[1]
	}
	if chess.IsSquareAttacked(p, king, sideNotToMove.Opponent()) {
		return false
	}
	return true
}

var errStateSpace = errors.New("five-piece state space exceeds the configured memory budget")

func materialLabel(m Material) string { return string(m) }

func unsupportedMaterialError(m Material) error {
	return fmt.Errorf("material %s: capture transitions require an exact four-piece sub-table that is not implemented in this build", m)
}
