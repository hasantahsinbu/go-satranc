package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

func requestCanceled(w http.ResponseWriter, r *http.Request) bool {
	if r.Context().Err() == nil {
		return false
	}
	writeJSON(w, 499, APIError{Error: "request cancelled"})
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// IndexHandler serves the embedded single-page application at "/".
func IndexHandler(fsys fs.FS) http.HandlerFunc {
	var once sync.Once
	var page []byte
	return func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		once.Do(func() {
			page, _ = fs.ReadFile(fsys, "web/index.html")
		})
		if len(page) == 0 {
			http.Error(w, "index.html not embedded", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	}
}

func decode(r *http.Request, v any) error {
	data, err := io.ReadAll(io.LimitReader(r.Body, MaxRequestBodySize+1))
	if err != nil {
		return err
	}
	if len(data) > MaxRequestBodySize {
		return errors.New("request body too large")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("unexpected trailing JSON")
		}
		return err
	}
	return nil
}

const gameGuestCookieName = "gs_game_guest"

func gameRequestToken(r *http.Request, explicit string) string {
	if token := strings.TrimSpace(explicit); token != "" {
		return token
	}
	if cookie, err := r.Cookie(sessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		return strings.TrimSpace(cookie.Value)
	}
	if cookie, err := r.Cookie(gameGuestCookieName); err == nil {
		return strings.TrimSpace(cookie.Value)
	}
	return ""
}

func setGameGuestCookie(w http.ResponseWriter, r *http.Request, token string) {
	// Secure follows requestIsHTTPS (TLS or a trusted proxy), never a bare
	// client-supplied X-Forwarded-Proto (MINIPRO-8).
	secure := requestIsHTTPS(r)
	http.SetCookie(w, &http.Cookie{ // #nosec G124 -- Secure is requestIsHTTPS(r), dynamic by design
		Name: gameGuestCookieName, Value: token, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteLaxMode, Secure: secure, MaxAge: int((24 * time.Hour) / time.Second),
	})
}

// ensureGameOwner keeps guest creation frictionless while binding every game
// to a server-issued identity. Supplied invalid credentials fail closed.
func ensureGameOwner(w http.ResponseWriter, r *http.Request, mgr *Manager) (string, bool) {
	if mgr.Sessions() == nil {
		return "", true // trusted in-process manager
	}
	if token := gameRequestToken(r, ""); token != "" {
		identity := IdentityFromToken(mgr.Sessions(), token)
		if identity == "" {
			writeJSON(w, http.StatusUnauthorized, APIError{Error: "invalid game owner credential"})
			return "", false
		}
		return identity, true
	}
	guestID, err := newSessionToken()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "could not issue guest identity"})
		return "", false
	}
	sess, err := mgr.Sessions().Issue("", "guest-"+guestID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, APIError{Error: "could not issue guest identity"})
		return "", false
	}
	setGameGuestCookie(w, r, sess.Token)
	return sess.GuestID, true
}

func authorizeGame(mgr *Manager, r *http.Request, g *Game, explicit string) bool {
	if mgr.Sessions() == nil {
		return true
	}
	if g == nil {
		return false
	}
	// ownerID is written under g.mu by setOwnerLocked/reset; read it
	// under the same lock instead of racing concurrent resets
	// (MINIPRO-4). All callers invoke authorizeGame without holding g.mu.
	g.mu.Lock()
	ownerID := g.ownerID
	g.mu.Unlock()
	if ownerID == "" {
		return false
	}
	return IdentityFromToken(mgr.Sessions(), gameRequestToken(r, explicit)) == ownerID
}

func normalize(s *Settings) {
	if s.Side == "" {
		s.Side = "white"
	}
	if s.Difficulty == "" {
		s.Difficulty = "medium"
	}
	if s.Persona == "" {
		s.Persona = ai.PersonaBalanced
	}
	// Numeric base/increment win when supplied; otherwise resolve a preset
	// alias. Legacy names remain valid for old clients.
	if s.BaseSeconds == 0 && s.IncrementSeconds == 0 {
		name := s.TimeControl
		if name == "" {
			name = "rapid10"
		}
		if base, inc, ok := presetSeconds(name); ok {
			s.BaseSeconds, s.IncrementSeconds = base, inc
		} else {
			s.BaseSeconds, s.IncrementSeconds = 600, 0
			name = "rapid10"
		}
		s.TimeControl = name
	}
	if s.BaseSeconds < 0 || s.BaseSeconds > 86400 {
		s.BaseSeconds = 600
	}
	if s.IncrementSeconds < 0 || s.IncrementSeconds > 600 {
		s.IncrementSeconds = 0
	}
	if s.DelaySeconds < 0 || s.DelaySeconds > 30 {
		s.DelaySeconds = 0
	}
	if s.DelayType != "bronstein" {
		s.DelayType = "fischer"
	}
	// Keep a human-readable alias for PGN/logging when the pair matches one.
	s.TimeControl = "custom"
	for _, name := range []string{"1+0", "3+0", "3+2", "5+0", "10+0", "15+10", "30+0", "casual"} {
		if base, inc, ok := presetSeconds(name); ok && base == s.BaseSeconds && inc == s.IncrementSeconds {
			s.TimeControl = name
			break
		}
	}
	if s.Side != "white" && s.Side != "black" && s.Side != "random" {
		s.Side = "white"
	}
	// Legacy levels and the six personality keys are both valid difficulties.
	if _, ok := ai.Profiles[s.Difficulty]; !ok {
		s.Difficulty = "medium"
	}
	if !chess.IsVariantValid(s.Variant) {
		s.Variant = string(chess.VariantStandard)
	} else {
		s.Variant = chess.NormalizeVariant(s.Variant)
	}
}

// APIHandler returns the JSON API multiplexer.
// APIHandler optionally accepts the server context so the rate-limiter
// janitor terminates with the server. Handlers built in tests use a plain
// context-free limiter and spawn no background goroutine.
func APIHandler(mgr *Manager, ctxs ...context.Context) http.Handler {
	limiter := newAPIRateLimiter(ctxs...)
	if len(ctxs) > 0 && ctxs[0] != nil {
		// Published once at construction, before serving begins (the
		// same startup-only pattern as SetStore); SSE handlers read it
		// via streamContext to exit on shutdown (MINIPRO-4).
		mgr.shutdownCtx = ctxs[0]
	}
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case (r.URL.Path == "/api/newgame" || r.URL.Path == "/api/new") && r.Method == http.MethodPost:
			handleNewGame(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/review") &&
			(r.Method == http.MethodGet || r.Method == http.MethodPost || r.Method == http.MethodDelete):
			handleGameReview(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/difficulty") && r.Method == http.MethodPatch:
			handleSetDifficulty(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/resign") && r.Method == http.MethodPost:
			handleGameResign(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/draw") && r.Method == http.MethodPost:
			handleGameOfferDraw(w, r, mgr)
		case r.URL.Path == "/api/move" && r.Method == http.MethodPost:
			handleMove(w, r, mgr)
		case r.URL.Path == "/api/state" && r.Method == http.MethodGet:
			handleState(w, r, mgr)
		case r.URL.Path == "/api/pgn" && r.Method == http.MethodGet:
			handlePGN(w, r, mgr)
		case r.URL.Path == "/api/eval" && r.Method == http.MethodGet:
			handleEval(w, r, mgr)
		case r.URL.Path == "/api/rematch" && r.Method == http.MethodPost:
			handleRematch(w, r, mgr)
		case r.URL.Path == "/api/abort" && r.Method == http.MethodPost:
			handleAbort(w, r, mgr)
		case r.URL.Path == "/api/claim" && r.Method == http.MethodPost:
			handleClaimDraw(w, r, mgr)
		case r.URL.Path == "/api/repertoire" && r.Method == http.MethodGet:
			handleRepertoireList(w, r, mgr)
		case r.URL.Path == "/api/repertoire" && r.Method == http.MethodPost:
			handleRepertoireSave(w, r, mgr)
		case r.URL.Path == "/api/repertoire/import" && r.Method == http.MethodPost:
			handleRepertoireImport(w, r, mgr)
		case r.URL.Path == "/api/repertoire/export" && r.Method == http.MethodGet:
			handleRepertoireExport(w, r, mgr)
		case r.URL.Path == "/api/repertoire/delete" && r.Method == http.MethodPost:
			handleRepertoireDelete(w, r, mgr)
		case r.URL.Path == "/api/repertoire/review" && r.Method == http.MethodPost:
			handleReviewSubmit(w, r, mgr)
		case r.URL.Path == "/api/repertoire/review" && r.Method == http.MethodGet:
			handleReviewList(w, r, mgr)
		case r.URL.Path == "/api/repertoire/hint" && r.Method == http.MethodGet:
			handleReviewHint(w, r, mgr)
		case r.URL.Path == "/api/tactics/motifs" && r.Method == http.MethodGet:
			handleTacticsMotifs(w, r, mgr)
		case r.URL.Path == "/api/tactics/puzzles" && r.Method == http.MethodGet:
			handleTacticsPuzzles(w, r, mgr)
		case r.URL.Path == "/api/tactics/result" && r.Method == http.MethodPost:
			handlePuzzleResult(w, r, mgr)
		case r.URL.Path == "/api/tactics/progress" && r.Method == http.MethodGet:
			handlePuzzleProgress(w, r, mgr)
		case r.URL.Path == "/api/study" && r.Method == http.MethodGet:
			handleStudyList(w, r, mgr)
		case r.URL.Path == "/api/study/get" && r.Method == http.MethodGet:
			handleStudyGet(w, r, mgr)
		case r.URL.Path == "/api/study" && r.Method == http.MethodPost:
			handleStudySave(w, r, mgr)
		case r.URL.Path == "/api/study/share" && r.Method == http.MethodPost:
			handleStudyShare(w, r, mgr)
		case r.URL.Path == "/api/study/shared" && r.Method == http.MethodGet:
			handleStudyShared(w, r, mgr)
		case r.URL.Path == "/api/study/delete" && r.Method == http.MethodPost:
			handleStudyDelete(w, r, mgr)
		case r.URL.Path == "/api/export" && r.Method == http.MethodGet:
			handleExport(w, r, mgr)
		case r.URL.Path == "/api/analytics" && r.Method == http.MethodGet:
			handleAnalytics(w, r, mgr)
		case r.URL.Path == "/api/progress" && r.Method == http.MethodGet:
			handleProgress(w, r, mgr)
		case r.URL.Path == "/api/personalities" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, PersonalitiesResponse{OK: true, Personalities: Personalities()})
		case r.URL.Path == "/api/personas" && r.Method == http.MethodGet:
			writeJSON(w, http.StatusOK, struct {
				OK       bool         `json:"ok"`
				Personas []BotPersona `json:"personas"`
			}{OK: true, Personas: append([]BotPersona(nil), botPersonas...)})
		case r.URL.Path == "/api/room/premove" && r.Method == http.MethodPost:
			handleRoomPremove(w, r, mgr, false)
		case r.URL.Path == "/api/room/premove/cancel" && r.Method == http.MethodPost:
			handleRoomPremove(w, r, mgr, true)
		case r.URL.Path == "/api/room/takeback" && r.Method == http.MethodPost:
			handleRoomTakeback(w, r, mgr)
		case r.URL.Path == "/api/room/spectator-eval" && r.Method == http.MethodPost:
			handleSpectatorEvalToggle(w, r, mgr)
		case r.URL.Path == "/api/room/spectator-eval" && r.Method == http.MethodGet:
			handleSpectatorEvalRead(w, r, mgr)
		case r.URL.Path == "/api/clipboard/import" && r.Method == http.MethodPost:
			handleClipboardImport(w, r)
		case r.URL.Path == "/api/traps" && r.Method == http.MethodPost:
			handleTrapNotes(w, r)
		case r.URL.Path == "/api/preferences" && r.Method == http.MethodPost:
			handlePlayerPrefs(w, r)
		case r.URL.Path == "/api/rematch/offer" && r.Method == http.MethodPost:
			handleRematchOfferAPI(w, r, mgr)
		case r.URL.Path == "/api/rematch/accept" && r.Method == http.MethodPost:
			handleRematchAcceptAPI(w, r, mgr)
		case r.URL.Path == "/api/rematch/decline" && r.Method == http.MethodPost:
			handleRematchDeclineAPI(w, r, mgr)
		case r.URL.Path == "/api/rematch/state" && r.Method == http.MethodGet:
			handleRematchStateAPI(w, r, mgr)
		case r.URL.Path == "/api/articles" && r.Method == http.MethodPost:
			handleArticleCreate(w, r, mgr)
		case r.URL.Path == "/api/articles" && r.Method == http.MethodGet:
			handleArticleList(w, r, mgr)
		case r.URL.Path == "/api/articles/get" && r.Method == http.MethodGet:
			handleArticleGet(w, r, mgr)
		case r.URL.Path == "/api/articles/update" && r.Method == http.MethodPost:
			handleArticleUpdate(w, r, mgr)
		case r.URL.Path == "/api/articles/delete" && r.Method == http.MethodPost:
			handleArticleDelete(w, r, mgr)
		case r.URL.Path == "/api/articles/bookmark" && r.Method == http.MethodPost:
			handleArticleReact(w, r, mgr, "bookmark")
		case r.URL.Path == "/api/articles/unbookmark" && r.Method == http.MethodPost:
			handleArticleReact(w, r, mgr, "unbookmark")
		case r.URL.Path == "/api/articles/upvote" && r.Method == http.MethodPost:
			handleArticleReact(w, r, mgr, "upvote")
		case r.URL.Path == "/api/articles/comment" && r.Method == http.MethodPost:
			handleArticleReact(w, r, mgr, "comment")
		case r.URL.Path == "/api/articles/comments" && r.Method == http.MethodGet:
			handleArticleComments(w, r, mgr)
		case r.URL.Path == "/api/articles/moderate" && r.Method == http.MethodPost:
			handleArticleModerate(w, r, mgr)
		case r.URL.Path == "/api/articles/moderation" && r.Method == http.MethodGet:
			handleArticleModerationQueue(w, r, mgr)
		case r.URL.Path == "/api/studio/parse" && r.Method == http.MethodPost:
			handleStudioParse(w, r)
		case r.URL.Path == "/api/analysis/save" && r.Method == http.MethodPost:
			handleAnalysisSave(w, r, mgr)
		case r.URL.Path == "/api/analysis/list" && r.Method == http.MethodGet:
			handleAnalysisList(w, r, mgr)
		case r.URL.Path == "/api/analysis/delete" && r.Method == http.MethodPost:
			handleAnalysisDelete(w, r, mgr)
		case r.URL.Path == "/api/backup/export" && r.Method == http.MethodGet:
			handleBackupExport(w, r, mgr)
		case r.URL.Path == "/api/backup/import" && r.Method == http.MethodPost:
			handleBackupImport(w, r, mgr)
		case r.URL.Path == "/api/h2h" && r.Method == http.MethodGet:
			handleHeadToHead(w, r, mgr)
		case r.URL.Path == "/api/leaderboard" && r.Method == http.MethodGet:
			handleLeaderboard(w, r, mgr)
		case r.URL.Path == "/api/challenge/create" && r.Method == http.MethodPost:
			handleChallengeCreate(w, r)
		case r.URL.Path == "/api/challenge/accept" && r.Method == http.MethodPost:
			handleChallengeAccept(w, r, mgr)
		case r.URL.Path == "/api/coach/threats" && r.Method == http.MethodPost:
			handleCoachThreats(w, r)
		case r.URL.Path == "/api/coach/refutation" && r.Method == http.MethodPost:
			handleCoachRefutation(w, r)
		case r.URL.Path == "/api/coach/curve" && r.Method == http.MethodPost:
			handleCoachCurve(w, r)
		case r.URL.Path == "/api/coach/turning-points" && r.Method == http.MethodPost:
			handleCoachTurningPoints(w, r)
		case r.URL.Path == "/api/coach/session" && r.Method == http.MethodPost:
			handleCoachSession(w, r)
		case r.URL.Path == "/api/lessons" && r.Method == http.MethodGet:
			handleLessonList(w, r)
		case r.URL.Path == "/api/lesson/step" && r.Method == http.MethodPost:
			handleLessonStep(w, r)
		case r.URL.Path == "/api/lesson/hint" && r.Method == http.MethodPost:
			handleLessonHint(w, r)
		case r.URL.Path == "/api/badges" && r.Method == http.MethodGet:
			handleBadgeCatalog(w, r)
		case r.URL.Path == "/api/badges/evaluate" && r.Method == http.MethodPost:
			handleBadgeEvaluate(w, r, mgr)
		case r.URL.Path == "/api/rush/start" && r.Method == http.MethodPost:
			handleRushStart(w, r, mgr)
		case r.URL.Path == "/api/rush/event" && r.Method == http.MethodPost:
			handleRushEvent(w, r, mgr)
		case r.URL.Path == "/api/rush/finish" && r.Method == http.MethodPost:
			handleRushFinish(w, r, mgr)
		case r.URL.Path == "/api/rush/state" && r.Method == http.MethodGet:
			handleRushState(w, r, mgr)
		case r.URL.Path == "/api/puzzle-code/encode" && r.Method == http.MethodPost:
			handlePuzzleCodeEncode(w, r)
		case r.URL.Path == "/api/puzzle-code/decode" && r.Method == http.MethodPost:
			handlePuzzleCodeDecode(w, r)
		case r.URL.Path == "/api/custom-puzzle" && r.Method == http.MethodPost:
			handleCustomPuzzleCreate(w, r, mgr)
		case r.URL.Path == "/api/custom-puzzle" && r.Method == http.MethodGet:
			handleCustomPuzzleList(w, r, mgr)
		case r.URL.Path == "/api/custom-puzzle/delete" && r.Method == http.MethodPost:
			handleCustomPuzzleDelete(w, r, mgr)
		case r.URL.Path == "/api/puzzles/random" && r.Method == http.MethodGet:
			handleRandomPuzzle(w, r, mgr)
		case r.URL.Path == "/api/puzzles/generated" && r.Method == http.MethodGet:
			handleGeneratedPuzzles(w, r, mgr)
		case r.URL.Path == "/api/puzzles/generated" && r.Method == http.MethodDelete:
			handleGeneratedPuzzleDelete(w, r, mgr)
		case r.URL.Path == "/api/puzzle/move" && r.Method == http.MethodPost:
			handlePuzzleMove(w, r, mgr)
		case r.URL.Path == "/api/puzzle/hint" && r.Method == http.MethodPost:
			handlePuzzleHint(w, r, mgr)
		case r.URL.Path == "/api/arenas" && r.Method == http.MethodGet:
			handleArenaList(w, r, mgr)
		case r.URL.Path == "/api/arena/create" && r.Method == http.MethodPost:
			handleArenaCreate(w, r, mgr)
		case r.URL.Path == "/api/arena/join" && r.Method == http.MethodPost:
			handleArenaJoin(w, r, mgr)
		case r.URL.Path == "/api/arena/state" && r.Method == http.MethodGet:
			handleArenaState(w, r, mgr)
		case r.URL.Path == "/api/arena/events" && r.Method == http.MethodGet:
			handleArenaEvents(w, r, mgr)
		case r.URL.Path == "/api/arena/seat" && r.Method == http.MethodPost:
			handleArenaSeat(w, r, mgr)
		case r.URL.Path == "/api/tournaments" && r.Method == http.MethodPost:
			handleTournamentCreate(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/tournaments/") && strings.HasSuffix(r.URL.Path, "/settings") && r.Method == http.MethodPost:
			handleTournamentSettings(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/tournaments/") && r.Method == http.MethodPost &&
			!strings.HasSuffix(r.URL.Path, "/settings"):
			handleTournamentAction(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/arenas/") && strings.HasSuffix(r.URL.Path, "/leave") && r.Method == http.MethodPost:
			handleArenaLeave(w, r, mgr)
		case r.URL.Path == "/api/editor/validate-fen" && r.Method == http.MethodPost:
			handleValidateFEN(w, r)
		case r.URL.Path == "/api/editor/start-from-fen" && r.Method == http.MethodPost:
			handleStartFromFEN(w, r, mgr)
		case r.URL.Path == "/api/analyze/graph" && r.Method == http.MethodPost:
			handleAnalysisGraph(w, r, mgr)
		case r.URL.Path == "/api/analyze" && r.Method == http.MethodPost:
			handleAnalyze(w, r)
		case r.URL.Path == "/api/analyze/position" && r.Method == http.MethodPost:
			handleAnalyzePosition(w, r)
		case r.URL.Path == "/api/analyze/mistakes" && r.Method == http.MethodPost:
			handleAnalyzeMistakes(w, r)
		case r.URL.Path == "/api/openings/lookup" && r.Method == http.MethodGet:
			handleOpeningsLookup(w, r)
		case r.URL.Path == "/api/opening/explorer" && r.Method == http.MethodGet:
			handleOpeningExplorer(w, r, mgr)
		case r.URL.Path == "/api/endgame/drills" && r.Method == http.MethodGet:
			handleEndgameDrills(w, r)
		case r.URL.Path == "/api/endgame/verify" && r.Method == http.MethodPost:
			handleEndgameVerify(w, r)
		case r.URL.Path == "/api/auth/register" && r.Method == http.MethodPost:
			handleAuthRegister(w, r, mgr)
		case r.URL.Path == "/api/auth/login" && r.Method == http.MethodPost:
			handleAuthLogin(w, r, mgr)
		case r.URL.Path == "/api/auth/me" && r.Method == http.MethodPost:
			handleAuthMe(w, r, mgr)
		case r.URL.Path == "/api/auth/logout" && r.Method == http.MethodPost:
			handleAuthLogout(w, r, mgr)
		case r.URL.Path == "/api/auth/oauth/providers" && r.Method == http.MethodGet:
			handleOAuthProviders(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/auth/oauth/") && r.Method == http.MethodGet:
			handleOAuthFlow(w, r, mgr)
		case r.URL.Path == "/api/logout" && r.Method == http.MethodPost:
			handleAuthLogout(w, r, mgr)
		case r.URL.Path == "/api/me" && r.Method == http.MethodGet:
			handleMe(w, r, mgr)
		case r.URL.Path == "/api/ratings/me" && r.Method == http.MethodPost:
			handleRatingsMe(w, r, mgr)
		case r.URL.Path == "/api/ratings" && r.Method == http.MethodGet:
			handleRatingsPublic(w, r, mgr)
		case r.URL.Path == "/api/matchmaking/join" && r.Method == http.MethodPost:
			handleMatchmakingJoin(w, r, mgr)
		case r.URL.Path == "/api/matchmaking/leave" && r.Method == http.MethodPost:
			handleMatchmakingLeave(w, r, mgr)
		case r.URL.Path == "/api/matchmaking/poll" && r.Method == http.MethodPost:
			handleMatchmakingPoll(w, r, mgr)
		case r.URL.Path == "/api/analysis/move" && r.Method == http.MethodPost:
			handleAnalysisMove(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/games/") && strings.HasSuffix(r.URL.Path, "/berserk") && r.Method == http.MethodPost:
			handleBerserk(w, r, mgr)
		case r.URL.Path == "/api/config" && r.Method == http.MethodGet:
			handleConfig(w, r, mgr)
		case r.URL.Path == "/api/tv/featured" && r.Method == http.MethodGet:
			handleTVFeatured(w, r, mgr)
		case r.URL.Path == "/api/tv/events" && r.Method == http.MethodGet:
			handleTVEvents(w, r, mgr)
		case r.URL.Path == "/api/tv/reaction" && r.Method == http.MethodPost:
			handleTVReaction(w, r, mgr)
		case r.URL.Path == "/api/metrics" && r.Method == http.MethodGet:
			handleMetrics(w, r, mgr)
		case r.URL.Path == "/api/ably-token" && r.Method == http.MethodGet:
			handleAblyToken(w, r, mgr)
		case r.URL.Path == "/api/room/create" && r.Method == http.MethodPost:
			handleRoomCreate(w, r, mgr)
		case r.URL.Path == "/api/room/join" && r.Method == http.MethodPost:
			handleRoomJoin(w, r, mgr)
		case r.URL.Path == "/api/room/start" && r.Method == http.MethodPost:
			handleRoomStart(w, r, mgr)
		case r.URL.Path == "/api/room/move" && r.Method == http.MethodPost:
			handleRoomMove(w, r, mgr)
		case r.URL.Path == "/api/room/action" && r.Method == http.MethodPost:
			handleRoomAction(w, r, mgr)
		case r.URL.Path == "/api/room/ping" && r.Method == http.MethodPost:
			handleRoomPing(w, r, mgr)
		case r.URL.Path == "/api/room/reclaim" && r.Method == http.MethodPost:
			handleRoomReclaim(w, r, mgr)
		case r.URL.Path == "/api/room/signal" && r.Method == http.MethodPost:
			handleRoomSignal(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/rooms/") && strings.HasSuffix(r.URL.Path, "/leave") && r.Method == http.MethodPost:
			handleRoomLeave(w, r, mgr)
		case r.URL.Path == "/api/room/state" && r.Method == http.MethodGet:
			handleRoomState(w, r, mgr)
		case r.URL.Path == "/api/rooms" && r.Method == http.MethodGet:
			handleLobbyList(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/rooms/") && strings.HasSuffix(r.URL.Path, "/spectate") && r.Method == http.MethodPost:
			handleSpectate(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/rooms/") && strings.HasSuffix(r.URL.Path, "/chat") && r.Method == http.MethodPost:
			handleChat(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/rooms/") && strings.HasSuffix(r.URL.Path, "/gift-time") && r.Method == http.MethodPost:
			handleGiftTime(w, r, mgr)
		case r.URL.Path == "/api/room/events" && r.Method == http.MethodGet:
			handleRoomEvents(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/rooms/") && strings.HasSuffix(r.URL.Path, "/stream") && r.Method == http.MethodGet:
			handleRoomStream(w, r, mgr)
		case r.URL.Path == "/api/battle/create" && r.Method == http.MethodPost:
			handleBattleCreate(w, r, mgr)
		case r.URL.Path == "/api/battle/join" && r.Method == http.MethodPost:
			handleBattleJoin(w, r, mgr)
		case r.URL.Path == "/api/battle/start" && r.Method == http.MethodPost:
			handleBattleStart(w, r, mgr)
		case r.URL.Path == "/api/battle/answer" && r.Method == http.MethodPost:
			handleBattleAnswer(w, r, mgr)
		case r.URL.Path == "/api/battle/state" && r.Method == http.MethodGet:
			handleBattleState(w, r, mgr)
		case r.URL.Path == "/api/battle/events" && r.Method == http.MethodGet:
			handleBattleEvents(w, r, mgr)
		case r.URL.Path == "/api/simul/create" && r.Method == http.MethodPost:
			handleSimulCreate(w, r, mgr)
		case r.URL.Path == "/api/simul/join" && r.Method == http.MethodPost:
			handleSimulJoin(w, r, mgr)
		case r.URL.Path == "/api/simul/start" && r.Method == http.MethodPost:
			handleSimulStart(w, r, mgr)
		case r.URL.Path == "/api/simul/move" && r.Method == http.MethodPost:
			handleSimulMove(w, r, mgr)
		case r.URL.Path == "/api/simul/state" && r.Method == http.MethodGet:
			handleSimulState(w, r, mgr)
		case r.URL.Path == "/api/simul/events" && r.Method == http.MethodGet:
			handleSimulEvents(w, r, mgr)
		case r.URL.Path == "/api/tablebase/probe" && r.Method == http.MethodPost:
			handleTablebaseProbe(w, r)
		case r.URL.Path == "/api/openings/drills" && r.Method == http.MethodGet:
			handleOpeningDrills(w, r)
		case r.URL.Path == "/api/openings/drills/verify" && r.Method == http.MethodPost:
			handleOpeningDrillVerify(w, r)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/fairplay") && r.Method == http.MethodGet:
			handleGameFairPlay(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/game/") && strings.HasSuffix(r.URL.Path, "/telemetry") && r.Method == http.MethodPost:
			handleGameTelemetry(w, r, mgr)
		case strings.HasPrefix(r.URL.Path, "/api/arena/") && strings.HasSuffix(r.URL.Path, "/fairplay") && r.Method == http.MethodGet:
			handleArenaFairPlay(w, r, mgr)
		// Phase 10 additive routes. Every arm is exact-method; the route
		// inventory test keeps each one wired and covered.
		case r.URL.Path == "/api/tablebase/tb5/status" && r.Method == http.MethodGet:
			HandleTB5Status(w, r)
		case r.URL.Path == "/api/tablebase/tb5/generate" && r.Method == http.MethodPost:
			HandleTB5Generate(w, r)
		case r.URL.Path == "/api/variant/validate" && r.Method == http.MethodPost:
			HandleVariantValidate(w, r)
		case r.URL.Path == "/api/variant/create" && r.Method == http.MethodPost:
			HandleVariantCreate(w, r, mgr)
		case r.URL.Path == "/api/variant/get" && r.Method == http.MethodGet:
			HandleVariantGet(w, r, mgr)
		case r.URL.Path == "/api/variants" && r.Method == http.MethodGet:
			HandleVariantsList(w, r, mgr)
		case r.URL.Path == "/api/variant/delete" && r.Method == http.MethodPost:
			HandleVariantDelete(w, r, mgr)
		case r.URL.Path == "/api/variant/encode" && r.Method == http.MethodPost:
			HandleVariantEncode(w, r)
		case r.URL.Path == "/api/variant/decode" && r.Method == http.MethodPost:
			HandleVariantDecode(w, r)
		case r.URL.Path == "/api/variant-game/new" && r.Method == http.MethodPost:
			HandleVariantGameNew(w, r, mgr)
		case r.URL.Path == "/api/variant-game/move" && r.Method == http.MethodPost:
			HandleVariantGameMove(w, r, mgr)
		case r.URL.Path == "/api/variant-game/state" && r.Method == http.MethodGet:
			HandleVariantGameState(w, r, mgr)
		case r.URL.Path == "/api/cluster/status" && r.Method == http.MethodGet:
			HandleClusterStatus(mgr.Cluster())(w, r)
		case r.URL.Path == "/api/cluster/jobs" && r.Method == http.MethodGet:
			if mgr.Cluster() == nil {
				writeJSON(w, http.StatusNotFound, APIError{Error: "cluster disabled"})
			} else {
				writeJSON(w, http.StatusOK, map[string]any{"ok": true, "jobs": []any{}, "status": mgr.Cluster().Status()})
			}
		case r.URL.Path == "/api/lan/peers" && r.Method == http.MethodGet:
			HandleLANPeers(mgr.LAN())(w, r)
		case r.URL.Path == "/api/lan/status" && r.Method == http.MethodGet:
			HandleLANStatus(mgr.LAN())(w, r)
		case r.URL.Path == "/api/coach/report" && r.Method == http.MethodPost:
			HandleCoachReport(mgr)(w, r)
		case r.URL.Path == "/api/scanner/classify" && r.Method == http.MethodPost:
			HandleScannerClassify(w, r)
		case r.URL.Path == "/api/leagues/me" && r.Method == http.MethodGet:
			HandleLeagueMe(mgr)(w, r)
		case r.URL.Path == "/api/leagues/standings" && r.Method == http.MethodGet:
			HandleLeagueStandings(mgr)(w, r)
		case r.URL.Path == "/api/leagues/join" && r.Method == http.MethodPost:
			HandleLeagueJoin(mgr)(w, r)
		case r.URL.Path == "/api/leagues/history" && r.Method == http.MethodGet:
			HandleLeagueHistory(mgr)(w, r)
		case r.URL.Path == "/api/leagues/config" && r.Method == http.MethodGet:
			HandleLeagueConfig(mgr)(w, r)
		case r.URL.Path == "/api/quests/today" && r.Method == http.MethodGet:
			HandleQuestsToday(mgr)(w, r)
		case r.URL.Path == "/api/quests/claim" && r.Method == http.MethodPost:
			HandleQuestsClaim(mgr)(w, r)
		case r.URL.Path == "/api/puzzle-studio/validate" && r.Method == http.MethodPost:
			HandleStudioValidate(mgr)(w, r)
		case r.URL.Path == "/api/puzzle-studio/publish" && r.Method == http.MethodPost:
			HandleStudioPublish(mgr)(w, r)
		case r.URL.Path == "/api/puzzle-studio/mine" && r.Method == http.MethodGet:
			HandleStudioMine(mgr)(w, r)
		case r.URL.Path == "/api/puzzle-studio/get" && r.Method == http.MethodGet:
			HandleStudioGet(mgr)(w, r)
		case r.URL.Path == "/api/puzzle-studio/delete" && r.Method == http.MethodPost:
			HandleStudioDelete(mgr)(w, r)
		default:
			writeJSON(w, http.StatusNotFound, APIError{Error: "unknown endpoint"})
		}
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !queryWithinLimits(r) {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "query too long"})
			return
		}
		credential := apiCredential(r)
		if !limiter.allow(extractClientIP(r), credential, apiRateStrict(r.URL.Path)) {
			w.Header().Set("Retry-After", "60")
			writeJSON(w, http.StatusTooManyRequests, APIError{Error: "rate limit exceeded"})
			return
		}
		inner.ServeHTTP(w, r)
	})
}

func handleNewGame(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req NewGameRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	persona, validPersona := normalizePersonaID(req.Persona)
	if !validPersona {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid persona"})
		return
	}
	s := Settings{TimeControl: req.TimeControl, BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
		DelaySeconds: req.DelaySeconds, DelayType: req.DelayType,
		Side: req.Side, Difficulty: req.Difficulty, Persona: persona, FEN: strings.TrimSpace(req.FEN), Variant: req.Variant}
	normalize(&s)
	if s.FEN != "" {
		if err := chess.ValidateFEN(s.FEN); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid FEN: " + err.Error()})
			return
		}
	}
	owner, ok := ensureGameOwner(w, r, mgr)
	if !ok {
		return
	}
	g, id := mgr.Create(s)
	g.mu.Lock()
	g.setOwnerLocked(owner)
	g.persistTransitionLocked()
	g.maybeStartAI()
	g.requestAnalysisLocked()
	st := g.stateLocked()
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, GameResponse{OK: true, ID: id, State: &st})
}

func handleMove(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req MoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	g, ok := mgr.Get(req.GameID)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	g.mu.Lock()
	var progressOwner string
	var progressColor chess.Color
	var progressResult chess.Result
	recordProgress := false
	defer func() {
		g.mu.Unlock()
		if recordProgress && progressOwner != "" {
			mgr.recordAccountProgress(progressOwner, progressColor, progressResult, "", false)
		}
	}()
	if g.result.Over {
		writeJSON(w, http.StatusBadRequest, GameResponse{Error: "game is over", State: statePtr(g)})
		return
	}
	if g.pos.STM != g.playerColor {
		writeJSON(w, http.StatusBadRequest, GameResponse{Error: "not your turn"})
		return
	}
	from, to := chess.ParseSquare(req.From), chess.ParseSquare(req.To)
	if !to.Valid() || (req.Drop == "" && !from.Valid()) {
		writeJSON(w, http.StatusBadRequest, GameResponse{Error: "invalid squares"})
		return
	}
	var chosen *chess.Move
	if req.Drop != "" {
		chosen = g.findLegalDrop(to, chess.PieceFromLetter(req.Drop))
	} else {
		chosen = g.findLegalMove(from, to, promotionPiece(req.Promo))
	}
	if chosen == nil {
		writeJSON(w, http.StatusBadRequest, GameResponse{Error: "illegal move"})
		return
	}
	wasOver := g.result.Over
	if !g.applyMove(*chosen) {
		// Rejected at apply time (the player's flag fell while the
		// clock was synced): the move was not played, so do not
		// report success (MINIPRO-3).
		writeJSON(w, http.StatusBadRequest, GameResponse{Error: "game is over", State: statePtr(g)})
		return
	}
	if !wasOver && g.result.Over && !g.multiplayer {
		progressOwner, progressColor, progressResult, recordProgress = g.ownerID, g.playerColor, g.result, true
	}
	st := g.stateLocked()
	writeJSON(w, http.StatusOK, GameResponse{OK: true, State: &st})
}

func statePtr(g *Game) *GameState {
	st := g.stateLocked()
	return &st
}

func handleState(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	g, ok := mgr.Get(r.URL.Query().Get("gameId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, r.URL.Query().Get("sessionToken")) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	g.mu.Lock()
	st := g.stateReadOnlyLocked(g.playerColor)
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, GameResponse{OK: true, State: &st})
}

func handlePGN(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	g, ok := mgr.Get(r.URL.Query().Get("gameId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, r.URL.Query().Get("sessionToken")) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	g.mu.Lock()
	pgn := g.pgnLocked()
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, struct {
		PGN string `json:"pgn"`
	}{PGN: pgn})
}

// handleEval exposes the asynchronously computed evaluation without waiting
// for the deep search. The frontend polls this endpoint and animates the bar
// when a newer, deeper result arrives.
func handleEval(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	if requestCanceled(w, r) {
		return
	}
	var ev EvaluationJSON
	var fen string
	if customFEN := strings.TrimSpace(r.URL.Query().Get("fen")); customFEN != "" {
		if err := chess.ValidateFEN(customFEN); err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid FEN: " + err.Error()})
			return
		}
		pos, err := chess.FromFEN(customFEN)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid FEN: " + err.Error()})
			return
		}
		// An explicit variant makes the review arrow robust when the FEN uses
		// standard castling letters but the game is a variant.
		if v := chess.NormalizeVariant(r.URL.Query().Get("variant")); v != string(chess.VariantStandard) &&
			(pos.Variant == "" || pos.Variant == string(chess.VariantStandard)) {
			pos.Variant = v
			pos.Hash = pos.ComputeHash()
		}
		result, search := ai.Analyze(pos, ai.Analysis, time.Now().Add(ai.Analysis.TimeBudget), r.Context().Done())
		ev = EvaluationJSON{Centipawns: result.Centipawns, Mate: result.Mate, Depth: search.Depth}
		if search.Move != (chess.Move{}) {
			clone := pos.Clone()
			ev.BestMove = &MoveJSON{
				From: squareString(search.Move.From),
				To:   squareString(search.Move.To),
				SAN:  chess.MoveToSAN(&clone, search.Move),
			}
		}
		fen = customFEN
		writeJSON(w, http.StatusOK, EvalResponse{OK: true, Evaluation: ev, FEN: fen, Deep: true})
		return
	}
	if roomID := r.URL.Query().Get("roomId"); roomID != "" {
		st, err := mgr.Rooms().Snapshot(roomID, r.URL.Query().Get("clientId"))
		if err != nil {
			writeJSON(w, http.StatusNotFound, APIError{Error: err.Error()})
			return
		}
		if st.Game != nil {
			ev, fen = st.Game.Evaluation, st.Game.FEN
		}
	} else {
		g, ok := mgr.Get(r.URL.Query().Get("gameId"))
		if !ok {
			writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
			return
		}
		if !authorizeGame(mgr, r, g, r.URL.Query().Get("sessionToken")) {
			writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
			return
		}
		g.mu.Lock()
		st := g.stateLocked()
		g.mu.Unlock()
		ev, fen = st.Evaluation, st.FEN
	}
	writeJSON(w, http.StatusOK, EvalResponse{OK: true, Evaluation: ev, FEN: fen, Deep: ev.Depth > 0})
}

func handleClaimDraw(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req ClaimRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	if room := mgr.Rooms().RoomForGame(req.GameID); room != nil {
		if err := requireRoomCredential(mgr, room.ID, req.ClientID, req.SessionToken); err != nil {
			writeJSON(w, http.StatusForbidden, APIError{Error: "seat credential required"})
			return
		}
		room.mu.Lock()
		seat := seatOfLocked(room, req.ClientID)
		claimed := seat != nil && room.Game.ClaimDrawForColor(req.Reason, seat.Color)
		room.mu.Unlock()
		if !claimed {
			writeJSON(w, http.StatusBadRequest, APIError{Error: "draw is not claimable by this player"})
			return
		}
		mgr.Rooms().finalizeGame(room)
		mgr.Rooms().Broadcast(room, "draw_claimed")
		writeJSON(w, http.StatusOK, GameResponse{OK: true})
		return
	}
	g, ok := mgr.Get(req.GameID)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	if !g.ClaimDraw(req.Reason) {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "draw is not claimable"})
		return
	}
	writeJSON(w, http.StatusOK, GameResponse{OK: true})
}

func handleAbort(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req MoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	g, ok := mgr.Get(req.GameID)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	if !mgr.Abort(req.GameID) {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	writeJSON(w, http.StatusOK, GameResponse{OK: true})
}

type aiDrawResponse struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error,omitempty"`
	Accepted  bool       `json:"accepted"`
	MessageTr string     `json:"messageTr,omitempty"`
	State     *GameState `json:"state,omitempty"`
}

func gameIDFromActionPath(path, suffix string) string {
	return strings.TrimSuffix(strings.TrimPrefix(path, "/api/game/"), suffix)
}

// handleGameResign lets the human resign a single-player game against the bot.
func handleGameResign(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := gameIDFromActionPath(r.URL.Path, "/resign")
	var req MoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "geçersiz JSON"})
		return
	}
	g, ok := mgr.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "oyun bulunamadı"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "bu oyun için yetki gerekli"})
		return
	}
	if !g.ResignByPlayer() {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "oyun terk edilemedi: oyun bitti veya çevrimiçi oyun"})
		return
	}
	g.mu.Lock()
	st := g.stateLocked()
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, GameResponse{OK: true, State: &st})
}

// handleGameOfferDraw offers a draw to the bot in a single-player game. The
// bot's decision is the deterministic evaluation rule in OfferDrawToAI.
func handleGameOfferDraw(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	id := gameIDFromActionPath(r.URL.Path, "/draw")
	var req MoveRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, aiDrawResponse{Error: "geçersiz JSON"})
		return
	}
	g, ok := mgr.Get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, aiDrawResponse{Error: "oyun bulunamadı"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, aiDrawResponse{Error: "bu oyun için yetki gerekli"})
		return
	}
	accepted, possible := g.OfferDrawToAI()
	if !possible {
		writeJSON(w, http.StatusBadRequest, aiDrawResponse{Error: "beraberlik teklif edilemedi: oyun bitti veya çevrimiçi oyun"})
		return
	}
	g.mu.Lock()
	st := g.stateLocked()
	g.mu.Unlock()
	message := "yapay zekâ beraberliği kabul etmedi"
	if accepted {
		message = "yapay zekâ beraberliği kabul etti"
	}
	writeJSON(w, http.StatusOK, aiDrawResponse{OK: true, Accepted: accepted, MessageTr: message, State: &st})
}

func handleRematch(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req RematchRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid JSON"})
		return
	}
	g, ok := mgr.Get(req.GameID)
	if !ok {
		writeJSON(w, http.StatusNotFound, APIError{Error: "game not found"})
		return
	}
	if !authorizeGame(mgr, r, g, req.SessionToken) {
		writeJSON(w, http.StatusForbidden, APIError{Error: "game owner credential required"})
		return
	}
	g.mu.Lock()
	if !g.result.Over {
		g.mu.Unlock()
		writeJSON(w, http.StatusConflict, APIError{Error: "match is still in progress"})
		return
	}
	persona, validPersona := normalizePersonaID(req.Persona)
	if !validPersona {
		g.mu.Unlock()
		writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid persona"})
		return
	}
	if strings.TrimSpace(req.Persona) == "" {
		persona = g.Settings.Persona
	}
	s := Settings{TimeControl: req.TimeControl, BaseSeconds: req.BaseSeconds, IncrementSeconds: req.IncrementSeconds,
		DelaySeconds: req.DelaySeconds, DelayType: req.DelayType,
		Side: req.Side, Difficulty: req.Difficulty, Persona: persona, FEN: strings.TrimSpace(req.FEN), Variant: req.Variant}
	if s.FEN == "" {
		s.FEN = g.Settings.FEN
	}
	normalize(&s)
	if s.FEN != "" {
		if err := chess.ValidateFEN(s.FEN); err != nil {
			g.mu.Unlock()
			writeJSON(w, http.StatusBadRequest, APIError{Error: "invalid FEN: " + err.Error()})
			return
		}
	}
	g.reset(s)
	g.persistTransitionLocked()
	g.maybeStartAI()
	g.requestAnalysisLocked()
	st := g.stateLocked()
	g.mu.Unlock()
	writeJSON(w, http.StatusOK, GameResponse{OK: true, State: &st})
}

func lastEventID(r *http.Request) uint64 {
	v := r.Header.Get("Last-Event-ID")
	if v == "" {
		v = r.URL.Query().Get("lastEventId")
	}
	n, _ := strconv.ParseUint(v, 10, 64)
	return n
}
