package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestPhase9SmallHelperCoverage(t *testing.T) {
	pair := &arenaPairing{White: "w", Black: "b", WhiteClientID: "wc", WhiteToken: "wt", BlackClientID: "bc", BlackToken: "bt"}
	if id, tok := pair.seatFor("w"); id != "wc" || tok != "wt" {
		t.Fatalf("white seat = %q %q", id, tok)
	}
	if id, tok := pair.seatFor("b"); id != "bc" || tok != "bt" {
		t.Fatalf("black seat = %q %q", id, tok)
	}
	if id, tok := pair.seatFor("x"); id != "" || tok != "" {
		t.Fatalf("unknown seat = %q %q", id, tok)
	}
	if colorName(chess.White) != "w" || colorName(chess.Black) != "b" {
		t.Fatal("colorName")
	}
	if got := sortedReviewMistakes(nil); len(got) != 0 {
		t.Fatal("nil mistakes")
	}
	got := sortedReviewMistakes(&GameReview{Plies: []GameReviewPly{
		{Ply: 7, Classification: "Blunder ??"}, {Ply: 2, Classification: "Mistake ?"},
		{Ply: 4, Classification: "Good"}, {Ply: 3, Classification: "Inaccuracy ?!"},
	}})
	if len(got) != 3 || got[0].Ply != 2 || got[2].Ply != 7 {
		t.Fatalf("sorted mistakes = %+v", got)
	}
	for input, want := range map[string]chess.Piece{
		"q": chess.Queen, "r": chess.Rook, "b": chess.Bishop, "n": chess.Knight, "k": chess.Empty, "?": chess.Empty,
	} {
		if got := promotionPiece(input); got != want {
			t.Fatalf("promotionPiece(%q) = %v", input, got)
		}
	}

	dropPos := chess.NewCrazyhouseGame()
	dropPos.AddPocket(chess.White, chess.Knight, 1)
	g := &Game{pos: dropPos, hashes: map[uint64]int{dropPos.Hash: 1}, evalCache: map[uint64]ai.Evaluation{}}
	if mv := g.findLegalDrop(chess.ParseSquare("f3"), chess.Knight); mv == nil {
		t.Fatal("findLegalDrop missed a legal drop")
	}
	if mv := g.findLegalDrop(chess.ParseSquare("e2"), chess.Knight); mv != nil {
		t.Fatal("findLegalDrop accepted an occupied square")
	}
	if st := statePtr(g); st == nil || st.FEN == "" {
		t.Fatal("statePtr")
	}

	records := []storage.CustomPuzzle{
		{ID: "b", Source: "generated", GameID: "g2", CreatedAt: time.Unix(20, 0)},
		{ID: "a", Source: "generated", GameID: "g1", CreatedAt: time.Unix(10, 0)},
		{ID: "c", Source: "manual", CreatedAt: time.Unix(1, 0)},
	}
	if id := oldestGenerated(records); id != "a" {
		t.Fatalf("oldestGenerated = %q", id)
	}
	if id := oldestGeneratedForGame(records, "g2"); id != "b" {
		t.Fatalf("oldestGeneratedForGame = %q", id)
	}
	if rec := findGeneratedRecord(records, "b"); rec == nil || rec.ID != "b" {
		t.Fatal("findGeneratedRecord")
	}
	if rec := findGeneratedRecord(records, "missing"); rec != nil {
		t.Fatal("findGeneratedRecord found missing")
	}
	for motif := range TurkishMotifs {
		if rating := generatedPuzzleRating(4, 5, motif); rating < 600 || rating > 2400 {
			t.Fatalf("rating for %q = %d", motif, rating)
		}
	}
	if got := generatedPuzzleRating(1, 1, ai.MotifTactic); got < 600 {
		t.Fatalf("low rating = %d", got)
	}
	if got := generatedLineMoverScore(ai.CandidateLine{MateIn: 3}, chess.White); got <= 90000 {
		t.Fatalf("white mate score = %d", got)
	}
	if got := generatedLineMoverScore(ai.CandidateLine{MateIn: -3}, chess.White); got >= -90000 {
		t.Fatalf("black mate score = %d", got)
	}
	if got := generatedLineMoverScore(ai.CandidateLine{ScoreCp: 50}, chess.Black); got != -50 {
		t.Fatalf("black cp = %d", got)
	}
}

func TestGeneratedBackRankCoverage(t *testing.T) {
	pos := chess.NewGame()
	for sq := chess.Square(0); sq < 128; sq++ {
		pos.Board[sq] = chess.Empty
	}
	pos.Board[chess.ParseSquare("h8")] = chess.BK
	pos.Board[chess.ParseSquare("g7")] = chess.BP
	pos.Board[chess.ParseSquare("h7")] = chess.BP
	pos.KingSq = [2]chess.Square{chess.ParseSquare("a1"), chess.ParseSquare("h8")}
	pos.Castling = 0
	pos.Hash = pos.ComputeHash()
	if !generatedBackRank(&pos, chess.Black) {
		t.Fatal("boxed home-rank king not detected")
	}
	pos.Board[chess.ParseSquare("h7")] = chess.Empty
	if generatedBackRank(&pos, chess.Black) {
		t.Fatal("open file detected as back rank")
	}
	pos.KingSq[1] = chess.NoSquare
	if generatedBackRank(&pos, chess.Black) {
		t.Fatal("missing king detected as back rank")
	}
}

func TestPhase9HandlerErrorCoverage(t *testing.T) {
	mgr := newTestManager()
	call := func(name string, fn func(http.ResponseWriter, *http.Request, *Manager), method, path, body string) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		fn(rec, req, mgr)
		if rec.Code == 0 {
			t.Fatalf("%s wrote no status", name)
		}
	}
	call("pgn", handlePGN, http.MethodGet, "/api/pgn?gameId=missing", "")
	call("eval", handleEval, http.MethodGet, "/api/eval?fen=bad", "")
	call("claim", handleClaimDraw, http.MethodPost, "/api/claim", `{"gameId":"missing"}`)
	call("abort", handleAbort, http.MethodPost, "/api/abort", `{"gameId":"missing"}`)
	call("rematch", handleRematch, http.MethodPost, "/api/rematch", `{`)
	call("gift-bad-json", handleGiftTime, http.MethodPost, "/api/rooms/x/gift-time", `{`)
	call("gift-no-room", handleGiftTime, http.MethodPost, "/api/rooms/x/gift-time", `{}`)
	call("battle-state", handleBattleState, http.MethodGet, "/api/battle/state?battleId=missing", "")
	call("battle-events", handleBattleEvents, http.MethodGet, "/api/battle/events?battleId=missing", "")
	call("fairplay-missing", handleGameFairPlay, http.MethodGet, "/api/game/missing/fairplay", "")
	call("telemetry-missing", handleGameTelemetry, http.MethodGet, "/api/game/missing/telemetry", "")
	call("arena-fairplay", handleArenaFairPlay, http.MethodGet, "/api/arena/missing/fairplay", "")
	call("challenge-bad-json", handleChallengeAccept, http.MethodPost, "/api/challenge/accept", `{`)
	call("challenge-state", handleChallengeAccept, http.MethodPost, "/api/challenge/accept", `{"type":"state"}`)
	call("challenge-code", handleChallengeAccept, http.MethodPost, "/api/challenge/accept", `{"type":"join","code":"bad"}`)
	if g, room := fairPlayGame(mgr, "missing"); g != nil || room != nil {
		t.Fatal("fairPlayGame found missing game")
	}
	if authorizeFairPlay(mgr, httptest.NewRequest(http.MethodGet, "/", nil), nil, nil) {
		t.Fatal("nil game authorized")
	}
}
