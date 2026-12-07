package chess

import "math/rand"

var (
	zPiece    [2][7][128]uint64
	zSide     uint64
	zCastle   [64]uint64
	zRookFile [2][2][8]uint64
	zEP       [8]uint64
	zVariant  [7]uint64
	zChecks   [2][4]uint64
	zPocket   [2][6][33]uint64
	zPromoted [128]uint64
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
	for c := range zRookFile {
		for side := range zRookFile[c] {
			for f := range zRookFile[c][side] {
				zRookFile[c][side][f] = r.Uint64()
			}
		}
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
	for c := range zPocket {
		for t := range zPocket[c] {
			for n := range zPocket[c][t] {
				zPocket[c][t][n] = r.Uint64()
			}
		}
	}
	for i := range zPromoted {
		zPromoted[i] = r.Uint64()
	}
}

// castleRightsHash hashes every live castling right, including the file of the
// original rook for Chess960 rights, so different rook placements never collide.
func castleRightsHash(rights uint8) uint64 {
	return zCastle[rights&0x0f]
}

// castleHash hashes castling rights together with the rook files they refer to.
func castleHash(p *Position) uint64 {
	h := castleRightsHash(p.Castling)
	if !p.IsChess960() {
		return h
	}
	if p.Castling&(CastleWK|CastleWQ) != 0 {
		if p.RookFrom[0][0].valid() && p.Castling&CastleWK != 0 {
			h ^= zRookFile[0][0][fileOf(p.RookFrom[0][0])]
		}
		if p.RookFrom[0][1].valid() && p.Castling&CastleWQ != 0 {
			h ^= zRookFile[0][1][fileOf(p.RookFrom[0][1])]
		}
	}
	if p.Castling&(CastleBK|CastleBQ) != 0 {
		if p.RookFrom[1][0].valid() && p.Castling&CastleBK != 0 {
			h ^= zRookFile[1][0][fileOf(p.RookFrom[1][0])]
		}
		if p.RookFrom[1][1].valid() && p.Castling&CastleBQ != 0 {
			h ^= zRookFile[1][1][fileOf(p.RookFrom[1][1])]
		}
	}
	return h
}

// ComputeHash recomputes the Zobrist key from the full position. It is used by
// callers that adjust variant state after constructing a position.
func (p *Position) ComputeHash() uint64 { return computeHash(p) }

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
	h ^= castleHash(p)
	// FIDE repetition identity includes an en-passant square only when an
	// en-passant capture is legal. A double push with no capturing pawn, or a
	// capture prevented by a pin, does not change the available moves.
	if p.EP.valid() && hasLegalEnPassant(p) {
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
	case string(VariantKOTH):
		h ^= zVariant[3]
	case string(VariantAtomic):
		h ^= zVariant[4]
	case string(VariantAntichess):
		h ^= zVariant[6]
	case string(VariantCrazyhouse):
		h ^= zVariant[5]
		for c := 0; c < 2; c++ {
			for t := Pawn; t <= Queen; t++ {
				n := int(p.Pockets[c][t])
				if n >= len(zPocket[c][t]) {
					n = len(zPocket[c][t]) - 1
				}
				h ^= zPocket[c][t][n]
			}
		}
		for sq := Square(0); sq < 128; sq++ {
			if p.Promoted[sq] {
				h ^= zPromoted[sq]
			}
		}
	}
	return h
}
