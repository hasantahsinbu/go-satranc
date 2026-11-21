package chess

// ThreeCheckResult reports the winner of a Three-Check game if a side has
// delivered the third check. The zero colour means the game continues.
func ThreeCheckResult(p *Position) Color {
	if !p.IsThreeCheck() {
		return 0
	}
	return p.ThreeCheckWinner()
}

// IsThreeCheckWin reports whether the position is a terminal Three-Check win.
func IsThreeCheckWin(p *Position) bool {
	return p.IsThreeCheck() && p.ThreeCheckWinner() != 0
}

// ChecksDelivered returns the number of checks p's side to move has delivered.
func ChecksDelivered(p *Position) int {
	return p.CheckCount(p.STM)
}
