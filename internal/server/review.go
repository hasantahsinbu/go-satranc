package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

const (
	gameReviewSchemaVersion = 1
	reviewEngineVersion     = "go-satranc-review-v1"
	reviewPerPlyBudget      = 40 * time.Millisecond
	reviewOverallBudget     = 6 * time.Second
	reviewSearchDepth       = 1
	maxReviewPlies          = 600
)

var reviewGameID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// GameReviewEvaluation is always White-relative. Win probability uses
// 100/(1+exp(-cp/400)); a forced mate for White is 100 and for Black is 0.
// Terminal draws are exactly 50. The mover-specific values are derived from
// the same White-relative score, never from a second side-to-move evaluation.
type GameReviewEvaluation struct {
	Centipawns     int     `json:"centipawns"`
	Mate           int     `json:"mate"`
	Depth          int     `json:"depth"`
	WhiteWinChance float64 `json:"whiteWinChance"`
}

type GameReviewPly struct {
	Ply               int                  `json:"ply"`
	Color             string               `json:"color"`
	PreFEN            string               `json:"preFen"`
	PostFEN           string               `json:"postFen"`
	PlayedUCI         string               `json:"playedUci"`
	PlayedSAN         string               `json:"playedSan"`
	BestMoveUCI       string               `json:"bestMoveUci,omitempty"`
	BestMoveSAN       string               `json:"bestMoveSan,omitempty"`
	Before            GameReviewEvaluation `json:"before"`
	After             GameReviewEvaluation `json:"after"`
	MoverBeforeChance float64              `json:"moverBeforeChance"`
	MoverAfterChance  float64              `json:"moverAfterChance"`
	WinChanceLoss     float64              `json:"winChanceLoss"`
	Classification    string               `json:"classification"`
	Terminal          bool                 `json:"terminal,omitempty"`
	SearchUnavailable bool                 `json:"searchUnavailable,omitempty"`
}

type GameReviewSummary struct {
	WhiteAccuracy *float64       `json:"whiteAccuracy"`
	BlackAccuracy *float64       `json:"blackAccuracy"`
	WhiteMoves    int            `json:"whiteMoves"`
	BlackMoves    int            `json:"blackMoves"`
	Counts        map[string]int `json:"counts"`
}

type GameReviewEngine struct {
	Name            string `json:"name"`
	SchemaVersion   int    `json:"schemaVersion"`
	MaxDepth        int    `json:"maxDepth"`
	PerPlyBudgetMS  int64  `json:"perPlyBudgetMs"`
	OverallBudgetMS int64  `json:"overallBudgetMs"`
}

type GameReview struct {
	SchemaVersion int               `json:"schemaVersion"`
	GameID        string            `json:"gameId"`
	Revision      string            `json:"revision"`
	Variant       string            `json:"variant"`
	Result        string            `json:"result"`
	InitialFEN    string            `json:"initialFen"`
	PGN           string            `json:"pgn"`
	Engine        GameReviewEngine  `json:"engine"`
	Plies         []GameReviewPly   `json:"plies"`
	Summary       GameReviewSummary `json:"summary"`
	CreatedAt     time.Time         `json:"createdAt"`
}

// reviewJob is written by its worker goroutine and read by HTTP
// handlers. status/review/err are guarded by mu (MINIPRO-4): previously
// handlers read them with no synchronisation after currentReviewJob
// released reviewsMu, racing the worker's writes. revision/cancel/done
// are immutable after publication in startReview.
type reviewJob struct {
	mu       sync.Mutex
	revision string
	status   string
	review   *GameReview
	err      string
	cancel   context.CancelFunc
	done     chan struct{}
}

func (j *reviewJob) fail(err string) {
	j.mu.Lock()
	j.status, j.err = "failed", err
	j.mu.Unlock()
}

func (j *reviewJob) complete(review *GameReview) {
	j.mu.Lock()
	j.status, j.review = "complete", review
	j.mu.Unlock()
}

func (j *reviewJob) snapshot() (status string, review *GameReview, err string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status, j.review, j.err
}

type GameReviewResponse struct {
	OK        bool        `json:"ok"`
	Status    string      `json:"status"`
	GameID    string      `json:"gameId,omitempty"`
	Revision  string      `json:"revision,omitempty"`
	Review    *GameReview `json:"review,omitempty"`
	Error     string      `json:"error,omitempty"`
	Retryable bool        `json:"retryable,omitempty"`
}

type reviewGameData struct {
	id         string
	initialFEN string
	variant    string
	moves      []chess.Move
	sans       []string
	result     chess.Result
	pgn        string
	ownerID    string
	whiteID    string
	blackID    string
}

func (g *Game) reviewDataLocked() reviewGameData {
	return reviewGameData{
		id: g.ID, initialFEN: g.initialFEN, variant: chess.NormalizeVariant(g.pos.Variant),
		moves: append([]chess.Move(nil), g.history...), sans: append([]string(nil), g.san...),
		result: g.result, pgn: g.pgnLocked(), ownerID: g.ownerID, whiteID: g.whiteID, blackID: g.blackID,
	}
}

func gameReviewRevision(data reviewGameData) string {
	h := sha256.New()
	fmt.Fprintf(h, "review=%d;engine=%s;game=%s;variant=%s;initial=%s;result=%s;", gameReviewSchemaVersion,
		reviewEngineVersion, data.id, data.variant, data.initialFEN, chess.ResultString(data.result))
	for i, mv := range data.moves {
		fmt.Fprintf(h, "%d:%s:%s;", i+1, moveToUCI(mv), data.sans[i])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func reviewIdentity(r *http.Request, mgr *Manager) string {
	explicit := r.URL.Query().Get("sessionToken")
	if identity := IdentityFromToken(mgr.Sessions(), gameRequestToken(r, explicit)); identity != "" {
		return identity
	}
	// A legacy seat token may be presented after rooms were evicted/restarted.
	// It cannot cancel a still-valid account/guest session cookie.
	return IdentityFromToken(mgr.Sessions(), gameRequestToken(r, ""))
}

func authorizeReview(identity string, data reviewGameData) bool {
	if identity == "" {
		return false
	}
	if data.whiteID != "" && data.whiteID == identity || data.blackID != "" && data.blackID == identity {
		return true
	}
	// Legacy single-player records can predate WhiteID/BlackID persistence.
	return data.whiteID == "" && data.blackID == "" && data.ownerID == identity
}

func (m *Manager) reviewGame(id string) (*Game, error) {
	if g, ok := m.Get(id); ok {
		return g, nil
	}
	if m.store == nil {
		return nil, errors.New("game not found")
	}
	rec, found, err := m.store.GetGame(id)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, errors.New("game not found")
	}
	return restoreGameRecord(rec, m.store)
}

func decodeCompletedReviewEvent(ev storage.GameEvent, revision string) *GameReview {
	if ev.Type != "review.complete" || ev.Payload == "" {
		return nil
	}
	var review GameReview
	if json.Unmarshal([]byte(ev.Payload), &review) != nil || review.SchemaVersion != gameReviewSchemaVersion {
		return nil
	}
	if revision != "" && review.Revision != revision {
		return nil
	}
	return &review
}

func (m *Manager) persistedReview(gameID, revision string) *GameReview {
	if m.store == nil {
		return nil
	}
	events, err := m.store.GameEvents(gameID)
	if err != nil {
		return nil
	}
	for i := len(events) - 1; i >= 0; i-- {
		if review := decodeCompletedReviewEvent(events[i], revision); review != nil {
			return review
		}
	}
	return nil
}

func (m *Manager) currentReviewJob(revision string) *reviewJob {
	m.reviewsMu.Lock()
	defer m.reviewsMu.Unlock()
	return m.reviews[revision]
}

func reviewResponseFromJob(gameID string, job *reviewJob) GameReviewResponse {
	if job == nil {
		return GameReviewResponse{OK: true, Status: "pending", GameID: gameID}
	}
	status, review, jobErr := job.snapshot()
	resp := GameReviewResponse{OK: status != "failed", Status: status, GameID: gameID, Revision: job.revision}
	if status == "complete" {
		resp.Review = review
	}
	if status == "failed" {
		resp.Error = jobErr
		resp.Retryable = true
	}
	return resp
}

func handleGameReview(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := strings.TrimSuffix(strings.TrimPrefix(r.URL.Path, "/api/game/"), "/review")
	if !reviewGameID.MatchString(id) {
		writeJSON(w, http.StatusBadRequest, GameReviewResponse{Status: "failed", Error: "invalid game id"})
		return
	}
	g, err := mgr.reviewGame(id)
	if err != nil {
		writeJSON(w, http.StatusNotFound, GameReviewResponse{Status: "failed", Error: "game not found"})
		return
	}
	g.mu.Lock()
	data := g.reviewDataLocked()
	g.mu.Unlock()
	identity := reviewIdentity(r, mgr)
	if room := mgr.Rooms().RoomForGame(id); room != nil {
		room.mu.Lock()
		if seat := seatByTokenLocked(room, gameRequestToken(r, r.URL.Query().Get("sessionToken"))); seat != nil {
			identity = seat.Identity
			if identity == "" {
				identity = seat.ID
			}
		}
		room.mu.Unlock()
	}
	if !authorizeReview(identity, data) {
		writeJSON(w, http.StatusForbidden, GameReviewResponse{Status: "failed", GameID: id, Error: "participant credential required"})
		return
	}
	if !data.result.Over {
		writeJSON(w, http.StatusConflict, GameReviewResponse{Status: "failed", GameID: id, Error: "game is not complete"})
		return
	}
	if len(data.moves) > maxReviewPlies {
		writeJSON(w, http.StatusUnprocessableEntity, GameReviewResponse{Status: "failed", GameID: id, Error: "game exceeds review ply limit", Retryable: false})
		return
	}
	revision := gameReviewRevision(data)
	if requested := strings.TrimSpace(r.URL.Query().Get("revision")); requested != "" && requested != revision {
		writeJSON(w, http.StatusConflict, GameReviewResponse{Status: "failed", GameID: id, Revision: revision, Error: "stale game revision", Retryable: true})
		return
	}
	if review := mgr.persistedReview(id, revision); review != nil {
		writeJSON(w, http.StatusOK, GameReviewResponse{OK: true, Status: "complete", GameID: id, Revision: revision, Review: review})
		return
	}
	if r.Method == http.MethodDelete {
		if job := mgr.currentReviewJob(revision); job != nil && job.cancel != nil {
			job.cancel()
		}
		writeJSON(w, http.StatusOK, GameReviewResponse{OK: true, Status: "pending", GameID: id, Revision: revision})
		return
	}
	if job := mgr.currentReviewJob(revision); job != nil {
		jobStatus, _, _ := job.snapshot()
		if r.Method == http.MethodGet || jobStatus != "failed" {
			status := http.StatusOK
			if jobStatus == "running" || jobStatus == "pending" {
				status = http.StatusAccepted
			}
			writeJSON(w, status, reviewResponseFromJob(id, job))
			return
		}
	}
	if r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, GameReviewResponse{OK: true, Status: "pending", GameID: id, Revision: revision})
		return
	}
	job := mgr.startReview(data, revision, identity)
	writeJSON(w, http.StatusAccepted, reviewResponseFromJob(id, job))
}

func (m *Manager) startReview(data reviewGameData, revision string, reviewers ...string) *reviewJob {
	owner := data.ownerID
	if len(reviewers) > 0 && reviewers[0] != "" {
		owner = reviewers[0]
	}
	m.reviewsMu.Lock()
	if existing := m.reviews[revision]; existing != nil {
		// Lock order reviewsMu -> job.mu; the worker never takes
		// reviewsMu while holding job.mu, so this cannot invert.
		if status, _, _ := existing.snapshot(); status != "failed" {
			m.reviewsMu.Unlock()
			return existing
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &reviewJob{revision: revision, status: "running", cancel: cancel, done: make(chan struct{})}
	m.reviews[revision] = job
	m.reviewsWG.Add(1)
	m.reviewsMu.Unlock()
	go func() {
		defer m.reviewsWG.Done()
		defer close(job.done)
		review, err := generateGameReview(ctx, data, revision)
		if err != nil {
			job.fail(err.Error())
			return
		}
		if m.store != nil {
			payload, marshalErr := json.Marshal(review)
			if marshalErr != nil {
				job.fail("could not encode review")
				return
			}
			if persistErr := m.store.AppendGameEvent(storage.GameEvent{
				GameID: data.id, Type: "review.complete", Payload: string(payload), CreatedAt: time.Now().UTC(),
			}); persistErr != nil {
				job.fail("could not persist review")
				return
			}
		}
		job.complete(review)
		// Puzzle generation starts strictly after review.complete is durable,
		// and is tracked by the same wait group so shutdown joins it.
		m.startPuzzleGeneration(ctx, data, review, owner)
	}()
	return job
}

// startPuzzleGeneration queues the bounded post-review generator. At most two
// generators run concurrently; cancellation and WaitGroup joining are shared
// with the review workers so shutdown never leaves a writer after store close.
func (m *Manager) startPuzzleGeneration(ctx context.Context, data reviewGameData, review *GameReview, owner string) {
	if m == nil || m.Store() == nil || owner == "" || review == nil {
		return
	}
	if m.generatedSlots == nil {
		return
	}
	m.reviewsWG.Add(1)
	go func() {
		defer m.reviewsWG.Done()
		select {
		case m.generatedSlots <- struct{}{}:
			defer func() { <-m.generatedSlots }()
		case <-ctx.Done():
			return
		}
		records := detectGeneratedPuzzles(ctx, data, review, owner)
		if ctx.Err() != nil || len(records) == 0 {
			return
		}
		persistGeneratedPuzzles(ctx, m, owner, records)
	}()
}

var gameReviewSearch = func(pos chess.Position, cfg ai.Level, deadline time.Time, cancel <-chan struct{}) (ai.Evaluation, ai.SearchResult) {
	return ai.Analyze(pos, cfg, deadline, cancel)
}

func reviewWinProbability(cp, mate int) float64 {
	if mate > 0 {
		return 100
	}
	if mate < 0 {
		return 0
	}
	// Clamp only the exponent input. The mathematical result remains strictly
	// inside 0..100 for finite centipawn scores; forced mates are exact 0/100.
	cp = max(-100000, min(100000, cp))
	value := 100 / (1 + math.Exp(-float64(cp)/400))
	return math.Round(value*1000) / 1000
}

func reviewEvaluation(ev ai.Evaluation, depth int) GameReviewEvaluation {
	return GameReviewEvaluation{Centipawns: ev.Centipawns, Mate: ev.Mate, Depth: depth, WhiteWinChance: reviewWinProbability(ev.Centipawns, ev.Mate)}
}

func staticReviewEvaluation(pos *chess.Position) GameReviewEvaluation {
	if winner := chess.VariantWinner(pos); winner != 0 {
		mate := -1
		if winner == chess.White {
			mate = 1
		}
		return reviewEvaluation(ai.Evaluation{Mate: mate}, 0)
	}
	if chess.AtomicDraw(pos) {
		return reviewEvaluation(ai.Evaluation{}, 0)
	}
	if pos.NoLegalMoves() {
		if chess.InCheck(pos) {
			mate := 1
			if pos.STM == chess.White {
				mate = -1
			}
			return reviewEvaluation(ai.Evaluation{Mate: mate}, 0)
		}
		return reviewEvaluation(ai.Evaluation{}, 0)
	}
	return reviewEvaluation(ai.EvaluatePosition(pos), 0)
}

func searchReviewPosition(ctx context.Context, pos *chess.Position, deadline time.Time) (GameReviewEvaluation, chess.Move, bool, error) {
	if err := ctx.Err(); err != nil {
		return GameReviewEvaluation{}, chess.Move{}, false, err
	}
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return GameReviewEvaluation{}, chess.Move{}, false, context.DeadlineExceeded
	}
	budget := min(reviewPerPlyBudget, remaining)
	cfg := ai.Analysis
	cfg.MaxDepth = reviewSearchDepth
	cfg.TimeBudget = budget
	ev, result := gameReviewSearch(*pos, cfg, time.Now().Add(budget), ctx.Done())
	if err := ctx.Err(); err != nil {
		return GameReviewEvaluation{}, chess.Move{}, false, err
	}
	if result.Depth == 0 && (pos.NoLegalMoves() || chess.VariantWinner(pos) != 0 || chess.AtomicDraw(pos)) {
		return staticReviewEvaluation(pos), result.Move, true, nil
	}
	// Publishing a mixture of partial depths would make a cached review depend
	// on machine load. Fail retryably unless every non-terminal search reaches
	// the schema's fixed depth.
	if result.Depth < reviewSearchDepth {
		return GameReviewEvaluation{}, chess.Move{}, false, fmt.Errorf("engine search reached depth %d of %d", result.Depth, reviewSearchDepth)
	}
	return reviewEvaluation(ev, result.Depth), result.Move, true, nil
}

func moverChance(whiteChance float64, mover chess.Color) float64 {
	if mover == chess.Black {
		return 100 - whiteChance
	}
	return whiteChance
}

func reviewClassification(loss float64, played, best chess.Move, pre, post *chess.Position, before, after GameReviewEvaluation, mover chess.Color) string {
	if post.NoLegalMoves() && chess.InCheck(post) || chess.VariantWinner(post) == mover {
		return "Great !"
	}
	moverAfter := after.WhiteWinChance
	if mover == chess.Black {
		moverAfter = 100 - moverAfter
	}
	// Brilliant requires a genuine sacrifice, the engine's selected move, a
	// non-opening position, and a non-losing outcome. Merely improving an eval
	// can therefore never earn the label.
	if played == best && gamePhase(pre) != "opening" && isSacrifice(pre, played) && moverAfter >= 50 && after.Depth >= reviewSearchDepth {
		return "Brilliant !!"
	}
	if played == best && loss <= 0.75 {
		return "Great !"
	}
	switch {
	case loss <= 2:
		return "Good"
	case loss <= 6:
		return "Inaccuracy ?!"
	case loss <= 15:
		return "Mistake ?"
	default:
		return "Blunder ??"
	}
}

func roundedReviewFloat(v float64) float64 { return math.Round(v*100) / 100 }

func accuracyFromWinLoss(losses []float64) *float64 {
	if len(losses) == 0 {
		return nil
	}
	total := 0.0
	for _, loss := range losses {
		// A 40-point win-probability collapse yields zero accuracy for that
		// move; smaller losses decay linearly and are clamped before averaging.
		total += max(0, 100-2.5*loss)
	}
	value := roundedReviewFloat(total / float64(len(losses)))
	return &value
}

func generateGameReview(ctx context.Context, data reviewGameData, revision string) (*GameReview, error) {
	ctx, cancel := context.WithTimeout(ctx, reviewOverallBudget)
	defer cancel()
	start, err := chess.FromFEN(data.initialFEN)
	if err != nil {
		return nil, fmt.Errorf("invalid initial position")
	}
	if data.variant != string(chess.VariantStandard) {
		start.Variant = data.variant
		start.Hash = start.ComputeHash()
	}
	pos := start.Clone()
	plies := make([]GameReviewPly, 0, len(data.moves))
	counts := map[string]int{
		"Brilliant !!": 0, "Great !": 0, "Good": 0,
		"Inaccuracy ?!": 0, "Mistake ?": 0, "Blunder ??": 0,
	}
	var whiteLosses, blackLosses []float64
	deadline := time.Now().Add(reviewOverallBudget - 20*time.Millisecond)
	for i, played := range data.moves {
		legal := false
		for _, candidate := range chess.GenerateLegalMoves(&pos) {
			if candidate == played {
				legal = true
				break
			}
		}
		if !legal {
			return nil, fmt.Errorf("illegal move at ply %d", i+1)
		}
		pre := pos.Clone()
		mover := pos.STM
		before, best, beforeSearched, searchErr := searchReviewPosition(ctx, &pre, deadline)
		if searchErr != nil {
			return nil, fmt.Errorf("review search failed before completion: %w", searchErr)
		}
		bestUCI, bestSAN := "", ""
		if best != (chess.Move{}) {
			valid := false
			for _, candidate := range chess.GenerateLegalMoves(&pre) {
				if candidate == best {
					valid = true
					break
				}
			}
			if valid {
				bestUCI, bestSAN = moveToUCI(best), chess.MoveToSAN(&pre, best)
			}
		}
		chess.MakeMove(&pos, played)
		post := pos.Clone()
		after, _, afterSearched, searchErr := searchReviewPosition(ctx, &post, deadline)
		if searchErr != nil {
			return nil, fmt.Errorf("review search failed before completion: %w", searchErr)
		}
		beforeChance := moverChance(before.WhiteWinChance, mover)
		afterChance := moverChance(after.WhiteWinChance, mover)
		loss := roundedReviewFloat(max(0, beforeChance-afterChance))
		classification := reviewClassification(loss, played, best, &pre, &post, before, after, mover)
		counts[classification]++
		if mover == chess.White {
			whiteLosses = append(whiteLosses, loss)
		} else {
			blackLosses = append(blackLosses, loss)
		}
		plies = append(plies, GameReviewPly{
			Ply: i + 1, Color: colorName(mover), PreFEN: pre.FEN(), PostFEN: post.FEN(),
			PlayedUCI: moveToUCI(played), PlayedSAN: data.sans[i], BestMoveUCI: bestUCI, BestMoveSAN: bestSAN,
			Before: before, After: after, MoverBeforeChance: roundedReviewFloat(beforeChance),
			MoverAfterChance: roundedReviewFloat(afterChance), WinChanceLoss: loss,
			Classification: classification, Terminal: post.NoLegalMoves() || chess.VariantWinner(&post) != 0 || chess.AtomicDraw(&post),
			SearchUnavailable: !beforeSearched || !afterSearched,
		})
	}
	review := &GameReview{
		SchemaVersion: gameReviewSchemaVersion, GameID: data.id, Revision: revision, Variant: data.variant,
		Result: chess.ResultString(data.result), InitialFEN: data.initialFEN, PGN: data.pgn,
		Engine: GameReviewEngine{Name: reviewEngineVersion, SchemaVersion: gameReviewSchemaVersion, MaxDepth: reviewSearchDepth,
			PerPlyBudgetMS: reviewPerPlyBudget.Milliseconds(), OverallBudgetMS: reviewOverallBudget.Milliseconds()},
		Plies: plies, Summary: GameReviewSummary{
			WhiteAccuracy: accuracyFromWinLoss(whiteLosses), BlackAccuracy: accuracyFromWinLoss(blackLosses),
			WhiteMoves: len(whiteLosses), BlackMoves: len(blackLosses), Counts: counts,
		}, CreatedAt: time.Now().UTC(),
	}
	return review, nil
}

func sortedReviewMistakes(review *GameReview) []GameReviewPly {
	if review == nil {
		return []GameReviewPly{}
	}
	out := make([]GameReviewPly, 0)
	for _, ply := range review.Plies {
		switch ply.Classification {
		case "Inaccuracy ?!", "Mistake ?", "Blunder ??":
			out = append(out, ply)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Ply < out[j].Ply })
	return out
}
