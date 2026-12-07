package server

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

const defaultAnalysisBudget = 25 * time.Millisecond

// parseUCIMove converts "e2e4q" into a legal chess.Move.
func parseUCIMove(p *chess.Position, uci string) (chess.Move, bool) {
	uci = strings.ToLower(strings.TrimSpace(uci))
	if len(uci) < 4 || len(uci) > 5 {
		return chess.Move{}, false
	}
	from, to := chess.ParseSquare(uci[:2]), chess.ParseSquare(uci[2:4])
	if !from.Valid() || !to.Valid() {
		return chess.Move{}, false
	}
	var promo chess.Piece
	if len(uci) == 5 {
		switch uci[4] {
		case 'q':
			promo = chess.Queen
		case 'r':
			promo = chess.Rook
		case 'b':
			promo = chess.Bishop
		case 'n':
			promo = chess.Knight
		default:
			return chess.Move{}, false
		}
	}
	for _, m := range chess.GenerateLegalMoves(p) {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

// matchMove resolves a SAN or UCI token against legal moves.
func matchMove(p *chess.Position, token string) (chess.Move, bool) {
	t := strings.TrimSpace(token)
	stripped := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(t, "#"), "+"), "!")
	if m, ok := parseUCIMove(p, t); ok {
		return m, true
	}
	moves := chess.GenerateLegalMoves(p)
	for _, candidate := range []string{t, stripped} {
		for _, m := range moves {
			if chess.MoveToSAN(p, m) == candidate {
				return m, true
			}
		}
	}
	return chess.Move{}, false
}

// extractMovetext pulls SAN tokens out of a PGN string.
func extractMovetext(pgn string) []string {
	pgn = strings.ReplaceAll(pgn, "\r", "")
	lines := strings.Split(pgn, "\n")
	var tokens []string
	inMoves := false
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			if inMoves {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "[") {
			continue
		}
		inMoves = true
		for _, tok := range strings.Fields(line) {
			if strings.HasPrefix(tok, "{") || strings.HasPrefix(tok, ";") {
				break
			}
			if strings.Contains(tok, ".") {
				parts := strings.SplitN(tok, ".", 2)
				if parts[1] != "" {
					tokens = append(tokens, parts[1])
				}
				continue
			}
			if tok == "1-0" || tok == "0-1" || tok == "1/2-1/2" || tok == "*" {
				continue
			}
			tokens = append(tokens, tok)
		}
	}
	return tokens
}

// ClassificationInput carries the deterministic signals used by v2 move
// classification. All values are from the mover's perspective except phase.
type ClassificationInput struct {
	Loss           int
	Phase          string
	AlternativeGap int
	PVPlies        int
	Sacrifice      bool
	Mate           int // non-zero when this move delivers checkmate, not when the opponent has a forced mate
	Forced         bool
	Doomed         bool
	Book           bool
	Advantage      int // mover-perspective evaluation after the move, used for Brilliant
}

// moverCPLoss converts White-perspective evaluations into the centipawn loss
// suffered by the side that made the move. A checkmating or forced move is
// handled by the caller, which forces the loss to zero.
func moverCPLoss(beforeWhite, afterWhite int, mover chess.Color) int {
	loss := beforeWhite - afterWhite
	if mover == chess.Black {
		loss = afterWhite - beforeWhite
	}
	if loss < 0 {
		return 0
	}
	return loss
}

// classificationEvalCP maps a mate score onto a large centipawn value so a
// forced mate is never compared against an ordinary centipawn evaluation.
func classificationEvalCP(cp, mate int) int {
	if mate > 0 {
		return 10000
	}
	if mate < 0 {
		return -10000
	}
	return cp
}

func classifyMoveV2(in ClassificationInput) string {
	// Book and forced moves, and delivered checkmate, are never tactical badges.
	if in.Mate != 0 {
		return "Best"
	}
	if in.Forced {
		return "Forced"
	}
	if in.Book {
		return "Book"
	}
	// When the position was already lost and every legal move stays lost, a
	// survival move is at most an inaccuracy, never a blunder.
	if in.Doomed && in.Loss > 45 {
		return "Inaccuracy"
	}
	// Brilliant requires a material sacrifice that keeps at least equality,
	// a multi-ply forced line, and alternatives at least 150 cp worse.
	if in.Phase != "opening" && in.Sacrifice && in.Loss <= 15 && in.Advantage >= 0 &&
		in.AlternativeGap >= 150 && in.PVPlies >= 3 {
		return "Brilliant"
	}
	switch {
	case in.Loss <= 15:
		return "Best"
	case in.Loss <= 45:
		return "Good"
	case in.Loss <= 110:
		return "Inaccuracy"
	case in.Loss <= 250:
		return "Mistake"
	default:
		return "Blunder"
	}
}

func classifyMove(loss int) string {
	return classifyMoveV2(ClassificationInput{Loss: loss, Phase: "endgame", PVPlies: 1})
}

func gamePhase(p *chess.Position) string {
	minor := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 || p.Board[sq] == chess.Empty {
			continue
		}
		t := localPieceType(p.Board[sq])
		if t != chess.Pawn && t != chess.King {
			minor++
		}
	}
	if minor <= 8 {
		return "endgame"
	}
	return "middlegame"
}

func localPieceType(pc chess.Piece) chess.Piece {
	if pc < 0 {
		return -pc
	}
	return pc
}

func localPieceValue(t chess.Piece) int {
	switch t {
	case chess.Pawn:
		return 100
	case chess.Knight:
		return 320
	case chess.Bishop:
		return 330
	case chess.Rook:
		return 500
	case chess.Queen:
		return 900
	default:
		return 20000
	}
}

func isSacrifice(p *chess.Position, m chess.Move) bool {
	if !m.Flags.Has(chess.FlagCapture) && !m.Flags.Has(chess.FlagEnPassant) {
		return false
	}
	victim := chess.Pawn
	if p.Board[m.To] != chess.Empty {
		victim = localPieceType(p.Board[m.To])
	}
	attacker := localPieceType(p.Board[m.From])
	return localPieceValue(attacker) > localPieceValue(victim)+100
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func pgnTag(pgn, key string) string {
	for _, line := range strings.Split(pgn, "\n") {
		line = strings.TrimSpace(line)
		prefix := "[" + key + " "
		if !strings.HasPrefix(line, prefix) {
			continue
		}
		parts := strings.SplitN(line, "\"", 3)
		if len(parts) >= 2 {
			return parts[1]
		}
	}
	return ""
}

// decisiveResult infers a game result from an explicit PGN tag or from a
// checkmate on the final move. Games without either stay unknown ("*") so a
// decisive archive entry is never silently reported as a draw.
func decisiveResult(pgn string, plies []AnalyzePly) (string, string) {
	result, reason := "", ""
	if tag := pgnTag(pgn, "Result"); tag == "1-0" || tag == "0-1" || tag == "1/2-1/2" {
		result = tag
		reason = pgnTag(pgn, "Termination")
	}
	if len(plies) > 0 {
		last := plies[len(plies)-1]
		if strings.HasSuffix(last.SAN, "#") {
			if last.Color == "w" {
				result = "1-0"
			} else {
				result = "0-1"
			}
			reason = "checkmate"
		}
	}
	if result == "" {
		return "*", reason
	}
	return result, reason
}

func accuracyFor(losses []int) float64 {
	if len(losses) == 0 {
		return 100
	}
	avg := 0
	for _, l := range losses {
		avg += l
	}
	avg /= len(losses)
	acc := 100.0 - float64(avg)/5.0
	if acc < 0 {
		acc = 0
	}
	if acc > 100 {
		acc = 100
	}
	return acc
}

// applyAnalysisVariant preserves the explicit variant when a custom FEN uses
// ordinary castling letters and therefore cannot carry that information alone.
func applyAnalysisVariant(pos *chess.Position, variant string) {
	v := chess.NormalizeVariant(variant)
	if v != string(chess.VariantStandard) && chess.NormalizeVariant(pos.Variant) == string(chess.VariantStandard) {
		pos.Variant = v
		pos.Hash = pos.ComputeHash()
	}
}

func analysisPositionResult(pos *chess.Position) (status, result, reason string) {
	status, result = "playing", "*"
	win := func(winner chess.Color, why string) (string, string, string) {
		if winner == chess.White {
			return "white_won", "1-0", why
		}
		return "black_won", "0-1", why
	}
	draw := func(why string) (string, string, string) { return "draw", "1/2-1/2", why }
	if chess.AtomicDraw(pos) {
		return draw("atomic double explosion")
	}
	if winner := chess.AtomicWinner(pos); winner != 0 {
		return win(winner, "king exploded")
	}
	if pos.IsKOTH() {
		if winner := pos.KOTHWinner(); winner != 0 {
			return win(winner, "king of the hill")
		}
	}
	if winner := chess.ThreeCheckResult(pos); winner != 0 {
		return win(winner, "three checks")
	}
	if pos.IsAntichess() {
		if winner := chess.AntichessWinner(pos); winner != 0 {
			return win(winner, "antichess material")
		}
		if pos.NoLegalMoves() {
			return win(pos.STM, "antichess stalemate")
		}
	} else if pos.NoLegalMoves() {
		if chess.InCheck(pos) {
			return win(pos.STM.Opponent(), "checkmate")
		}
		return draw("stalemate")
	}
	if pos.Halfmove >= chess.SeventyFiveMovePlies {
		return draw("seventy-five-move rule")
	}
	if pos.IsStandardChess() && chess.InsufficientMaterial(pos) {
		return draw("insufficient material")
	}
	return status, result, reason
}

func fillAnalysisMoveMetadata(resp *AnalysisMoveResponse, pos *chess.Position) {
	resp.FEN = pos.FEN()
	resp.Variant = chess.NormalizeVariant(pos.Variant)
	resp.Turn = colorName(pos.STM)
	resp.InCheck = chess.InCheck(pos)
	resp.Status, resp.Result, resp.ResultReason = analysisPositionResult(pos)
	resp.Book = bookInfoFor(pos)
	if resp.Variant == string(chess.VariantStandard) {
		if opening, ok := ai.LookupOpening(resp.FEN); ok {
			resp.EcoCode, resp.OpeningName = opening.Code, opening.Name
		}
	}
}

// handleAnalysisMove applies one move or a SAN/UCI sequence to a detached FEN
// so Studio and the interactive analysis board share exactly the same state.
func handleAnalysisMove(w http.ResponseWriter, r *http.Request) {
	var req AnalysisMoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "invalid JSON"})
		return
	}
	fen := strings.TrimSpace(req.FEN)
	pos := chess.NewGame()
	switch chess.NormalizeVariant(req.Variant) {
	case string(chess.VariantKOTH):
		pos = chess.NewKOTHGame()
	case string(chess.VariantAtomic):
		pos = chess.NewAtomicGame()
	case string(chess.VariantThreeCheck):
		pos = chess.NewThreeCheckGame()
	case string(chess.VariantChess960):
		pos = chess.Chess960StartPosition(518)
	case string(chess.VariantCrazyhouse):
		pos = chess.NewCrazyhouseGame()
	case string(chess.VariantAntichess):
		pos = chess.NewAntichessGame()
	}
	if fen != "" {
		p, err := chess.FromFEN(fen)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "invalid FEN: " + err.Error()})
			return
		}
		pos = p
	}
	applyAnalysisVariant(&pos, req.Variant)
	resp := AnalysisMoveResponse{OK: true, LegalMoves: make([]MoveJSON, 0, 64)}
	apply := func(token string) bool {
		mv, ok := matchMove(&pos, token)
		if !ok {
			return false
		}
		resp.SAN = chess.MoveToSAN(&pos, mv)
		resp.UCI = moveToUCI(mv)
		chess.MakeMove(&pos, mv)
		return true
	}
	switch {
	case len(req.Moves) > 0:
		if len(req.Moves) > 512 {
			writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "too many moves"})
			return
		}
		for i, token := range req.Moves {
			if !apply(token) {
				writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "illegal move at ply " + strconv.Itoa(i+1)})
				return
			}
		}
	case strings.TrimSpace(req.SAN) != "":
		if !apply(req.SAN) {
			writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "illegal move"})
			return
		}
	case req.From != "" || req.To != "":
		uci := strings.ToLower(strings.TrimSpace(req.From+req.To)) + strings.ToLower(req.Promo)
		if !apply(uci) {
			writeJSON(w, http.StatusBadRequest, AnalysisMoveResponse{Error: "illegal move"})
			return
		}
	}
	for _, m := range chess.GenerateLegalMoves(&pos) {
		move := MoveJSON{To: chess.SquareName(m.To), SAN: chess.MoveToSAN(&pos, m)}
		if m.IsDrop() {
			move.Drop = chess.PieceLetter(m.Promo)
		} else {
			move.From = chess.SquareName(m.From)
		}
		resp.LegalMoves = append(resp.LegalMoves, move)
	}
	fillAnalysisMoveMetadata(&resp, &pos)
	writeJSON(w, http.StatusOK, resp)
}

func handleAnalyzePosition(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req AnalyzePositionRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AnalyzePositionResponse{Error: "invalid JSON"})
		return
	}
	variant := chess.NormalizeVariant(req.Variant)
	fen := strings.TrimSpace(req.FEN)
	var pos chess.Position
	if fen != "" {
		p, err := chess.FromFEN(fen)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, AnalyzePositionResponse{Error: "invalid FEN: " + err.Error()})
			return
		}
		pos = p
	} else {
		switch variant {
		case string(chess.VariantKOTH):
			pos = chess.NewKOTHGame()
		case string(chess.VariantAtomic):
			pos = chess.NewAtomicGame()
		case string(chess.VariantThreeCheck):
			pos = chess.NewThreeCheckGame()
		case string(chess.VariantChess960):
			pos = chess.Chess960StartPosition(518)
		case string(chess.VariantCrazyhouse):
			pos = chess.NewCrazyhouseGame()
		case string(chess.VariantAntichess):
			pos = chess.NewAntichessGame()
		default:
			pos = chess.NewGame()
		}
	}
	applyAnalysisVariant(&pos, variant)
	budget := time.Duration(req.BudgetMS) * time.Millisecond
	if budget <= 0 {
		budget = 200 * time.Millisecond
	}
	if budget > 500*time.Millisecond {
		budget = 500 * time.Millisecond
	}
	result := ai.AnalyzePositionWithCancel(&pos, variant, req.MultiPV, budget, r.Context().Done())
	if len(result.Lines) == 0 {
		status, _, _ := analysisPositionResult(&pos)
		if status == "white_won" {
			result.MateIn = 1
		} else if status == "black_won" {
			result.MateIn = -1
		} else if status == "playing" {
			// A starved search must not masquerade as a genuine 0.0/m0 result.
			result.EvalCp = ai.EvaluatePosition(&pos).Centipawns
		}
	}
	writeJSON(w, http.StatusOK, AnalyzePositionResponse{
		OK: true, EvalCp: result.EvalCp, MateIn: result.MateIn, Depth: result.CompletedDepth, Lines: result.Lines,
		Tablebase: analysisTablebase(&pos), Book: bookInfoFor(&pos),
	})
}

func analysisTablebase(pos *chess.Position) *ai.TablebaseResult {
	if pos == nil || !pos.IsStandardChess() || pos.Variant == string(chess.VariantChess960) || pos.IsAtomic() {
		return nil
	}
	if ai.TablebaseSignature(pos) == "" {
		return nil
	}
	tb := ai.TablebaseProbe(pos, 400*time.Millisecond)
	if !tb.Supported {
		return nil
	}
	return &tb
}

// handleAnalysisGraph serves a whole evaluation line in one bounded request.
func handleAnalysisGraph(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var req AnalyzeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "invalid JSON"})
		return
	}
	result, status := analyzeGame(r, req)
	writeJSON(w, status, result)
}

func handleAnalyze(w http.ResponseWriter, r *http.Request) {
	if requestCanceled(w, r) {
		return
	}
	var req AnalyzeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, AnalyzeResponse{Error: "invalid JSON"})
		return
	}
	result, status := analyzeGame(r, req)
	writeJSON(w, status, result)
}

// Whole-game analysis is CPU-bound: four engine calls per ply. Cap concurrent
// requests and the total per-request wall budget so one client cannot saturate
// the process (SEC-05).
var analysisSemaphore = make(chan struct{}, 2)

const (
	maxAnalysisPlies  = 120
	maxAnalysisBudget = 30 * time.Millisecond
	maxAnalysisWall   = 4 * time.Second
)

// analyzeGame runs the classification analysis for both /api/analyze and
// /api/analyze/mistakes, returning the response and an HTTP status.
func analyzeGame(r *http.Request, req AnalyzeRequest) (AnalyzeResponse, int) {
	select {
	case analysisSemaphore <- struct{}{}:
		defer func() { <-analysisSemaphore }()
	default:
		return AnalyzeResponse{Error: "analysis busy"}, http.StatusTooManyRequests
	}
	deadline := time.Now().Add(maxAnalysisWall)
	truncated := false
	variant := chess.NormalizeVariant(req.Variant)
	fen := strings.TrimSpace(req.FEN)
	start := chess.NewGame()
	switch variant {
	case string(chess.VariantKOTH):
		start = chess.NewKOTHGame()
	case string(chess.VariantAtomic):
		start = chess.NewAtomicGame()
	case string(chess.VariantThreeCheck):
		start = chess.NewThreeCheckGame()
	case string(chess.VariantChess960):
		start = chess.Chess960StartPosition(518)
	case string(chess.VariantCrazyhouse):
		start = chess.NewCrazyhouseGame()
	case string(chess.VariantAntichess):
		start = chess.NewAntichessGame()
	}
	if fen != "" {
		p, err := chess.FromFEN(fen)
		if err != nil {
			return AnalyzeResponse{Error: "invalid FEN: " + err.Error()}, http.StatusBadRequest
		}
		start = p
	}
	applyAnalysisVariant(&start, variant)
	tokens := req.Moves
	if len(tokens) == 0 && req.PGN != "" {
		tokens = extractMovetext(req.PGN)
	}
	budget := time.Duration(req.BudgetMS) * time.Millisecond
	if budget <= 0 {
		budget = defaultAnalysisBudget
	}
	if budget > maxAnalysisBudget {
		budget = maxAnalysisBudget
	}
	if len(tokens) > maxAnalysisPlies {
		tokens = tokens[:maxAnalysisPlies]
		truncated = true
	}
	cfg := ai.Analysis
	cfg.TimeBudget = budget
	cfg.MaxDepth = 6

	pos := start.Clone()
	plies := make([]AnalyzePly, 0, len(tokens))
	var whiteLosses, blackLosses []int
	for i, tok := range tokens {
		if time.Now().After(deadline) || r.Context().Err() != nil {
			truncated = true
			break
		}
		mv, ok := matchMove(&pos, tok)
		if !ok {
			return AnalyzeResponse{Error: "illegal move at ply " + strconv.Itoa(i+1) + ": " + tok}, http.StatusBadRequest
		}
		prevFEN := pos.FEN()
		san := chess.MoveToSAN(&pos, mv)
		uci := moveToUCI(mv)
		mover := pos.STM
		phase := "opening"
		if i >= 8 {
			phase = gamePhase(&pos)
		}
		sacrifice := isSacrifice(&pos, mv)
		// An equal-or-favourable capture can never be a loss for the mover,
		// even when a starved search returns a noisy evaluation.
		goodCapture := false
		if pos.Board[mv.To] != chess.Empty {
			goodCapture = localPieceValue(localPieceType(pos.Board[mv.To])) >=
				localPieceValue(localPieceType(pos.Board[mv.From]))
		}
		legalMoves := len(chess.GenerateLegalMoves(&pos))
		beforeEval := evalPosition(&pos, cfg, budget, r.Context().Done())
		bestEvalWhite := classificationEvalCP(beforeEval.Centipawns, beforeEval.Mate)
		alternatives := ai.AnalyzePositionWithCancel(&pos, variant, 3, budget, r.Context().Done())
		gap, pvPlies := 0, 0
		bestAltUCI, bestAltSAN := "", ""
		if len(alternatives.Lines) > 0 {
			pvPlies = len(alternatives.Lines[0].PV)
			bestAltUCI = alternatives.Lines[0].Move
			bestAltSAN = alternatives.Lines[0].SAN
			if len(alternatives.Lines) > 1 {
				gap = absInt(alternatives.Lines[0].ScoreCp - alternatives.Lines[1].ScoreCp)
			}
		}
		book := false
		if i < 10 && variant == string(chess.VariantStandard) && absInt(bestEvalWhite) <= 250 {
			for _, om := range ai.OpeningMoves(prevFEN) {
				if om.UCI == uci {
					book = true
					break
				}
			}
		}
		chess.MakeMove(&pos, mv)
		curEval := evalPosition(&pos, cfg, budget, r.Context().Done())
		cur := curEval.Centipawns
		best := ai.SearchDetailed(pos, cfg, time.Now().Add(budget), r.Context().Done())
		bestUCI, bestSAN := "", ""
		if bm, ok := parseUCIMove(&pos, moveToUCI(best.Move)); ok {
			bestUCI = moveToUCI(bm)
			bestSAN = chess.MoveToSAN(&pos, bm)
		}
		afterWhite := classificationEvalCP(cur, curEval.Mate)
		loss := moverCPLoss(bestEvalWhite, afterWhite, mover)
		if loss < 5 {
			loss = 0
		}
		isMate := strings.HasSuffix(san, "#") || (pos.NoLegalMoves() && chess.InCheck(&pos))
		forced := legalMoves == 1
		if isMate || forced || book || goodCapture {
			loss = 0
		}
		bestMover := bestEvalWhite
		playedMover := afterWhite
		if mover == chess.Black {
			bestMover, playedMover = -bestEvalWhite, -afterWhite
		}
		doomed := bestMover <= -900 && playedMover <= -900 && !isMate && !forced
		mateFlag := 0
		if isMate {
			mateFlag = 1
		}
		classification := classifyMoveV2(ClassificationInput{
			Loss: loss, Phase: phase, AlternativeGap: gap,
			PVPlies: pvPlies, Sacrifice: sacrifice, Mate: mateFlag,
			Forced: forced, Doomed: doomed, Book: book, Advantage: playedMover,
		})
		if mover == chess.White {
			whiteLosses = append(whiteLosses, loss)
		} else {
			blackLosses = append(blackLosses, loss)
		}
		plies = append(plies, AnalyzePly{
			Ply: i + 1, Move: uci, SAN: san, Color: colorName(mover), FEN: pos.FEN(),
			PrevFEN:    prevFEN,
			Centipawns: cur, Mate: curEval.Mate,
			BestMoveUCI: bestUCI, BestMoveSAN: bestSAN,
			BestAltUCI: bestAltUCI, BestAltSAN: bestAltSAN,
			Classification: classification, Loss: loss, Phase: phase,
		})
	}
	result, resultReason := decisiveResult(req.PGN, plies)
	whiteAccuracy := accuracyFor(whiteLosses)
	blackAccuracy := accuracyFor(blackLosses)
	phases, missedWins, blunders, keyMoments := buildPostGameInsights(plies)
	return AnalyzeResponse{
		OK: true, Variant: variant, Plies: plies,
		WhiteAccuracy: whiteAccuracy, BlackAccuracy: blackAccuracy,
		Result: result, ResultReason: resultReason, Truncated: truncated,
		Phases: phases, MissedWins: missedWins, Blunders: blunders, KeyMoments: keyMoments,
		AccuracyIsEstimate: true,
		AccuracyNote:       "Doğruluk ve kritik an değerlendirmeleri sınırlı derinlikteki motor analizine dayanan tahminlerdir; nesnel beceri ölçümü değildir.",
		ReviewMistakesURL:  "/api/analyze/mistakes",
	}, http.StatusOK
}

func moveToUCI(m chess.Move) string {
	if m.IsDrop() {
		return chess.PieceLetter(m.Promo) + "@" + chess.SquareName(m.To)
	}
	s := chess.SquareName(m.From) + chess.SquareName(m.To)
	switch m.Promo {
	case chess.Queen:
		s += "q"
	case chess.Rook:
		s += "r"
	case chess.Bishop:
		s += "b"
	case chess.Knight:
		s += "n"
	}
	return s
}

// evalPosition always returns a White-perspective evaluation. ai.Analyze
// already normalises the search score through FromScore; keeping the full
// Evaluation lets callers report mate signs as well as centipawns.
func evalPosition(p *chess.Position, cfg ai.Level, budget time.Duration, cancel <-chan struct{}) ai.Evaluation {
	ev, _ := ai.Analyze(*p, cfg, time.Now().Add(budget), cancel)
	return ev
}
