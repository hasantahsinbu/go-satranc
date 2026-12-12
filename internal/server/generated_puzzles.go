package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

const (
	generatedPuzzleSource       = "generated"
	generatedPuzzleMaxOwner     = 500
	generatedPuzzleMaxPerGame   = 8
	generatedPuzzleMaxPerReview = 12
	generatedPuzzleMinPly       = 3
	generatedPuzzleMaxPly       = 7
	generatedPuzzleBudget       = 140 * time.Millisecond
	generatedPuzzleMinDepth     = 4
)

type puzzleAnalyzer func(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) ai.PositionAnalysis

var generatedPuzzleAnalyze puzzleAnalyzer = ai.AnalyzePositionWithCancel

var generatedPuzzleVerify = func(p ai.Puzzle, budget time.Duration) (ai.SoundnessProof, error) {
	return ai.VerifyPuzzleSoundnessVariant(p, budget)
}

// canonicalGeneratedPuzzleKey normalizes the parsed position (board, side,
// castling and a legal en-passant target) before hashing it with the solution.
func canonicalGeneratedPuzzleKey(fen string, solution []string) string {
	pos, err := chess.FromFEN(fen)
	if err != nil {
		return ""
	}
	fields := strings.Fields(pos.FEN())
	if len(fields) < 4 {
		return ""
	}
	ep := "-"
	if epLegal, ok := legalEnPassantTarget(&pos); ok {
		ep = epLegal
	}
	normalized := strings.Join([]string{fields[0], fields[1], fields[2], ep, chess.NormalizeVariant(pos.Variant)}, " ")
	h := sha256.Sum256([]byte(normalized + "|" + strings.Join(solution, ",")))
	return hex.EncodeToString(h[:])
}

func legalEnPassantTarget(pos *chess.Position) (string, bool) {
	if pos.EP == chess.NoSquare {
		return "", false
	}
	for _, m := range chess.GenerateLegalMoves(pos) {
		if m.Flags.Has(chess.FlagEnPassant) {
			return chess.SquareName(pos.EP), true
		}
	}
	return "", false
}

func generatedPuzzleID(canonical, owner string) string {
	h := sha256.Sum256([]byte(canonical + owner))
	hexID := hex.EncodeToString(h[:])
	if len(hexID) > 16 {
		hexID = hexID[:16]
	}
	return "gp-" + hexID
}

// detectGeneratedPuzzles is the pure review-to-puzzle detector. All engine
// work goes through the injectable analyzer so tests can drive it without
// depending on search timing.
func detectGeneratedPuzzles(ctx context.Context, data reviewGameData, review *GameReview, owner string) []storage.CustomPuzzle {
	return detectGeneratedPuzzlesWith(ctx, data, review, owner, generatedPuzzleAnalyze)
}

//nolint:contextcheck // ctx is inherited from callers; the nil fallback below is a defensive default for in-package callers only
func detectGeneratedPuzzlesWith(ctx context.Context, data reviewGameData, review *GameReview, owner string, analyze puzzleAnalyzer) []storage.CustomPuzzle {
	if ctx == nil {
		ctx = context.Background()
	}
	if review == nil || data.id == "" || owner == "" {
		return nil
	}
	if analyze == nil {
		analyze = generatedPuzzleAnalyze
	}
	// Deterministic candidate order: review plies are already in ply order.
	plies := append([]GameReviewPly(nil), review.Plies...)
	sort.SliceStable(plies, func(i, j int) bool { return plies[i].Ply < plies[j].Ply })
	out := make([]storage.CustomPuzzle, 0, generatedPuzzleMaxPerReview)
	attempts := 0
	for _, ply := range plies {
		if len(out) >= generatedPuzzleMaxPerReview || attempts >= generatedPuzzleMaxPerReview {
			break
		}
		if ctx.Err() != nil {
			break
		}
		candidate, ok := generatedCandidate(ply)
		if !ok {
			continue
		}
		attempts++
		puzzle, ok := buildGeneratedPuzzle(ctx, data, ply, candidate, owner, analyze)
		if !ok {
			continue
		}
		out = append(out, puzzle)
	}
	return out
}

type generatedCandidateInfo struct {
	mover chess.Color
}

func generatedCandidate(ply GameReviewPly) (generatedCandidateInfo, bool) {
	if ply.Terminal || ply.SearchUnavailable || ply.PreFEN == "" {
		return generatedCandidateInfo{}, false
	}
	mover := chess.White
	if strings.EqualFold(ply.Color, "b") || strings.EqualFold(ply.Color, "black") {
		mover = chess.Black
	}
	mate := ply.Before.Mate
	if mover == chess.Black {
		mate = -mate
	}
	cp := ply.Before.Centipawns
	if mover == chess.Black {
		cp = -cp
	}
	if mate <= 0 && cp < 250 {
		return generatedCandidateInfo{}, false
	}
	return generatedCandidateInfo{mover: mover}, true
}

func buildGeneratedPuzzle(ctx context.Context, data reviewGameData, ply GameReviewPly, candidate generatedCandidateInfo, owner string, analyze puzzleAnalyzer) (storage.CustomPuzzle, bool) {
	pre, err := chess.FromFEN(ply.PreFEN)
	if err != nil {
		return storage.CustomPuzzle{}, false
	}
	variant := chess.NormalizeVariant(data.variant)
	if variant == "" {
		variant = string(chess.VariantStandard)
	}
	if variant != string(chess.VariantStandard) && chess.NormalizeVariant(pre.Variant) == string(chess.VariantStandard) {
		pre.Variant = variant
		pre.Hash = pre.ComputeHash()
	}
	if chess.VariantWinner(&pre) != 0 || len(chess.GenerateLegalMoves(&pre)) < 2 {
		return storage.CustomPuzzle{}, false
	}
	analysis := analyze(&pre, variant, 2, generatedPuzzleBudget, ctx.Done())
	if analysis.CompletedDepth < generatedPuzzleMinDepth || len(analysis.Lines) < 2 {
		return storage.CustomPuzzle{}, false
	}
	top := analysis.Lines[0]
	if ply.BestMoveUCI != "" && top.Move != ply.BestMoveUCI {
		return storage.CustomPuzzle{}, false
	}
	bestMove, ok := findMoveByUCI(&pre, top.Move)
	if !ok {
		return storage.CustomPuzzle{}, false
	}
	mover := candidate.mover
	bestScore := generatedLineMoverScore(top, mover)
	secondScore := generatedLineMoverScore(analysis.Lines[1], mover)
	if bestScore < 250 && !generatedLineMateFor(top, mover) {
		return storage.CustomPuzzle{}, false
	}
	if generatedLineMateFor(analysis.Lines[1], mover) {
		// A second equal or faster mate for the same side makes the puzzle
		// ambiguous even if the centipawn margin would look large.
		return storage.CustomPuzzle{}, false
	}
	if bestScore-secondScore < 250 {
		return storage.CustomPuzzle{}, false
	}

	solution, states, post, ok := buildForcingLine(ctx, &pre, variant, bestMove, bestScore, analyze)
	if !ok {
		return storage.CustomPuzzle{}, false
	}
	motif := classifyGeneratedMotif(&pre, &post, bestMove, generatedLineMateFor(top, mover), mover)
	puzzle := ai.Puzzle{
		FEN: pre.FEN(), Theme: motif, Motif: motif, Rating: generatedPuzzleRating(analysis.CompletedDepth, len(solution), motif),
		Solution: solution, States: states,
	}
	if variantField, ok := puzzleVariantSet(&puzzle, variant); ok {
		puzzle = variantField
	}
	if _, err := generatedPuzzleVerify(puzzle, 160*time.Millisecond); err != nil {
		return storage.CustomPuzzle{}, false
	}
	canonical := canonicalGeneratedPuzzleKey(puzzle.FEN, puzzle.Solution)
	if canonical == "" {
		return storage.CustomPuzzle{}, false
	}
	moveNumber := (ply.Ply + 1) / 2
	if moveNumber < 1 {
		moveNumber = 1
	}
	label := TurkishMotifs[motif]
	if label == "" {
		label = "Taktik"
	}
	return storage.CustomPuzzle{
		ID: generatedPuzzleID(canonical, owner), OwnerID: owner,
		FEN: puzzle.FEN, Solution: strings.Join(puzzle.Solution, ","), Canonical: canonical,
		Public: false, CreatedAt: time.Now().UTC(),
		Source: generatedPuzzleSource, GameID: data.id,
		Title: fmt.Sprintf("%s · %d. hamle", label, moveNumber),
		Theme: puzzle.Theme, Motif: motif, Rating: puzzle.Rating, Variant: variant,
		States: append([]string(nil), puzzle.States...),
	}, true
}

// puzzleVariantSet assigns the additive Variant field without assuming a
// particular ai.Puzzle layout: the field is present in Phase 9 but the helper
// keeps the detector compiling against older definitions.
func puzzleVariantSet(p *ai.Puzzle, variant string) (ai.Puzzle, bool) {
	clone := *p
	clone.Variant = variant
	return clone, true
}

func buildForcingLine(ctx context.Context, start *chess.Position, variant string, first chess.Move, firstScore int, analyze puzzleAnalyzer) ([]string, []string, chess.Position, bool) {
	pos := start.Clone()
	solution := make([]string, 0, generatedPuzzleMaxPly)
	states := []string{pos.FEN()}
	if !applyGeneratedMove(&pos, first) {
		return nil, nil, chess.Position{}, false
	}
	solution = append(solution, moveToUCI(first))
	states = append(states, pos.FEN())
	mover := start.STM
	for len(solution) < generatedPuzzleMaxPly {
		if ctx.Err() != nil {
			return nil, nil, chess.Position{}, false
		}
		if chess.VariantWinner(&pos) != 0 || pos.NoLegalMoves() {
			break
		}
		analysis := analyze(&pos, variant, 1, generatedPuzzleBudget, ctx.Done())
		if analysis.CompletedDepth < 3 || len(analysis.Lines) == 0 {
			return nil, nil, chess.Position{}, false
		}
		line := analysis.Lines[0]
		isMoverTurn := pos.STM == mover
		if isMoverTurn {
			score := generatedLineMoverScore(line, mover)
			if score < 250 && !generatedLineMateFor(line, mover) {
				break
			}
		}
		mv, ok := findMoveByUCI(&pos, line.Move)
		if !ok || !applyGeneratedMove(&pos, mv) {
			return nil, nil, chess.Position{}, false
		}
		solution = append(solution, moveToUCI(mv))
		states = append(states, pos.FEN())
	}
	_ = firstScore
	if len(solution) < generatedPuzzleMinPly {
		return nil, nil, chess.Position{}, false
	}
	if len(solution)%2 == 0 {
		// The line must end on the solving side's move.
		solution = solution[:len(solution)-1]
		states = states[:len(states)-1]
	}
	if len(solution) < generatedPuzzleMinPly {
		return nil, nil, chess.Position{}, false
	}
	return solution, states, pos, true
}

func findMoveByUCI(pos *chess.Position, uci string) (chess.Move, bool) {
	if len(uci) < 4 {
		return chess.Move{}, false
	}
	from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
	if !from.Valid() || !to.Valid() {
		return chess.Move{}, false
	}
	var promo chess.Piece
	if len(uci) >= 5 {
		switch strings.ToLower(uci[4:5]) {
		case "q":
			promo = chess.Queen
		case "r":
			promo = chess.Rook
		case "b":
			promo = chess.Bishop
		case "n":
			promo = chess.Knight
		case "k":
			promo = chess.King
		default:
			return chess.Move{}, false
		}
	}
	for _, m := range chess.GenerateLegalMoves(pos) {
		if m.IsDrop() {
			continue
		}
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

func applyGeneratedMove(pos *chess.Position, mv chess.Move) bool {
	for _, legal := range chess.GenerateLegalMoves(pos) {
		if legal == mv {
			chess.MakeMove(pos, legal)
			return true
		}
	}
	return false
}

func generatedLineMateFor(line ai.CandidateLine, mover chess.Color) bool {
	return line.MateIn > 0 && mover == chess.White || line.MateIn < 0 && mover == chess.Black
}

func generatedLineMoverScore(line ai.CandidateLine, mover chess.Color) int {
	if line.MateIn != 0 {
		favours := generatedLineMateFor(line, mover)
		plies := line.MateIn
		if plies < 0 {
			plies = -plies
		}
		if favours {
			return 100000 - plies*100
		}
		return -100000 + plies*100
	}
	cp := line.ScoreCp
	if mover == chess.Black {
		cp = -cp
	}
	return cp
}

func generatedPuzzleRating(depth, plies int, motif string) int {
	rating := 600 + depth*40 + plies*45
	switch motif {
	case ai.MotifBackRank:
		rating += 220
	case ai.MotifMateInN:
		rating += 260
	case ai.MotifFork:
		rating += 140
	case ai.MotifPin, ai.MotifSkewer:
		rating += 110
	case ai.MotifDiscoveredAttack:
		rating += 100
	default:
		rating += 60
	}
	if rating < 600 {
		rating = 600
	}
	if rating > 2400 {
		rating = 2400
	}
	return rating
}

// --- motif classification ---

func classifyGeneratedMotif(pre, post *chess.Position, first chess.Move, mate bool, mover chess.Color) string {
	if mate {
		if generatedBackRank(post, mover.Opponent()) {
			return ai.MotifBackRank
		}
		return ai.MotifMateInN
	}
	if generatedFork(post, first.To, mover) {
		return ai.MotifFork
	}
	if kind := generatedLineMotif(post, first, mover); kind != "" {
		return kind
	}
	if generatedDiscovered(pre, post, first.From, mover) {
		return ai.MotifDiscoveredAttack
	}
	return ai.MotifTactic
}

func generatedBackRank(pos *chess.Position, defender chess.Color) bool {
	king := pos.KingSq[colorIndex(defender)]
	if !king.Valid() {
		return false
	}
	homeRank := 0
	frontRank := 1
	if defender == chess.Black {
		homeRank, frontRank = 7, 6
	}
	if int(king)>>4 != homeRank {
		return false
	}
	file := int(king) & 7
	blocked := 0
	for f := file - 1; f <= file+1; f++ {
		if f < 0 || f > 7 {
			blocked++
			continue
		}
		sq := f + frontRank*16
		pc := pos.Board[sq]
		if pc != chess.Empty && chess.PieceType(pc) != chess.King {
			blocked++
		}
	}
	return blocked == 3
}

func generatedFork(pos *chess.Position, from chess.Square, mover chess.Color) bool {
	if !from.Valid() || pos.Board[from] == chess.Empty {
		return false
	}
	piece := pos.Board[from]
	targets := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := pos.Board[sq]
		if pc == chess.Empty || (pc > 0) != (mover == chess.White) {
			continue
		}
		typ := chess.PieceType(pc)
		if typ != chess.Rook && typ != chess.Queen && typ != chess.King {
			continue
		}
		if generatedAttacksSquare(pos, from, sq, piece) {
			targets++
		}
	}
	return targets >= 2
}

func generatedAttacksSquare(pos *chess.Position, from, target chess.Square, piece chess.Piece) bool {
	if !from.Valid() || !target.Valid() {
		return false
	}
	typ := chess.PieceType(piece)
	df := int(target&7) - int(from&7)
	dr := int(target>>4) - int(from>>4)
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	switch typ {
	case chess.Knight:
		return abs(df)*abs(dr) == 2
	case chess.King:
		return abs(df) <= 1 && abs(dr) <= 1 && (df != 0 || dr != 0)
	case chess.Pawn:
		dir := 1
		if piece < 0 {
			dir = -1
		}
		return abs(df) == 1 && dr == dir
	}
	var dirs [][2]int
	if typ == chess.Rook || typ == chess.Queen {
		dirs = append(dirs, [2]int{1, 0}, [2]int{-1, 0}, [2]int{0, 1}, [2]int{0, -1})
	}
	if typ == chess.Bishop || typ == chess.Queen {
		dirs = append(dirs, [2]int{1, 1}, [2]int{1, -1}, [2]int{-1, 1}, [2]int{-1, -1})
	}
	for _, d := range dirs {
		f, r := int(from&7), int(from>>4)
		for {
			f += d[0]
			r += d[1]
			if f < 0 || f > 7 || r < 0 || r > 7 {
				break
			}
			sq := chess.Square(f + r*16)
			if sq == target {
				return true
			}
			if pos.Board[sq] != chess.Empty {
				break
			}
		}
	}
	return false
}

func generatedLineMotif(pos *chess.Position, mv chess.Move, mover chess.Color) string {
	from := mv.From
	if !from.Valid() {
		return ""
	}
	piece := pos.Board[from]
	typ := chess.PieceType(piece)
	if typ != chess.Rook && typ != chess.Bishop && typ != chess.Queen {
		return ""
	}
	dirs := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}, {1, 1}, {1, -1}, {-1, 1}, {-1, -1}}
	if typ == chess.Rook {
		dirs = dirs[:4]
	} else if typ == chess.Bishop {
		dirs = dirs[4:]
	}
	value := func(pc chess.Piece) int {
		switch chess.PieceType(pc) {
		case chess.Pawn:
			return 1
		case chess.Knight:
			return 3
		case chess.Bishop:
			return 3
		case chess.Rook:
			return 5
		case chess.Queen:
			return 9
		case chess.King:
			return 100
		}
		return 0
	}
	for _, d := range dirs {
		f, r := int(from&7), int(from>>4)
		var first chess.Piece
		var firstSq chess.Square
		for {
			f += d[0]
			r += d[1]
			if f < 0 || f > 7 || r < 0 || r > 7 {
				break
			}
			sq := chess.Square(f + r*16)
			pc := pos.Board[sq]
			if pc == chess.Empty {
				continue
			}
			if (pc > 0) == (mover == chess.White) {
				break
			}
			if first == chess.Empty {
				first, firstSq = pc, sq
				continue
			}
			fv, sv := value(first), value(pc)
			if (chess.PieceType(first) == chess.King || chess.PieceType(pc) == chess.King) && sv > fv {
				return ai.MotifPin
			}
			if sv > fv && fv >= 3 {
				return ai.MotifSkewer
			}
			break
		}
		_ = firstSq
	}
	return ""
}

func generatedDiscovered(pre, post *chess.Position, from chess.Square, mover chess.Color) bool {
	if !from.Valid() {
		return false
	}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || sq == from {
			continue
		}
		pc := post.Board[sq]
		if pc == chess.Empty || (pc > 0) != (mover == chess.White) {
			continue
		}
		typ := chess.PieceType(pc)
		if typ != chess.Rook && typ != chess.Bishop && typ != chess.Queen {
			continue
		}
		for target := chess.Square(0); target < 128; target++ {
			if target&0x88 != 0 {
				continue
			}
			tpc := post.Board[target]
			if tpc == chess.Empty || (tpc > 0) == (mover == chess.White) {
				continue
			}
			tt := chess.PieceType(tpc)
			if tt != chess.King && tt != chess.Queen {
				continue
			}
			if generatedAttacksSquare(post, sq, target, pc) && !generatedAttacksSquare(pre, sq, target, pc) {
				return true
			}
		}
	}
	return false
}

// persistGeneratedPuzzles deduplicates per owner, enforces the owner/game caps
// by evicting only generated records, and writes each new record. The store is
// never touched after ctx cancellation.
func persistGeneratedPuzzles(ctx context.Context, mgr *Manager, owner string, records []storage.CustomPuzzle) int {
	if mgr == nil || mgr.Store() == nil || owner == "" || len(records) == 0 {
		return 0
	}
	store := mgr.Store()
	mgr.generatedMu.Lock()
	defer mgr.generatedMu.Unlock()
	existing, err := store.ListCustomPuzzles(owner)
	if err != nil {
		return 0
	}
	canonicals := make(map[string]bool, len(existing))
	generated := make([]storage.CustomPuzzle, 0, len(existing))
	perGame := make(map[string]int)
	for _, rec := range existing {
		if rec.OwnerID != owner {
			continue
		}
		canonicals[rec.Canonical] = true
		if rec.Source == generatedPuzzleSource {
			generated = append(generated, rec)
			if rec.GameID != "" {
				perGame[rec.GameID]++
			}
		}
	}
	written := 0
	for _, rec := range records {
		if ctx.Err() != nil {
			break
		}
		if rec.Canonical == "" || canonicals[rec.Canonical] {
			continue
		}
		for perGame[rec.GameID] >= generatedPuzzleMaxPerGame {
			oldest := oldestGeneratedForGame(generated, rec.GameID)
			if oldest == "" {
				break
			}
			if err := store.DeleteCustomPuzzle(oldest); err != nil {
				break
			}
			generated = removeGeneratedRecord(generated, oldest)
			perGame[rec.GameID]--
		}
		for len(generated) >= generatedPuzzleMaxOwner {
			oldest := oldestGenerated(generated)
			if oldest == "" {
				break
			}
			if err := store.DeleteCustomPuzzle(oldest); err != nil {
				break
			}
			generated = removeGeneratedRecord(generated, oldest)
			if rec := findGeneratedRecord(existing, oldest); rec != nil && rec.GameID != "" {
				perGame[rec.GameID]--
			}
		}
		if err := store.PutCustomPuzzle(rec); err != nil {
			continue
		}
		canonicals[rec.Canonical] = true
		generated = append(generated, rec)
		perGame[rec.GameID]++
		written++
	}
	return written
}

func oldestGenerated(records []storage.CustomPuzzle) string {
	var oldest *storage.CustomPuzzle
	for i := range records {
		rec := &records[i]
		if rec.Source != generatedPuzzleSource {
			continue
		}
		if oldest == nil || rec.CreatedAt.Before(oldest.CreatedAt) ||
			(rec.CreatedAt.Equal(oldest.CreatedAt) && rec.ID < oldest.ID) {
			oldest = rec
		}
	}
	if oldest == nil {
		return ""
	}
	return oldest.ID
}

func oldestGeneratedForGame(records []storage.CustomPuzzle, gameID string) string {
	var oldest *storage.CustomPuzzle
	for i := range records {
		rec := &records[i]
		if rec.Source != generatedPuzzleSource || rec.GameID != gameID {
			continue
		}
		if oldest == nil || rec.CreatedAt.Before(oldest.CreatedAt) ||
			(rec.CreatedAt.Equal(oldest.CreatedAt) && rec.ID < oldest.ID) {
			oldest = rec
		}
	}
	if oldest == nil {
		return ""
	}
	return oldest.ID
}

func removeGeneratedRecord(records []storage.CustomPuzzle, id string) []storage.CustomPuzzle {
	out := records[:0]
	for _, rec := range records {
		if rec.ID != id {
			out = append(out, rec)
		}
	}
	return out
}

func findGeneratedRecord(records []storage.CustomPuzzle, id string) *storage.CustomPuzzle {
	for i := range records {
		if records[i].ID == id {
			return &records[i]
		}
	}
	return nil
}
