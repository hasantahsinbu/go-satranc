package ai

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestBishopPairRequiresOppositeColours(t *testing.T) {
	same := mustPosition(t, "6k1/8/8/8/8/4B3/8/2B1K3 w - - 0 1")
	opposite := mustPosition(t, "6k1/8/8/8/8/5B2/8/2B1K3 w - - 0 1")
	sameMG, _ := pieceActivity(&same, chess.White, false)
	oppMG, _ := pieceActivity(&opposite, chess.White, false)
	if oppMG <= sameMG {
		t.Fatalf("same-colour bishops scored as a pair: same=%d opposite=%d", sameMG, oppMG)
	}
}

func TestPawnStructureFeatures(t *testing.T) {
	passed := mustPosition(t, "4k3/8/8/3P4/8/8/8/4K3 w - - 0 1")
	blocked := mustPosition(t, "4k3/3p4/8/3P4/8/8/8/4K3 w - - 0 1")
	pmg, _ := pawnStructure(&passed, chess.White)
	bmg, _ := pawnStructure(&blocked, chess.White)
	if pmg <= bmg {
		t.Fatalf("passed pawn not rewarded: passed=%d blocked=%d", pmg, bmg)
	}

	isolated := mustPosition(t, "4k3/8/8/8/P7/8/8/4K3 w - - 0 1")
	connected := mustPosition(t, "4k3/8/8/8/PP6/8/8/4K3 w - - 0 1")
	img, _ := pawnStructure(&isolated, chess.White)
	cmg, _ := pawnStructure(&connected, chess.White)
	if img >= cmg {
		t.Fatalf("isolated pawn not penalised: isolated=%d connected=%d", img, cmg)
	}

	doubled := mustPosition(t, "4k3/8/8/8/3P4/3P4/8/4K3 w - - 0 1")
	spread := mustPosition(t, "4k3/8/8/8/3P4/8/4P3/4K3 w - - 0 1")
	dmg, _ := pawnStructure(&doubled, chess.White)
	smg, _ := pawnStructure(&spread, chess.White)
	if dmg >= smg {
		t.Fatalf("doubled pawns not penalised: doubled=%d spread=%d", dmg, smg)
	}
}

func TestKingSafetyFeatures(t *testing.T) {
	shielded := mustPosition(t, "4k3/8/8/8/8/8/5PPP/4K3 w - - 0 1")
	naked := mustPosition(t, "4k3/8/8/8/8/8/8/4K3 w - - 0 1")
	smg, _ := kingSafety(&shielded, chess.White)
	nmg, _ := kingSafety(&naked, chess.White)
	if smg <= nmg {
		t.Fatalf("pawn shield not rewarded: shielded=%d naked=%d", smg, nmg)
	}
}

func TestPieceActivityFeatures(t *testing.T) {
	pair := mustPosition(t, "4k3/8/8/8/8/8/8/2B1B2K w - - 0 1")
	single := mustPosition(t, "4k3/8/8/8/8/8/8/2B4K w - - 0 1")
	pmg, _ := pieceActivity(&pair, chess.White, true)
	smg, _ := pieceActivity(&single, chess.White, true)
	if pmg <= smg {
		t.Fatalf("bishop pair not rewarded: pair=%d single=%d", pmg, smg)
	}

	open := mustPosition(t, "4k3/8/8/8/8/8/8/4R2K w - - 0 1")
	closed := mustPosition(t, "4k3/8/8/8/8/8/4P3/4R2K w - - 0 1")
	omg, _ := pieceActivity(&open, chess.White, true)
	cmg, _ := pieceActivity(&closed, chess.White, true)
	if omg <= cmg {
		t.Fatalf("rook on open file not rewarded: open=%d closed=%d", omg, cmg)
	}
}
