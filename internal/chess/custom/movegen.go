package custom

// Undo captures every mutation made by MakeMove so UnmakeMove can restore the
// exact pre-move position.
type Undo struct {
	Captured     Piece
	CapturedSq   Square
	PrevEP       Square
	PrevCastling uint8
	PrevHalfmove int
	PrevFullmove int
	PrevHash     uint64
	PrevWhiteChk int
	PrevBlackChk int
	PrevKingSq   [2]Square
}

// InCheck reports whether the side to move is attacked.
func InCheck(p *Position, rules *Rules) bool {
	idx := p.STM.Index()
	ksq := p.KingSq[idx]
	if ksq == NoSquare || !ksq.Valid(p.Board.Width, p.Board.Height) {
		return false
	}
	return IsAttacked(p, ksq, p.STM.Opponent(), rules)
}

// IsAttacked reports whether sq is attacked by any piece of colour by. The
// implementation walks the actual geometry; it never uses a fixed 8x8 table.
func IsAttacked(p *Position, sq Square, by Color, rules *Rules) bool {
	w, h := p.Board.Width, p.Board.Height
	if sq == NoSquare || !sq.Valid(w, h) {
		return false
	}
	file, rank := sq.File(w), sq.Rank(w)
	pawn := MakePiece(by, Pawn)
	pawnRank := rank - 1
	if by == Black {
		pawnRank = rank + 1
	}
	if pawnRank >= 0 && pawnRank < h {
		if p.Board.PieceAt(file-1, pawnRank) == pawn || p.Board.PieceAt(file+1, pawnRank) == pawn {
			return true
		}
	}
	area := w * h
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Color() != by {
			continue
		}
		k := pc.Type()
		if k == Pawn {
			continue // pawn attacks were checked above
		}
		if pieceAttacksSquare(p, Square(i), k, sq, rules) {
			return true
		}
	}
	return false
}

// pieceAttacksSquare reports whether a non-pawn piece on from attacks to.
func pieceAttacksSquare(p *Position, from Square, k Kind, to Square, rules *Rules) bool {
	w, h := p.Board.Width, p.Board.Height
	ff, fr := from.File(w), from.Rank(w)
	tf, tr := to.File(w), to.Rank(w)
	def := rules.PieceDefFor(k)
	for _, off := range def.Movement.Leapers {
		if ff+off.DF == tf && fr+off.DR == tr {
			return true
		}
	}
	for _, category := range def.Movement.Riders {
		for _, d := range riderDirs(category) {
			f, r := ff+d.DF, fr+d.DR
			for f >= 0 && f < w && r >= 0 && r < h {
				if f == tf && r == tr {
					return true
				}
				if p.Board.PieceAt(f, r) != 0 {
					break
				}
				f += d.DF
				r += d.DR
			}
		}
	}
	if def.Movement.Nightrider {
		for _, off := range knightLeapers() {
			f, r := ff+off.DF, fr+off.DR
			for f >= 0 && f < w && r >= 0 && r < h {
				if f == tf && r == tr {
					return true
				}
				if p.Board.PieceAt(f, r) != 0 {
					break
				}
				f += off.DF
				r += off.DR
			}
		}
	}
	return false
}

func riderDirs(category string) []Offset {
	switch category {
	case "ortho":
		return []Offset{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
	case "diag":
		return []Offset{{1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	case "all":
		return []Offset{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	}
	return nil
}

// GeneratePseudoMoves generates moves without filtering king safety.
func GeneratePseudoMoves(p *Position, rules *Rules) []Move {
	w, h := p.Board.Width, p.Board.Height
	us := p.STM
	moves := make([]Move, 0, 64)
	area := w * h
	for i := 0; i < area; i++ {
		from := Square(i)
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Color() != us {
			continue
		}
		switch pc.Type() {
		case Pawn:
			moves = appendPawnMoves(p, rules, moves, from, us)
		case King:
			moves = appendPieceMoves(p, rules, moves, from, us, King)
			moves = appendCastles(p, rules, moves, from, us)
		default:
			moves = appendPieceMoves(p, rules, moves, from, us, pc.Type())
		}
	}
	return moves
}

func appendPawnMoves(p *Position, rules *Rules, moves []Move, from Square, us Color) []Move {
	w, h := p.Board.Width, p.Board.Height
	file, rank := from.File(w), from.Rank(w)
	dir := 1
	startRank := 1
	promoRank := h - 1
	if us == Black {
		dir = -1
		startRank = h - 2
		promoRank = 0
	}
	oneRank := rank + dir
	if oneRank >= 0 && oneRank < h {
		one := p.Board.Sq(file, oneRank)
		if p.Board.Squares[one] == 0 {
			if promotionRank(rules, oneRank, promoRank) {
				moves = appendPromotions(moves, from, one, FlagNone, rules)
			} else {
				moves = append(moves, Move{From: from, To: one})
				if rank == startRank {
					twoRank := rank + 2*dir
					if twoRank >= 0 && twoRank < h {
						two := p.Board.Sq(file, twoRank)
						if p.Board.Squares[two] == 0 {
							moves = append(moves, Move{From: from, To: two, Flags: FlagDoublePush})
						}
					}
				}
			}
		}
		for _, df := range []int{-1, 1} {
			tf := file + df
			if tf < 0 || tf >= w || oneRank < 0 || oneRank >= h {
				continue
			}
			to := p.Board.Sq(tf, oneRank)
			target := p.Board.Squares[to]
			them := us.Opponent()
			if target != 0 && target.Color() == them && target.Type() != King {
				if promotionRank(rules, oneRank, promoRank) {
					moves = appendPromotions(moves, from, to, FlagCapture, rules)
				} else {
					moves = append(moves, Move{From: from, To: to, Flags: FlagCapture})
				}
				continue
			}
			if target == 0 && to == p.EP {
				// En passant exists only on ranks where a double push can be
				// captured: rank 2 for Black, height-3 for White.
				wantRank := 2
				if us == White {
					wantRank = h - 3
				}
				if oneRank != wantRank {
					continue
				}
				captureRank := oneRank - dir
				if captureRank < 0 || captureRank >= h {
					continue
				}
				capSq := p.Board.Sq(tf, captureRank)
				if p.Board.Squares[capSq] == MakePiece(them, Pawn) {
					moves = append(moves, Move{From: from, To: to, Flags: FlagCapture | FlagEnPassant})
				}
			}
		}
	}
	return moves
}

// promotionRank honours the declared promotion ranks. An empty declaration
// keeps the standard far-rank rule for legacy direct Rules literals.
func promotionRank(rules *Rules, rank, defaultRank int) bool {
	if rules == nil || len(rules.PromotionRanks) == 0 {
		return rank == defaultRank
	}
	for _, r := range rules.PromotionRanks {
		if r == rank {
			return true
		}
	}
	return false
}

func appendPromotions(moves []Move, from, to Square, extra MoveFlag, rules *Rules) []Move {
	promos := rules.PromotionKinds()
	for _, k := range promos {
		if k == Pawn || k == King || k == Empty {
			continue
		}
		moves = append(moves, Move{From: from, To: to, Promo: k, Flags: FlagPromotion | extra})
	}
	return moves
}

// appendPieceMoves adds leaper, rider and nightrider destinations for one
// piece, de-duplicating overlapping descriptors so perft counts stay exact.
func appendPieceMoves(p *Position, rules *Rules, moves []Move, from Square, us Color, k Kind) []Move {
	w, h := p.Board.Width, p.Board.Height
	ff, fr := from.File(w), from.Rank(w)
	def := rules.PieceDefFor(k)
	var seen [100]bool
	add := func(f, r int) bool {
		if f < 0 || f >= w || r < 0 || r >= h {
			return false
		}
		to := p.Board.Sq(f, r)
		if seen[int(to)] {
			return false
		}
		seen[int(to)] = true
		target := p.Board.Squares[to]
		if target != 0 {
			if target.Color() != us {
				if target.Type() != King {
					moves = append(moves, Move{From: from, To: to, Flags: FlagCapture})
				}
			}
			return false // blocked for riders
		}
		moves = append(moves, Move{From: from, To: to})
		return true
	}
	for _, off := range def.Movement.Leapers {
		add(ff+off.DF, fr+off.DR)
	}
	for _, category := range def.Movement.Riders {
		for _, d := range riderDirs(category) {
			f, r := ff+d.DF, fr+d.DR
			for f >= 0 && f < w && r >= 0 && r < h {
				if !add(f, r) {
					break
				}
				f += d.DF
				r += d.DR
			}
		}
	}
	if def.Movement.Nightrider {
		for _, off := range knightLeapers() {
			f, r := ff+off.DF, fr+off.DR
			for f >= 0 && f < w && r >= 0 && r < h {
				if !add(f, r) {
					break
				}
				f += off.DF
				r += off.DR
			}
		}
	}
	return moves
}

func appendCastles(p *Position, rules *Rules, moves []Move, from Square, us Color) []Move {
	if rules == nil || !rules.Castling {
		return moves
	}
	w, h := p.Board.Width, p.Board.Height
	if w < 5 || h < 2 {
		return moves
	}
	homeRank := 0
	if us == Black {
		homeRank = h - 1
	}
	homeFile := w / 2
	home := p.Board.Sq(homeFile, homeRank)
	if from != home || p.Board.Squares[home] != MakePiece(us, King) {
		return moves
	}
	if InCheck(p, rules) {
		return moves
	}
	them := us.Opponent()
	kSide := CastleWK
	qSide := CastleWQ
	if us == Black {
		kSide, qSide = CastleBK, CastleBQ
	}
	if p.Castling&kSide != 0 {
		rookFile := w - 1
		kingDest := w - 2
		rookDest := w - 3
		if rookDest >= 0 && p.Board.Squares[p.Board.Sq(rookFile, homeRank)] == MakePiece(us, Rook) {
			clear := true
			for f := homeFile + 1; f < rookFile; f++ {
				if p.Board.Squares[p.Board.Sq(f, homeRank)] != 0 {
					clear = false
					break
				}
			}
			dest := p.Board.Sq(kingDest, homeRank)
			if clear && (p.Board.Squares[dest] == 0 || int(dest) == int(from)) &&
				!IsAttacked(p, p.Board.Sq(homeFile+1, homeRank), them, rules) &&
				!IsAttacked(p, dest, them, rules) {
				moves = append(moves, Move{From: from, To: dest, Flags: FlagCastleK})
			}
		}
	}
	if p.Castling&qSide != 0 {
		rookFile := 0
		kingDest := 2
		if p.Board.Squares[p.Board.Sq(rookFile, homeRank)] == MakePiece(us, Rook) {
			clear := true
			for f := 1; f < homeFile; f++ {
				if p.Board.Squares[p.Board.Sq(f, homeRank)] != 0 {
					clear = false
					break
				}
			}
			dest := p.Board.Sq(kingDest, homeRank)
			if clear && (p.Board.Squares[dest] == 0 || int(dest) == int(from)) &&
				!IsAttacked(p, p.Board.Sq(homeFile-1, homeRank), them, rules) &&
				!IsAttacked(p, dest, them, rules) {
				moves = append(moves, Move{From: from, To: dest, Flags: FlagCastleQ})
			}
		}
	}
	return moves
}

// GenerateLegalMoves returns every move that leaves the mover's king safe.
func GenerateLegalMoves(p *Position, rules *Rules) []Move {
	pseudo := GeneratePseudoMoves(p, rules)
	legal := make([]Move, 0, len(pseudo))
	for _, m := range pseudo {
		if m.From == NoSquare {
			continue
		}
		trial := p.Clone()
		MakeMove(&trial, m, rules)
		mover := trial.STM.Opponent()
		ksq := trial.KingSq[mover.Index()]
		if ksq == NoSquare || !ksq.Valid(trial.Board.Width, trial.Board.Height) {
			continue // a custom game always requires a king
		}
		if !IsAttacked(&trial, ksq, trial.STM, rules) {
			legal = append(legal, m)
		}
	}
	return legal
}

// MakeMove applies m in place and returns undo data. Callers must pass a legal
// move; illegal input is rejected by returning an empty Undo and leaving the
// position untouched.
func MakeMove(p *Position, m Move, rules *Rules) Undo {
	u := Undo{
		PrevEP: p.EP, PrevCastling: p.Castling, PrevHalfmove: p.Halfmove,
		PrevFullmove: p.Fullmove, PrevHash: p.Hash,
		PrevWhiteChk: p.WhiteChecks, PrevBlackChk: p.BlackChecks,
		PrevKingSq: p.KingSq,
	}
	w, h := p.Board.Width, p.Board.Height
	if m.From == NoSquare || !m.From.Valid(w, h) || !m.To.Valid(w, h) {
		return u
	}
	us := p.STM
	moving := p.Board.Squares[m.From]
	if moving == 0 || moving.Color() != us {
		return u
	}
	u.CapturedSq = m.To
	u.Captured = p.Board.Squares[m.To]
	if m.Flags.Has(FlagEnPassant) {
		dir := 1
		if us == Black {
			dir = -1
		}
		capSq := Square(int(m.To) - dir*w)
		u.CapturedSq = capSq
		if capSq.Valid(w, h) {
			u.Captured = p.Board.Squares[capSq]
			p.Board.Squares[capSq] = 0
		}
	}
	homeRank := 0
	if us == Black {
		homeRank = h - 1
	}
	if m.Flags.Has(FlagCastleK) {
		rookFrom := p.Board.Sq(w-1, homeRank)
		rookTo := p.Board.Sq(w-3, homeRank)
		p.Board.Squares[rookTo] = p.Board.Squares[rookFrom]
		p.Board.Squares[rookFrom] = 0
	} else if m.Flags.Has(FlagCastleQ) {
		rookFrom := p.Board.Sq(0, homeRank)
		rookTo := p.Board.Sq(3, homeRank)
		p.Board.Squares[rookTo] = p.Board.Squares[rookFrom]
		p.Board.Squares[rookFrom] = 0
	}
	p.Board.Squares[m.From] = 0
	if m.Flags.Has(FlagPromotion) && m.Promo != Empty {
		p.Board.Squares[m.To] = MakePiece(us, m.Promo)
	} else {
		p.Board.Squares[m.To] = moving
	}
	if moving.Type() == King {
		p.KingSq[us.Index()] = m.To
	}
	p.EP = NoSquare
	if m.Flags.Has(FlagDoublePush) {
		dir := 1
		if us == Black {
			dir = -1
		}
		ep := Square(int(m.From) + dir*w)
		if ep.Valid(w, h) {
			p.EP = ep
		}
	}
	if moving.Type() == Pawn || u.Captured != 0 || m.Flags.Has(FlagEnPassant) {
		p.Halfmove = 0
	} else {
		p.Halfmove++
	}
	if us == Black {
		p.Fullmove++
	}
	p.STM = us.Opponent()
	updateCastlingRights(p, moving, m.From, u.CapturedSq, u.Captured, us)
	// Three-check counters belong to the side that delivered the check.
	them := us.Opponent()
	ksq := p.KingSq[them.Index()]
	if ksq != NoSquare && ksq.Valid(w, h) && IsAttacked(p, ksq, us, rules) {
		if us == White {
			p.WhiteChecks++
		} else {
			p.BlackChecks++
		}
	}
	p.Hash = computeHash(p)
	return u
}

func updateCastlingRights(p *Position, moving Piece, from, capturedSq Square, captured Piece, us Color) {
	w, h := p.Board.Width, p.Board.Height
	homeRank := 0
	if us == Black {
		homeRank = h - 1
	}
	if moving.Type() == King {
		if us == White {
			p.Castling &^= CastleWK | CastleWQ
		} else {
			p.Castling &^= CastleBK | CastleBQ
		}
	}
	if from == p.Board.Sq(w-1, homeRank) {
		if us == White {
			p.Castling &^= CastleWK
		} else {
			p.Castling &^= CastleBK
		}
	}
	if from == p.Board.Sq(0, homeRank) {
		if us == White {
			p.Castling &^= CastleWQ
		} else {
			p.Castling &^= CastleBQ
		}
	}
	if captured.Type() == Rook {
		themHome := 0
		if us == White {
			themHome = h - 1
		}
		if capturedSq == p.Board.Sq(w-1, themHome) {
			if us == White {
				p.Castling &^= CastleBK
			} else {
				p.Castling &^= CastleWK
			}
		}
		if capturedSq == p.Board.Sq(0, themHome) {
			if us == White {
				p.Castling &^= CastleBQ
			} else {
				p.Castling &^= CastleWQ
			}
		}
	}
}

// UnmakeMove restores the position exactly as it was before MakeMove.
func UnmakeMove(p *Position, m Move, u Undo) {
	w, h := p.Board.Width, p.Board.Height
	if m.From == NoSquare || !m.From.Valid(w, h) || !m.To.Valid(w, h) {
		return
	}
	us := p.STM.Opponent()
	moving := p.Board.Squares[m.To]
	if m.Flags.Has(FlagPromotion) {
		moving = MakePiece(us, Pawn)
	}
	p.Board.Squares[m.To] = 0
	homeRank := 0
	if us == Black {
		homeRank = h - 1
	}
	if m.Flags.Has(FlagCastleK) {
		rookFrom := p.Board.Sq(w-1, homeRank)
		rookTo := p.Board.Sq(w-3, homeRank)
		p.Board.Squares[rookFrom] = p.Board.Squares[rookTo]
		p.Board.Squares[rookTo] = 0
	} else if m.Flags.Has(FlagCastleQ) {
		rookFrom := p.Board.Sq(0, homeRank)
		rookTo := p.Board.Sq(3, homeRank)
		p.Board.Squares[rookFrom] = p.Board.Squares[rookTo]
		p.Board.Squares[rookTo] = 0
	}
	p.Board.Squares[m.From] = moving
	if u.CapturedSq != NoSquare && u.CapturedSq.Valid(w, h) {
		p.Board.Squares[u.CapturedSq] = u.Captured
	}
	p.STM = us
	p.EP = u.PrevEP
	p.Castling = u.PrevCastling
	p.Halfmove = u.PrevHalfmove
	p.Fullmove = u.PrevFullmove
	p.WhiteChecks = u.PrevWhiteChk
	p.BlackChecks = u.PrevBlackChk
	p.KingSq = u.PrevKingSq
	p.Hash = u.PrevHash
}

// Outcome describes a finished or ongoing custom game.
type Outcome struct {
	Winner Color
	Reason string
	Over   bool
}

// DrawOutcome returns a completed draw.
func DrawOutcome(reason string) Outcome { return Outcome{Reason: reason, Over: true} }

// WinOutcome returns a completed win.
func WinOutcome(c Color, reason string) Outcome {
	return Outcome{Winner: c, Reason: reason, Over: true}
}

// CenterSquares returns the declared King-of-the-Hill target squares. Even
// dimensions have a 2x2 centre; odd dimensions have one central square.
func CenterSquares(width, height int) []Square {
	if width < 1 || height < 1 {
		return nil
	}
	files := []int{width / 2}
	ranks := []int{height / 2}
	if width%2 == 0 {
		files = []int{width/2 - 1, width / 2}
	}
	if height%2 == 0 {
		ranks = []int{height/2 - 1, height / 2}
	}
	out := make([]Square, 0, 4)
	for _, r := range ranks {
		for _, f := range files {
			out = append(out, Square(r*width+f))
		}
	}
	return out
}

// Status evaluates terminal conditions in the mandated priority order:
// checkmate first, then declared wins, then stalemate and declared draws.
// repetition is the number of times the current position has occurred,
// including the current occurrence.
func Status(p *Position, rules *Rules, repetition int) Outcome {
	if repetition < 1 {
		repetition = 1
	}
	legal := GenerateLegalMoves(p, rules)
	inCheck := InCheck(p, rules)
	if len(legal) == 0 && inCheck {
		return WinOutcome(p.STM.Opponent(), "checkmate")
	}
	if rules != nil {
		for _, cond := range rules.WinConditions {
			spec, _ := rules.winSpec(cond)
			switch cond {
			case "checkmate":
				// handled above; declaring it here documents the priority
			case "kingOfTheHill":
				if out, ok := kingOfTheHillOutcome(p, rules, spec); ok {
					return out
				}
			case "threeCheck":
				if out, ok := threeCheckOutcome(p, threeCheckLimit(spec)); ok {
					return out
				}
			case "materialLoss":
				if out, ok := materialLossOutcome(p); ok {
					return out
				}
			case "bareKing":
				if out, ok := bareKingOutcome(p); ok {
					return out
				}
			}
		}
		if len(legal) == 0 {
			return DrawOutcome("stalemate")
		}
		for _, cond := range rules.DrawConditions {
			spec, _ := rules.drawSpec(cond)
			switch cond {
			case "insufficientMaterial":
				if InsufficientMaterial(p) {
					return DrawOutcome("insufficientMaterial")
				}
			case "fiftyMove":
				if p.Halfmove >= 100 {
					return DrawOutcome("fiftyMove")
				}
			case "threefold", "threefoldRepetition":
				if repetition >= 3 {
					return DrawOutcome("threefoldRepetition")
				}
			case "moveLimit":
				if p.Fullmove >= drawMoveLimit(spec) {
					return DrawOutcome("moveLimit")
				}
			}
		}
		return Outcome{}
	}
	// Nil rules are treated as a conservative standard ruleset.
	if len(legal) == 0 {
		return DrawOutcome("stalemate")
	}
	if InsufficientMaterial(p) {
		return DrawOutcome("insufficientMaterial")
	}
	if p.Halfmove >= 100 {
		return DrawOutcome("fiftyMove")
	}
	if repetition >= 3 {
		return DrawOutcome("threefold")
	}
	return Outcome{}
}

// winSpec returns the validated parameters for a declared win condition.
// Legacy Rules literals that only populate WinConditions receive the same
// defaults the variant builder uses.
func (r *Rules) winSpec(kind string) (WinCondition, bool) {
	if r != nil {
		for _, cond := range r.WinSpecs {
			if cond.Type == kind {
				return cond, true
			}
		}
	}
	return WinCondition{Type: kind, Count: 3}, false
}

func (r *Rules) drawSpec(kind string) (DrawCond, bool) {
	if r != nil {
		for _, cond := range r.DrawSpecs {
			if cond.Type == kind {
				return cond, true
			}
		}
	}
	return DrawCond{Type: kind, Limit: 200}, false
}

func threeCheckLimit(spec WinCondition) int {
	if spec.Count >= 1 && spec.Count <= 10 {
		return spec.Count
	}
	return 3
}

func drawMoveLimit(spec DrawCond) int {
	if spec.Limit >= 1 && spec.Limit <= 10000 {
		return spec.Limit
	}
	return 200
}

func kingOfTheHillOutcome(p *Position, rules *Rules, spec WinCondition) (Outcome, bool) {
	centers := CenterSquares(p.Board.Width, p.Board.Height)
	if len(spec.Squares) > 0 {
		centers = centers[:0]
		for _, name := range spec.Squares {
			sq, ok := ParseSquare(name, p.Board.Width, p.Board.Height)
			if !ok {
				continue
			}
			centers = append(centers, sq)
		}
	}
	white, black := false, false
	for _, sq := range centers {
		if p.KingSq[0] == sq {
			white = true
		}
		if p.KingSq[1] == sq {
			black = true
		}
	}
	switch {
	case white && black:
		return DrawOutcome("kingOfTheHill"), true
	case white:
		return WinOutcome(White, "kingOfTheHill"), true
	case black:
		return WinOutcome(Black, "kingOfTheHill"), true
	}
	return Outcome{}, false
}

func threeCheckOutcome(p *Position, limit int) (Outcome, bool) {
	if p.WhiteChecks >= limit && p.BlackChecks >= limit {
		return DrawOutcome("threeCheck"), true
	}
	if p.WhiteChecks >= limit {
		return WinOutcome(White, "threeCheck"), true
	}
	if p.BlackChecks >= limit {
		return WinOutcome(Black, "threeCheck"), true
	}
	return Outcome{}, false
}

// bareKingOutcome awards the side whose opponent has no non-king material.
func bareKingOutcome(p *Position) (Outcome, bool) {
	var material [2]int
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Type() == King {
			continue
		}
		material[pc.Color().Index()]++
	}
	if material[0] == 0 && material[1] == 0 {
		return Outcome{}, false
	}
	if material[0] == 0 {
		return WinOutcome(Black, "bareKing"), true
	}
	if material[1] == 0 {
		return WinOutcome(White, "bareKing"), true
	}
	return Outcome{}, false
}

func materialLossOutcome(p *Position) (Outcome, bool) {
	var material [2]int
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Type() == King {
			continue
		}
		material[pc.Color().Index()]++
	}
	if material[0] == 0 && material[1] == 0 {
		return Outcome{}, false
	}
	if material[0] == 0 {
		return WinOutcome(Black, "materialLoss"), true
	}
	if material[1] == 0 {
		return WinOutcome(White, "materialLoss"), true
	}
	return Outcome{}, false
}

// InsufficientMaterial reports the conservative v1 dead-material rule: kings
// alone, or king plus a single knight/bishop against a bare king.
func InsufficientMaterial(p *Position) bool {
	var material [2]int
	var kinds [2][MaxKind + 1]int
	area := p.Board.Width * p.Board.Height
	for i := 0; i < area; i++ {
		pc := p.Board.Squares[i]
		if pc == 0 || pc.Type() == King {
			continue
		}
		ci := pc.Color().Index()
		material[ci]++
		kinds[ci][pc.Type()]++
	}
	if material[0] == 0 && material[1] == 0 {
		return true
	}
	bare := func(side int) bool { return material[side] == 0 }
	minorOnly := func(side int) bool {
		if material[side] != 1 {
			return false
		}
		return kinds[side][Knight] == 1 || kinds[side][Bishop] == 1
	}
	if bare(0) && minorOnly(1) {
		return true
	}
	if bare(1) && minorOnly(0) {
		return true
	}
	return false
}

// Perft counts legal leaf nodes to the requested depth.
func Perft(p *Position, rules *Rules, depth int) uint64 {
	if depth <= 0 {
		return 1
	}
	moves := GenerateLegalMoves(p, rules)
	if depth == 1 {
		return uint64(len(moves))
	}
	var nodes uint64
	for _, m := range moves {
		u := MakeMove(p, m, rules)
		nodes += Perft(p, rules, depth-1)
		UnmakeMove(p, m, u)
	}
	return nodes
}
