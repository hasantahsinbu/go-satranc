package ai

import (
	"fmt"

	"go-satranc/internal/chess"
)

// EndgameDrill is a short, self-contained endgame exercise. Goal selects the
// variant-aware rule that decides success: "mate", "promote", "reachCenter",
// "explode" or "thirdCheck".
type EndgameDrill struct {
	ID       string   `json:"id"`
	Variant  string   `json:"variant"`
	Theme    string   `json:"theme"`
	FEN      string   `json:"fen"`
	Goal     string   `json:"goal"`
	Hint     string   `json:"hint"`
	Rating   int      `json:"rating"`
	Solution []string `json:"solution"`
	States   []string `json:"states"`
}

func makeEndgameDrill(id, variant, theme, fen, goal, hint string, rating int, solution ...string) EndgameDrill {
	d := EndgameDrill{ID: id, Variant: variant, Theme: theme, FEN: fen,
		Goal: goal, Hint: hint, Rating: rating, Solution: solution, States: []string{fen}}
	pos, err := chess.FromFEN(fen)
	if err == nil {
		for _, uci := range solution {
			mv, ok := puzzleMove(&pos, uci)
			if !ok {
				break
			}
			chess.MakeMove(&pos, mv)
			d.States = append(d.States, pos.FEN())
		}
	}
	return d
}

var EndgameDrills = []EndgameDrill{
	makeEndgameDrill("std-mate", "standard", "backRankMate",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", "mate", "Ra8 delivers back-rank mate", 800, "a1a8"),
	makeEndgameDrill("std-promo", "standard", "promotion",
		"4k3/P7/8/8/8/8/8/4K3 w - - 0 1", "promote", "Promote the passed pawn to a queen", 700, "a7a8q"),
	makeEndgameDrill("koth-center", "koth", "kingMarch",
		"4k3/8/8/8/8/3K4/8/8 w - - 0 1 +koth", "reachCenter", "Walk the king onto a centre square", 600, "d3d4"),
	makeEndgameDrill("atomic-explode", "atomic", "explosion",
		"k7/1p6/3N4/8/8/8/8/4K3 w - - 0 1 +atomic", "explode", "Capture beside the enemy king", 900, "d6b7"),
	makeEndgameDrill("three-check", "threecheck", "thirdCheck",
		"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 2 +2+0", "thirdCheck", "Deliver the third check", 850, "a1a8"),
}

func EndgameDrillByID(id string) (EndgameDrill, bool) {
	for _, d := range EndgameDrills {
		if d.ID == id {
			return d, true
		}
	}
	return EndgameDrill{}, false
}

// VerifyEndgameDrill replays the solution and applies the goal rule for the
// drill's variant. A standard draw rule must never decide a variant drill.
func VerifyEndgameDrill(d EndgameDrill) error {
	if len(d.Solution) == 0 {
		return fmt.Errorf("%s: empty solution", d.ID)
	}
	pos, err := chess.FromFEN(d.FEN)
	if err != nil {
		return err
	}
	if chess.NormalizeVariant(pos.Variant) != chess.NormalizeVariant(d.Variant) {
		return fmt.Errorf("%s: FEN variant %q does not match %q", d.ID, pos.Variant, d.Variant)
	}
	mover := pos.STM
	for i, uci := range d.Solution {
		mv, ok := puzzleMove(&pos, uci)
		if !ok {
			return fmt.Errorf("%s: illegal solution move %d (%s)", d.ID, i, uci)
		}
		chess.MakeMove(&pos, mv)
	}
	switch d.Goal {
	case "mate":
		if !chess.InCheck(&pos) || !pos.NoLegalMoves() {
			return fmt.Errorf("%s: solution is not checkmate", d.ID)
		}
	case "promote":
		to := chess.ParseSquare(d.Solution[len(d.Solution)-1][2:4])
		want := chess.BQ
		if mover == chess.White {
			want = chess.WQ
		}
		if !to.Valid() || pos.Board[to] != want {
			return fmt.Errorf("%s: promotion piece missing", d.ID)
		}
	case "reachCenter":
		if chess.VariantWinner(&pos) != mover || !chess.InsufficientMaterial(&pos) {
			return fmt.Errorf("%s: KOTH centre win not reached", d.ID)
		}
	case "explode":
		if chess.VariantWinner(&pos) != mover {
			return fmt.Errorf("%s: explosion win not reached", d.ID)
		}
	case "thirdCheck":
		if pos.ThreeCheckWinner() != mover || pos.CheckCount(mover) < chess.ThreeCheckLimit {
			return fmt.Errorf("%s: third check not reached", d.ID)
		}
	default:
		return fmt.Errorf("%s: unknown goal %q", d.ID, d.Goal)
	}
	return nil
}
