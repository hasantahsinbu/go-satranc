package chess

import "math/rand"

var (
	zPiece   [2][7][128]uint64
	zSide    uint64
	zCastle  [64]uint64
	zEP      [8]uint64
	zVariant [3]uint64
	zChecks  [2][4]uint64
)

func init() {
	r := rand.New(rand.NewSource(0x5A7A4C))
	for c := 0; c < 2; c++ {
		for t := 1; t <= 6; t++ {
			for sq := 0; sq < 128; sq++ {
				zPiece[c][t][sq] = r.Uint64()
			}
		}
	}
	zSide = r.Uint64()
	for i := range zCastle {
		zCastle[i] = r.Uint64()
	}
	for i := range zEP {
		zEP[i] = r.Uint64()
	}
	for i := range zVariant {
		zVariant[i] = r.Uint64()
	}
	for c := range zChecks {
		for i := range zChecks[c] {
			zChecks[c][i] = r.Uint64()
		}
	}
}

// castleHashIndex maps castling rights plus Chess960 rook files into a bounded
// 6-bit index so the Zobrist table can cover all Fischer Random rights.
func castleHashIndex(p *Position) int {
	base := int(p.Castling) & 0x0f
	if !p.IsChess960() {
		return base
	}
	idx := base
	if p.RookFrom[0][0].valid() {
		idx |= fileOf(p.RookFrom[0][0]) << 4
	}
	if idx > 63 {
		idx = 63
	}
	return idx
}

// computeHash builds a Zobrist key from the whole position. Recomputing is
// simpler and less error-prone than incremental XOR, and the boards are tiny.
func computeHash(p *Position) uint64 {
	var h uint64
	for sq := Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == Empty {
			continue
		}
		h ^= zPiece[colorIndex(pieceColor(pc))][pieceType(pc)][sq]
	}
	if p.STM == Black {
		h ^= zSide
	}
	h ^= zCastle[castleHashIndex(p)]
	if p.EP.valid() {
		h ^= zEP[fileOf(p.EP)]
	}
	// Variant-specific keys keep Chess960 / Three-Check positions distinct
	// even when the board and castling mask coincide with a standard game.
	switch p.Variant {
	case string(VariantChess960):
		h ^= zVariant[1]
	case string(VariantThreeCheck):
		h ^= zVariant[2]
		wc := p.WhiteChecks
		bc := p.BlackChecks
		if wc > 3 {
			wc = 3
		}
		if bc > 3 {
			bc = 3
		}
		h ^= zChecks[0][wc] ^ zChecks[1][bc]
	}
	return h
}
