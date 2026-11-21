package chess

import "testing"

func TestChess960BackRankSPID(t *testing.T) {
	seen := map[[8]Piece]bool{}
	for id := 0; id < 960; id++ {
		back := Chess960BackRank(id)
		if seen[back] {
			t.Fatalf("duplicate back rank for SP-ID %d", id)
		}
		seen[back] = true
		kings, rooks, bishops := 0, 0, 0
		darkBishops, lightBishops := 0, 0
		for f, pc := range back {
			switch pieceType(pc) {
			case King:
				kings++
			case Rook:
				rooks++
			case Bishop:
				bishops++
				if f%2 == 0 {
					lightBishops++
				} else {
					darkBishops++
				}
			}
		}
		if kings != 1 || rooks != 2 || bishops != 2 || darkBishops != 1 || lightBishops != 1 {
			t.Fatalf("SP-ID %d invalid piece counts: k=%d r=%d b=%d dark=%d light=%d", id, kings, rooks, bishops, darkBishops, lightBishops)
		}
		if SPIDFromBackRank(back) != id {
			t.Fatalf("SP-ID round trip failed for %d -> %d", id, SPIDFromBackRank(back))
		}
	}
}

func TestChess960StartFENRoundTrip(t *testing.T) {
	p := Chess960StartPosition(0)
	fen := p.FEN()
	q, err := FromFEN(fen)
	if err != nil {
		t.Fatalf("round-trip FEN rejected: %v (%s)", err, fen)
	}
	if !q.IsChess960() {
		t.Fatal("parsed position not marked chess960")
	}
	if q.FEN() != fen {
		t.Fatalf("FEN mismatch:\n%s\n%s", fen, q.FEN())
	}
	if q.Hash != p.Hash {
		t.Fatalf("hash mismatch after FEN round trip: %x vs %x", p.Hash, q.Hash)
	}
}

func TestChess960Castling(t *testing.T) {
	p, err := FromFEN("4k3/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	moves := GenerateLegalMoves(&p)
	castles := 0
	for _, m := range moves {
		if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
			castles++
			u := MakeMove(&p, m)
			if m.Flags.Has(FlagCastleK) {
				if p.Board[squareAt(6, 0)] != WK || p.Board[squareAt(5, 0)] != WR {
					t.Fatalf("kingside castle placed pieces incorrectly")
				}
			} else {
				if p.Board[squareAt(2, 0)] != WK || p.Board[squareAt(3, 0)] != WR {
					t.Fatalf("queenside castle placed pieces incorrectly")
				}
			}
			UnmakeMove(&p, m, u)
			if p.FEN() != "4k3/8/8/8/8/8/8/R3K2R w HAha - 0 1" {
				t.Fatalf("unmake did not restore position: %s", p.FEN())
			}
		}
	}
	if castles == 0 {
		t.Fatal("expected castling moves")
	}
}
