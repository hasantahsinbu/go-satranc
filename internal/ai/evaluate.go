package ai

import "go-satranc/internal/chess"

// Piece-square tables use a1=0 indexing (index 8..15 is rank 2). Separate
// middlegame/endgame king tables drive the tapered evaluation below.
var (
	pawnMG = [64]int{
		0, 0, 0, 0, 0, 0, 0, 0,
		50, 50, 50, 50, 50, 50, 50, 50,
		10, 10, 20, 30, 30, 20, 10, 10,
		5, 5, 10, 25, 25, 10, 5, 5,
		0, 0, 0, 20, 20, 0, 0, 0,
		5, -5, -10, 0, 0, -10, -5, 5,
		5, 10, 10, -20, -20, 10, 10, 5,
		0, 0, 0, 0, 0, 0, 0, 0,
	}
	knightMG = [64]int{
		-50, -40, -30, -30, -30, -30, -40, -50,
		-40, -20, 0, 0, 0, 0, -20, -40,
		-30, 0, 10, 15, 15, 10, 0, -30,
		-30, 5, 15, 20, 20, 15, 5, -30,
		-30, 0, 15, 20, 20, 15, 0, -30,
		-30, 5, 10, 15, 15, 10, 5, -30,
		-40, -20, 0, 5, 5, 0, -20, -40,
		-50, -40, -30, -30, -30, -30, -40, -50,
	}
	bishopMG = [64]int{
		-20, -10, -10, -10, -10, -10, -10, -20,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-10, 0, 5, 10, 10, 5, 0, -10,
		-10, 5, 5, 10, 10, 5, 5, -10,
		-10, 0, 10, 10, 10, 10, 0, -10,
		-10, 10, 10, 10, 10, 10, 10, -10,
		-10, 5, 0, 0, 0, 0, 5, -10,
		-20, -10, -10, -10, -10, -10, -10, -20,
	}
	rookMG = [64]int{
		0, 0, 0, 0, 0, 0, 0, 0,
		5, 10, 10, 10, 10, 10, 10, 5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		0, 0, 0, 5, 5, 0, 0, 0,
	}
	queenMG = [64]int{
		-20, -10, -10, -5, -5, -10, -10, -20,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-10, 0, 5, 5, 5, 5, 0, -10,
		-5, 0, 5, 5, 5, 5, 0, -5,
		0, 0, 5, 5, 5, 5, 0, -5,
		-10, 5, 5, 5, 5, 5, 0, -10,
		-10, 0, 5, 0, 0, 0, 0, -10,
		-20, -10, -10, -5, -5, -10, -10, -20,
	}
	// The middlegame king table rewards staying castled; the endgame table
	// pulls the king toward the centre. The taper interpolates between them.
	kingMG = [64]int{
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-20, -30, -30, -40, -40, -30, -30, -20,
		-10, -20, -20, -20, -20, -20, -20, -10,
		20, 20, 0, 0, 0, 0, 20, 20,
		20, 30, 10, 0, 0, 10, 30, 20,
	}
	kingEG = [64]int{
		-50, -40, -30, -20, -20, -30, -40, -50,
		-30, -20, -10, 0, 0, -10, -20, -30,
		-30, -10, 20, 30, 30, 20, -10, -30,
		-30, -10, 30, 40, 40, 30, -10, -30,
		-30, -10, 30, 40, 40, 30, -10, -30,
		-30, -10, 20, 30, 40, 20, -10, -30,
		-30, -30, 0, 0, 0, 0, -30, -30,
		-50, -30, -30, -30, -30, -30, -30, -50,
	}
)

var phaseInc = [7]int{0, 0, 1, 1, 2, 4, 0}

// Passed-pawn bonuses grow sharply as the pawn advances and are much more
// valuable once pieces have come off the board.
var (
	passedMG = [8]int{0, 0, 6, 14, 28, 50, 85, 0}
	passedEG = [8]int{0, 5, 14, 32, 65, 115, 190, 0}
)

func pieceValue(pc chess.Piece) int {
	switch pc {
	case chess.WP, chess.BP:
		return 100
	case chess.WN, chess.BN:
		return 320
	case chess.WB, chess.BB:
		return 330
	case chess.WR, chess.BR:
		return 500
	case chess.WQ, chess.BQ:
		return 900
	default:
		return 20000
	}
}

func pstIndex(sq chess.Square, color chess.Color) int {
	file, rank := sq&7, sq>>4
	idx := int(rank)*8 + int(file)
	if color == chess.Black {
		idx ^= 56
	}
	return idx
}

func tableFor(pc chess.Piece, idx int, endgame bool) int {
	switch pc {
	case chess.WP, chess.BP:
		return pawnMG[idx]
	case chess.WN, chess.BN:
		return knightMG[idx]
	case chess.WB, chess.BB:
		return bishopMG[idx]
	case chess.WR, chess.BR:
		return rookMG[idx]
	case chess.WQ, chess.BQ:
		return queenMG[idx]
	case chess.WK, chess.BK:
		if endgame {
			return kingEG[idx]
		}
		return kingMG[idx]
	}
	return 0
}

// Local helpers for the 0x88 board. The chess package keeps these unexported,
// so the evaluation layer uses its own tiny conversion functions.
func validSq(s chess.Square) bool { return s >= 0 && int(s)&0x88 == 0 }
func square(file, rank int) chess.Square {
	return chess.Square(rank*16 + file)
}
func fileOf(s chess.Square) int { return int(s) & 7 }
func rankOf(s chess.Square) int { return int(s) >> 4 }
func colorIndex(c chess.Color) int {
	if c == chess.White {
		return 0
	}
	return 1
}
func pieceColorOf(pc chess.Piece) chess.Color {
	if pc > 0 {
		return chess.White
	}
	return chess.Black
}
func pieceTypeOf(pc chess.Piece) chess.Piece {
	if pc < 0 {
		return -pc
	}
	return pc
}
func coloredPiece(c chess.Color, t chess.Piece) chess.Piece {
	if c == chess.White {
		return t
	}
	return -t
}

var knightJumps = [8]chess.Square{33, 31, 18, 14, -14, -18, -31, -33}
var kingSteps = [8]chess.Square{17, 16, 15, 1, -1, -15, -16, -17}
var bishopDirs = [4]chess.Square{17, 15, -15, -17}
var rookDirs = [4]chess.Square{16, -16, 1, -1}

// pawnStructure scores passed, isolated and doubled pawns for one colour.
func pawnStructure(p *chess.Position, c chess.Color) (mg, eg int) {
	us := coloredPiece(c, chess.Pawn)
	them := coloredPiece(c.Opponent(), chess.Pawn)
	step := 1
	if c == chess.Black {
		step = -1
	}
	var files [8]int
	var pawnSquares [64]chess.Square
	pawnCount := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if !validSq(sq) || p.Board[sq] != us {
			continue
		}
		files[fileOf(sq)]++
		if pawnCount < len(pawnSquares) {
			pawnSquares[pawnCount] = sq
			pawnCount++
		}
	}
	for _, count := range files {
		if count > 1 {
			mg -= (count - 1) * 16
			eg -= (count - 1) * 26
		}
	}
	for pi := 0; pi < pawnCount; pi++ {
		sq := pawnSquares[pi]
		f, r := fileOf(sq), rankOf(sq)
		if (f == 0 || files[f-1] == 0) && (f == 7 || files[f+1] == 0) {
			mg -= 18
			eg -= 22
		}
		passed := true
		for df := -1; df <= 1 && passed; df++ {
			ff := f + df
			if ff < 0 || ff > 7 {
				continue
			}
			for rr := r + step; rr >= 0 && rr < 8; rr += step {
				if p.Board[square(ff, rr)] == them {
					passed = false
					break
				}
			}
		}
		if passed {
			relative := r
			if c == chess.Black {
				relative = 7 - r
			}
			if relative < 0 {
				relative = 0
			} else if relative > 7 {
				relative = 7
			}
			mg += passedMG[relative]
			eg += passedEG[relative]
		}
	}
	return mg, eg
}

// kingSafety rewards a pawn shield in front of a castled king and penalises
// open files beside it, especially when an enemy rook or queen can use them.
func kingSafety(p *chess.Position, c chess.Color) (mg, eg int) {
	king := p.KingSq[colorIndex(c)]
	if !validSq(king) {
		return 0, 0
	}
	kf, kr := fileOf(king), rankOf(king)
	home := 0
	step := 1
	if c == chess.Black {
		home, step = 7, -1
	}
	if kr != home {
		return 0, 0
	}
	shield := coloredPiece(c, chess.Pawn)
	enemyRook := coloredPiece(c.Opponent(), chess.Rook)
	enemyQueen := coloredPiece(c.Opponent(), chess.Queen)
	for df := -1; df <= 1; df++ {
		f := kf + df
		if f < 0 || f > 7 {
			continue
		}
		for distance := 1; distance <= 2; distance++ {
			r := kr + step*distance
			if r < 0 || r > 7 {
				continue
			}
			if p.Board[square(f, r)] == shield {
				mg += 12
				eg += 3
			}
		}
		friendlyPawn, enemyHeavy := false, false
		for r := 0; r < 8; r++ {
			pc := p.Board[square(f, r)]
			if pc == shield {
				friendlyPawn = true
			}
			if pc == enemyRook || pc == enemyQueen {
				enemyHeavy = true
			}
		}
		if !friendlyPawn {
			mg -= 18
			if enemyHeavy {
				mg -= 20
			}
		}
	}
	return mg, eg
}

func mobilityCount(p *chess.Position, from chess.Square, t chess.Piece, c chess.Color) int {
	count := 0
	free := func(to chess.Square) bool {
		if !validSq(to) {
			return false
		}
		target := p.Board[to]
		return target == chess.Empty || pieceColorOf(target) != c
	}
	if t == chess.Knight {
		for _, off := range knightJumps {
			if free(from + off) {
				count++
			}
		}
		return count
	}
	var dirs []chess.Square
	switch t {
	case chess.Bishop:
		dirs = bishopDirs[:]
	case chess.Rook:
		dirs = rookDirs[:]
	case chess.Queen:
		dirs = queenDirs[:]
	}
	for _, d := range dirs {
		to := from + d
		for validSq(to) {
			if p.Board[to] == chess.Empty {
				count++
				to += d
				continue
			}
			if free(to) {
				count++
			}
			break
		}
	}
	return count
}

// countAttacks counts how many pieces of colour c attack target. It is used
// for a cheap centre-control term.
func countAttacks(p *chess.Position, target chess.Square, c chess.Color) int {
	count := 0
	for _, off := range knightJumps {
		sq := target + off
		if validSq(sq) && p.Board[sq] == coloredPiece(c, chess.Knight) {
			count++
		}
	}
	for _, off := range kingSteps {
		sq := target + off
		if validSq(sq) && p.Board[sq] == coloredPiece(c, chess.King) {
			count++
		}
	}
	pawnFrom := target - 17
	if c == chess.Black {
		pawnFrom = target + 17
	}
	if validSq(pawnFrom) && p.Board[pawnFrom] == coloredPiece(c, chess.Pawn) {
		count++
	}
	pawnFrom = target - 15
	if c == chess.Black {
		pawnFrom = target + 15
	}
	if validSq(pawnFrom) && p.Board[pawnFrom] == coloredPiece(c, chess.Pawn) {
		count++
	}
	rook, queen := coloredPiece(c, chess.Rook), coloredPiece(c, chess.Queen)
	for _, d := range rookDirs {
		for to := target + d; validSq(to); to += d {
			pc := p.Board[to]
			if pc == chess.Empty {
				continue
			}
			if pc == rook || pc == queen {
				count++
			}
			break
		}
	}
	bishop := coloredPiece(c, chess.Bishop)
	for _, d := range bishopDirs {
		for to := target + d; validSq(to); to += d {
			pc := p.Board[to]
			if pc == chess.Empty {
				continue
			}
			if pc == bishop || pc == queen {
				count++
			}
			break
		}
	}
	return count
}

// pieceActivity scores bishop pairs, rooks on open/semi-open files and the
// seventh rank, central occupation, mobility and central control.
func pieceActivity(p *chess.Position, c chess.Color, full bool) (mg, eg int) {
	bishops := 0
	var bishopColours [2]bool
	usPawn := coloredPiece(c, chess.Pawn)
	themPawn := coloredPiece(c.Opponent(), chess.Pawn)
	seventh := 6
	if c == chess.Black {
		seventh = 1
	}
	for sq := chess.Square(0); sq < 128; sq++ {
		if !validSq(sq) {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || pieceColorOf(pc) != c {
			continue
		}
		t := pieceTypeOf(pc)
		f, r := fileOf(sq), rankOf(sq)
		switch t {
		case chess.Bishop:
			bishops++
			bishopColours[(int(f)+int(r))%2] = true
		case chess.Rook:
			friendly, enemy := false, false
			for rank := 0; rank < 8; rank++ {
				other := p.Board[square(f, rank)]
				if other == usPawn {
					friendly = true
				}
				if other == themPawn {
					enemy = true
				}
			}
			if !friendly {
				if enemy {
					mg += 10
					eg += 12
				} else {
					mg += 20
					eg += 24
				}
			}
			if r == seventh {
				mg += 25
				eg += 35
			}
		}
		if f >= 3 && f <= 4 && r >= 3 && r <= 4 {
			mg += 12
			eg += 8
		}
		if full {
			switch t {
			case chess.Knight, chess.Bishop, chess.Rook, chess.Queen:
				m := mobilityCount(p, sq, t, c)
				switch t {
				case chess.Knight:
					mg += 4 * m
					eg += 4 * m
				case chess.Bishop:
					mg += 4 * m
					eg += 5 * m
				case chess.Rook:
					mg += 2 * m
					eg += 3 * m
				case chess.Queen:
					mg += m
					eg += 2 * m
				}
			}
		}
	}
	if bishops >= 2 && bishopColours[0] && bishopColours[1] {
		mg += 30
		eg += 45
	}
	if !full {
		return mg, eg
	}
	for ci := 0; ci < len(centreSquares); ci++ {
		centre := centreSquares[ci]
		control := countAttacks(p, centre, c)
		if control > 4 {
			control = 4
		}
		mg += 4 * control
		eg += 5 * control
	}
	return mg, eg
}

// Evaluate returns a tapered score in centipawns from the side-to-move's
// perspective. Material, piece-square tables, pawn structure, king safety and
// piece activity are all interpolated across the game phase.
func Evaluate(p *chess.Position) int { return evaluate(p, true) }

// evaluateFast skips mobility and centre-control ray scans. It is used at the
// high-volume quiescence leaves where a cheap, positionally consistent score
// is sufficient and speed matters more.
func evaluateFast(p *chess.Position) int { return evaluate(p, false) }

func evaluate(p *chess.Position, full bool) int {
	mg, eg, phase := 0, 0, 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if !validSq(sq) {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty {
			continue
		}
		color := pieceColorOf(pc)
		abs := pieceTypeOf(pc)
		idx := pstIndex(sq, color)
		v := pieceValue(pc) + tableFor(abs, idx, false)
		ve := pieceValue(pc) + tableFor(abs, idx, true)
		if color == chess.White {
			mg += v
			eg += ve
		} else {
			mg -= v
			eg -= ve
		}
		phase += phaseInc[abs]
	}
	for ci := 0; ci < 2; ci++ {
		c := chess.White
		if ci == 1 {
			c = chess.Black
		}
		sign := 1
		if c == chess.Black {
			sign = -1
		}
		pMg, pEg := pawnStructure(p, c)
		kMg, kEg := kingSafety(p, c)
		aMg, aEg := pieceActivity(p, c, full)
		mg += sign * pMg
		eg += sign * pEg
		mg += sign * kMg
		eg += sign * kEg
		mg += sign * aMg
		eg += sign * aEg
	}
	if phase > 24 {
		phase = 24
	}
	if p.IsCrazyhouse() {
		white, black := 0, 0
		for ti := 0; ti < len(pocketPieces); ti++ {
			t := pocketPieces[ti]
			v := pieceValue(t)
			white += int(p.Pockets[0][t]) * v
			black += int(p.Pockets[1][t]) * v
		}
		// A piece in hand is slightly less valuable than one already placed,
		// but it is never free: pockets change material balance permanently.
		pocket := (white - black) * 9 / 10
		mg += pocket
		eg += pocket
	}
	score := (mg*phase + eg*(24-phase)) / 24
	if p.STM == chess.Black {
		score = -score
	}
	return score
}

// kothKingCenterBonus rewards kings close to the four central squares.
func kothKingCenterBonus(p *chess.Position) int {
	const centerFile, centerRank = 3.5, 3.5
	bonus := 0
	for _, c := range []chess.Color{chess.White, chess.Black} {
		sq := p.KingSq[colorIndex(c)]
		if !sq.Valid() {
			continue
		}
		df := float64(fileOf(sq)) - centerFile
		dr := float64(rankOf(sq)) - centerRank
		dist := df*df + dr*dr
		v := int(140 - dist*14)
		if v < 0 {
			v = 0
		}
		if c == chess.White {
			bonus += v
		} else {
			bonus -= v
		}
	}
	return bonus
}

// atomicEvalBonus favours the side with more (and safer) pieces. In Atomic,
// losing material is usually far worse than in standard chess because each
// capture removes additional nearby pieces.
func atomicEvalBonus(p *chess.Position) int {
	white, black := 0, 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == chess.Empty {
			continue
		}
		v := pieceValue(pieceTypeOf(p.Board[sq]))
		if p.Board[sq] > 0 {
			white += v
		} else {
			black += v
		}
	}
	return (white - black) / 4
}

var queenDirs = [8]chess.Square{16, -16, 1, -1, 17, 15, -15, -17}
var centreSquares = [4]chess.Square{square(3, 3), square(4, 3), square(3, 4), square(4, 4)}
var pocketPieces = [5]chess.Piece{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen}

const threeCheckCheckBonus = 60

// maxThreeCheckScanMoves bounds the number of legal moves examined for the
// "checking potential" term at a Three-Check leaf.
const maxThreeCheckScanMoves = 8

// moveGivesCheckFast tests a checking move with one make/unmake and an
// attack query on the opponent king, avoiding a second legal-move generation.
func moveGivesCheckFast(p *chess.Position, m chess.Move) bool {
	u := chess.MakeMove(p, m)
	king := p.KingSq[colorIndex(p.STM)]
	check := king.Valid() && chess.IsSquareAttacked(p, king, p.STM.Opponent())
	chess.UnmakeMove(p, m, u)
	return check
}

// personaEvaluationAdjustment is White-relative until the final sign flip.
// All terms reuse the same bounded structure/activity/attack scans as the base
// evaluator; no persona can introduce an unbounded search or a global weight.
func personaEvaluationAdjustment(p *chess.Position, cfg Profile) int {
	w := cfg.Weights
	if w.ActivityBonus == 0 && w.StructureBonus == 0 && w.SpaceBonus == 0 && w.KingPressureBonus == 0 {
		return 0
	}
	whiteAdjustment := 0
	for _, c := range []chess.Color{chess.White, chess.Black} {
		sign := 1
		if c == chess.Black {
			sign = -1
		}
		pMg, pEg := pawnStructure(p, c)
		aMg, aEg := pieceActivity(p, c, true)
		structure := (pMg*3 + pEg) / 4
		activity := (aMg*3 + aEg) / 4
		space := 0
		for _, centre := range []chess.Square{square(3, 3), square(4, 3), square(3, 4), square(4, 4)} {
			space += min(4, countAttacks(p, centre, c)) * 4
		}
		pressure := 0
		enemyKing := p.KingSq[colorIndex(c.Opponent())]
		if validSq(enemyKing) {
			pressure = min(12, countAttacks(p, enemyKing, c)) * 6
			for _, step := range kingSteps {
				if validSq(enemyKing + step) {
					pressure += min(6, countAttacks(p, enemyKing+step, c)) * 2
				}
			}
		}
		whiteAdjustment += sign * (structure*w.StructureBonus + activity*w.ActivityBonus +
			space*w.SpaceBonus + pressure*w.KingPressureBonus) / 100
	}
	if p.STM == chess.Black {
		return -whiteAdjustment
	}
	return whiteAdjustment
}

// antichessPieceValue values pieces for material shedding. A king is a
// capturable piece here, not a royal worth the usual pseudo-infinite score.
func antichessPieceValue(pc chess.Piece) int {
	switch pieceTypeOf(pc) {
	case chess.Pawn:
		return 100
	case chess.Knight:
		return 300
	case chess.Bishop:
		return 320
	case chess.Rook:
		return 500
	case chess.Queen:
		return 900
	case chess.King:
		return 1000
	}
	return 0
}

// antichessEval scores from the side-to-move perspective. In Antichess your
// own material is a liability and the opponent's material is the objective,
// so the main term is (opponentMaterial - ownMaterial). A small mobility term
// rewards forcing positions without deliberately steering into a stalemate
// loss; the terminal no-move win is scored by the search, not here.
func antichessEval(p *chess.Position) int {
	var material [2]int
	var pieces [2]int
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == chess.Empty {
			continue
		}
		pc := p.Board[sq]
		ci := colorIndex(pieceColorOf(pc))
		material[ci] += antichessPieceValue(pc)
		pieces[ci]++
	}
	own, opp := colorIndex(p.STM), colorIndex(p.STM.Opponent())
	score := (material[opp] - material[own]) * 8 / 5
	// Mobility is a cautious secondary signal: having very few legal moves is
	// often good (it forces the opponent), but it must never dominate material.
	moves := len(chess.GenerateLegalMoves(p))
	if moves == 0 {
		score += 15000
	} else if moves < 8 {
		score += (8 - moves) * 4
	}
	if pieces[own] == 1 && pieces[opp] > 1 {
		// With a single piece left, every loss is terminal; do not chase a
		// pseudo-win by voluntarily reducing material.
		score -= 200
	}
	if score > 19000 {
		score = 19000
	} else if score < -19000 {
		score = -19000
	}
	return score
}

// evaluateForSearch is the leaf evaluation used by the search. It folds in
// variant-specific terms so profiles and callers share the same scoring.
func evaluateForSearch(p *chess.Position, cfg Profile) int {
	if p.IsAntichess() {
		return antichessEval(p)
	}
	if p.IsThreeCheck() {
		score := evaluateWithVariant(p, true, string(chess.VariantThreeCheck))
		if cfg.Weights.TempoBonus != 0 {
			score += cfg.Weights.TempoBonus
		}
		return score + personaEvaluationAdjustment(p, cfg)
	}
	score := evaluate(p, true)
	if p.IsKOTH() {
		bonus := kothKingCenterBonus(p)
		if p.STM == chess.Black {
			bonus = -bonus
		}
		score += bonus
	}
	if p.IsAtomic() {
		bonus := atomicEvalBonus(p)
		if p.STM == chess.Black {
			bonus = -bonus
		}
		score += bonus
	}
	if cfg.Weights.TempoBonus != 0 {
		score += cfg.Weights.TempoBonus
	}
	return score + personaEvaluationAdjustment(p, cfg)
}

// evaluateWithVariant applies variant-specific scoring on top of the standard
// tapered evaluation. In Three-Check, delivering checks is progress toward the
// win condition, so positions with more checking moves are rewarded for the
// side to move.
func evaluateWithVariant(p *chess.Position, full bool, variant string) int {
	score := evaluate(p, full)
	if variant != "threecheck" || !full {
		return score
	}
	// evaluate returns a side-to-move score, so both terms below are added
	// from the mover's perspective without a colour flip.
	own, opp := p.CheckCount(p.STM), p.CheckCount(p.STM.Opponent())
	score += (own*own - opp*opp) * threeCheckCheckBonus
	// The old implementation called givesCheck (which regenerates legal moves
	// and make/unmakes every candidate) for every legal move at every q-leaf.
	// Cap the scan and use a direct king-attack test so leaf cost is bounded.
	checks, scanned := 0, 0
	for _, m := range chess.GenerateLegalMoves(p) {
		if scanned >= maxThreeCheckScanMoves {
			break
		}
		scanned++
		if moveGivesCheckFast(p, m) {
			checks++
		}
	}
	if checks > 0 {
		score += checks * threeCheckCheckBonus / 4
	}
	return score
}
