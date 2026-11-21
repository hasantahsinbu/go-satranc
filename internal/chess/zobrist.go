package chess

import "math/rand"

var (
	zPiece  [2][7][128]uint64
	zSide   uint64
	zCastle [16]uint64
	zEP     [8]uint64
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
	h ^= zCastle[p.Castling]
	if p.EP.valid() {
		h ^= zEP[fileOf(p.EP)]
	}
	return h
}
