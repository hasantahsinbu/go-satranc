package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func withFakePuzzleVerifier(t *testing.T) {
	t.Helper()
	old := generatedPuzzleVerify
	generatedPuzzleVerify = func(p ai.Puzzle, budget time.Duration) (ai.SoundnessProof, error) {
		return ai.SoundnessProof{PuzzleID: p.ID, CompletedDepth: 6, BestMove: p.Solution[0], MarginCp: 400}, nil
	}
	t.Cleanup(func() { generatedPuzzleVerify = old })
}

func fakeAnalyzer(fixedBest string) puzzleAnalyzer {
	return func(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) ai.PositionAnalysis {
		lines := make([]ai.CandidateLine, 0, 2)
		moves := chess.GenerateLegalMoves(pos)
		if len(moves) == 0 {
			return ai.PositionAnalysis{}
		}
		best := ""
		if fixedBest != "" {
			if _, ok := findMoveByUCI(pos, fixedBest); ok {
				best = fixedBest
			}
		}
		if best == "" {
			best = moveToUCI(moves[0])
		}
		lines = append(lines, ai.CandidateLine{Move: best, ScoreCp: 400, PV: []string{best}})
		if multiPV > 1 {
			for _, mv := range moves {
				if moveToUCI(mv) != best {
					lines = append(lines, ai.CandidateLine{Move: moveToUCI(mv), ScoreCp: 50})
					break
				}
			}
		}
		return ai.PositionAnalysis{Lines: lines, CompletedDepth: 6}
	}
}

func syntheticReview() (reviewGameData, *GameReview) {
	start := chess.NewGame()
	data := reviewGameData{id: "game1", variant: "standard", ownerID: "u1", initialFEN: start.FEN()}
	review := &GameReview{
		SchemaVersion: gameReviewSchemaVersion, GameID: "game1", Variant: "standard",
		Plies: []GameReviewPly{{
			Ply: 1, Color: "w", PreFEN: start.FEN(), BestMoveUCI: "e2e4",
			Before: GameReviewEvaluation{Centipawns: 420, Depth: 6},
		}},
	}
	return data, review
}

func TestGeneratedPuzzleDetectorAndDedup(t *testing.T) {
	withFakePuzzleVerifier(t)
	data, review := syntheticReview()
	records := detectGeneratedPuzzlesWith(context.Background(), data, review, data.ownerID, fakeAnalyzer("e2e4"))
	if len(records) != 1 {
		t.Fatalf("detected %d puzzles, want 1", len(records))
	}
	rec := records[0]
	if !strings.HasPrefix(rec.ID, "gp-") || len(rec.ID) != 19 {
		t.Fatalf("generated id = %q", rec.ID)
	}
	if rec.Source != generatedPuzzleSource || rec.Public || rec.OwnerID != "u1" || rec.GameID != "game1" {
		t.Fatalf("record metadata = %+v", rec)
	}
	if rec.Variant != "standard" || rec.Rating < 600 || rec.Rating > 2400 || rec.Motif == "" || rec.Title == "" {
		t.Fatalf("record fields = %+v", rec)
	}
	solution := strings.Split(rec.Solution, ",")
	if len(solution) < 3 || len(solution) > 7 || len(rec.States) != len(solution)+1 {
		t.Fatalf("solution/states = %v / %v", solution, rec.States)
	}
	if rec.FEN == "" || rec.Canonical == "" {
		t.Fatalf("missing canonical/FEN = %+v", rec)
	}

	// Different counters/spacing normalise to one canonical key.
	start := chess.NewGame()
	other := strings.Replace(start.FEN(), " 0 1", " 7 9", 1)
	if keyA, keyB := canonicalGeneratedPuzzleKey(rec.FEN, solution), canonicalGeneratedPuzzleKey(other, solution); keyA != keyB {
		t.Fatalf("canonical keys differ: %s vs %s", keyA, keyB)
	}

	// Re-detecting the same puzzle yields the same stable ID.
	again := detectGeneratedPuzzlesWith(context.Background(), data, review, data.ownerID, fakeAnalyzer("e2e4"))
	if len(again) != 1 || again[0].ID != rec.ID || again[0].Canonical != rec.Canonical {
		t.Fatalf("dedup identity changed: %+v", again)
	}
}

func TestGeneratedPuzzleDetectorRejectsUnsoundCandidates(t *testing.T) {
	withFakePuzzleVerifier(t)
	data, review := syntheticReview()

	starved := func(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) ai.PositionAnalysis {
		return ai.PositionAnalysis{CompletedDepth: 2, Lines: []ai.CandidateLine{{Move: "e2e4", ScoreCp: 400}, {Move: "d2d4", ScoreCp: 50}}}
	}
	if got := detectGeneratedPuzzlesWith(context.Background(), data, review, "u1", starved); len(got) != 0 {
		t.Fatalf("starved search produced %d puzzles", len(got))
	}
	narrow := func(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) ai.PositionAnalysis {
		return ai.PositionAnalysis{CompletedDepth: 6, Lines: []ai.CandidateLine{{Move: "e2e4", ScoreCp: 300}, {Move: "d2d4", ScoreCp: 200}}}
	}
	if got := detectGeneratedPuzzlesWith(context.Background(), data, review, "u1", narrow); len(got) != 0 {
		t.Fatalf("narrow margin produced %d puzzles", len(got))
	}
	wrongBest := fakeAnalyzer("d2d4")
	if got := detectGeneratedPuzzlesWith(context.Background(), data, review, "u1", wrongBest); len(got) != 0 {
		t.Fatalf("wrong best move produced %d puzzles", len(got))
	}

	// Black perspective uses the same thresholds without sign inversion.
	start := chess.NewGame()
	chess.MakeMove(&start, chess.Move{From: chess.ParseSquare("e2"), To: chess.ParseSquare("e4"), Flags: chess.FlagDoublePush})
	blackData := data
	blackReview := *review
	blackPly := review.Plies[0]
	blackPly.Color = "b"
	blackPly.PreFEN = start.FEN()
	blackPly.BestMoveUCI = ""
	blackPly.Before = GameReviewEvaluation{Centipawns: -420}
	blackReview.Plies = []GameReviewPly{blackPly}
	blackAnalyzer := func(pos *chess.Position, variant string, multiPV int, budget time.Duration, cancel <-chan struct{}) ai.PositionAnalysis {
		moves := chess.GenerateLegalMoves(pos)
		if len(moves) == 0 {
			return ai.PositionAnalysis{}
		}
		lines := []ai.CandidateLine{{Move: moveToUCI(moves[0]), ScoreCp: -400}}
		if multiPV > 1 && len(moves) > 1 {
			lines = append(lines, ai.CandidateLine{Move: moveToUCI(moves[1]), ScoreCp: -50})
		}
		return ai.PositionAnalysis{Lines: lines, CompletedDepth: 6}
	}
	if got := detectGeneratedPuzzlesWith(context.Background(), blackData, &blackReview, "u1", blackAnalyzer); len(got) != 1 {
		t.Fatalf("black perspective produced %d puzzles, want 1", len(got))
	}
}

func TestGeneratedPuzzlePersistenceCapsAndIsolation(t *testing.T) {
	withFakePuzzleVerifier(t)
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	data, review := syntheticReview()
	records := detectGeneratedPuzzlesWith(context.Background(), data, review, data.ownerID, fakeAnalyzer("e2e4"))
	if written := persistGeneratedPuzzles(context.Background(), mgr, "u1", records); written != 1 {
		t.Fatalf("wrote %d, want 1", written)
	}
	if written := persistGeneratedPuzzles(context.Background(), mgr, "u1", records); written != 0 {
		t.Fatalf("duplicate wrote %d, want 0", written)
	}
	all, _ := st.ListCustomPuzzles("u1")
	generated := 0
	for _, rec := range all {
		if rec.Source == generatedPuzzleSource {
			generated++
		}
	}
	if generated != 1 {
		t.Fatalf("generated records = %d, want 1", generated)
	}

	// Per-game cap evicts the oldest generated record, never a manual puzzle.
	manual := storage.CustomPuzzle{ID: "manual", OwnerID: "u1", FEN: testStartFEN(), Solution: "e2e4", Public: true, Canonical: "manual"}
	if err := st.PutCustomPuzzle(manual); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	for i := 0; i < generatedPuzzleMaxPerGame; i++ {
		rec := storage.CustomPuzzle{
			ID: "gp-seed-" + string(rune('a'+i)), OwnerID: "u1", FEN: testStartFEN(),
			Solution: "e2e4", Canonical: "seed-" + string(rune('a'+i)), Source: generatedPuzzleSource,
			GameID: "game1", CreatedAt: base.Add(time.Duration(i) * time.Minute),
		}
		if err := st.PutCustomPuzzle(rec); err != nil {
			t.Fatal(err)
		}
	}
	newRecord := records[0]
	newRecord.ID = "gp-new"
	newRecord.Canonical = "new-canonical"
	if written := persistGeneratedPuzzles(context.Background(), mgr, "u1", []storage.CustomPuzzle{newRecord}); written != 1 {
		t.Fatalf("cap write = %d", written)
	}
	if _, found, _ := st.GetCustomPuzzle("gp-seed-a"); found {
		t.Fatal("oldest generated record was not evicted")
	}
	if _, found, _ := st.GetCustomPuzzle("manual"); !found {
		t.Fatal("manual puzzle was evicted")
	}
}

func sessionPost(t *testing.T, h http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: token, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGeneratedPuzzleEndpoints(t *testing.T) {
	withFakePuzzleVerifier(t)
	st, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mgr := NewManagerWithConfig("internal", "")
	mgr.SetStore(st)
	h := APIHandler(mgr)
	sess, err := mgr.Sessions().Issue("", "u1")
	if err != nil {
		t.Fatal(err)
	}
	other, _ := mgr.Sessions().Issue("", "u2")

	data, review := syntheticReview()
	records := detectGeneratedPuzzlesWith(context.Background(), data, review, data.ownerID, fakeAnalyzer("e2e4"))
	if written := persistGeneratedPuzzles(context.Background(), mgr, "u1", records); written != 1 {
		t.Fatalf("persist generated = %d", written)
	}
	id := records[0].ID

	list := sessionPost(t, h, http.MethodGet, "/api/puzzles/generated", "", sess.Token)
	var generated GeneratedPuzzlesResponse
	if err := json.Unmarshal(list.Body.Bytes(), &generated); err != nil || !generated.OK || generated.GeneratedCount != 1 || generated.Badge != "generated" {
		t.Fatalf("list generated: %v %s", err, list.Body.String())
	}
	if len(generated.Puzzles) != 1 || !generated.Puzzles[0].Generated || generated.Puzzles[0].Motif == "" {
		t.Fatalf("generated puzzle metadata = %+v", generated.Puzzles)
	}

	// Tactics list supports source and motif filters plus parallel metadata.
	tactics := sessionPost(t, h, http.MethodGet, "/api/tactics/puzzles?source=generated", "", sess.Token)
	var tacticsOut TacticsResponse
	if err := json.Unmarshal(tactics.Body.Bytes(), &tacticsOut); err != nil || !tacticsOut.OK {
		t.Fatalf("tactics generated: %v %s", err, tactics.Body.String())
	}
	if len(tacticsOut.Puzzles) != 1 || len(tacticsOut.Meta) != 1 || !tacticsOut.Meta[0].Generated {
		t.Fatalf("tactics generated payload = %+v", tacticsOut)
	}
	if bad := sessionPost(t, h, http.MethodGet, "/api/tactics/puzzles?source=bogus", "", sess.Token); bad.Code != http.StatusBadRequest {
		t.Fatalf("invalid source status = %d", bad.Code)
	}

	// Play the generated puzzle through the shared contract.
	puzzle, ok := puzzleRecordToAI(records[0])
	if !ok {
		t.Fatal("puzzle conversion failed")
	}
	first := puzzle.Solution[0]
	moveBody := `{"id":"` + id + `","fen":"` + puzzle.FEN + `","from":"` + first[:2] + `","to":"` + first[2:4] + `"}`
	moveRec := sessionPost(t, h, http.MethodPost, "/api/puzzle/move", moveBody, sess.Token)
	var moveResp PuzzleMoveResponse
	if err := json.Unmarshal(moveRec.Body.Bytes(), &moveResp); err != nil || !moveResp.OK || !moveResp.Correct {
		t.Fatalf("generated puzzle move: %v %s", err, moveRec.Body.String())
	}
	hint := sessionPost(t, h, http.MethodPost, "/api/puzzle/hint", `{"id":"`+id+`","fen":"`+puzzle.FEN+`"}`, sess.Token)
	var hintResp PuzzleMoveResponse
	if err := json.Unmarshal(hint.Body.Bytes(), &hintResp); err != nil || hintResp.HintFrom != first[:2] {
		t.Fatalf("generated hint: %v %s", err, hint.Body.String())
	}
	// Solving is server-verified; a forged result with an illegal move cannot
	// reach the progress store.
	result := sessionPost(t, h, http.MethodPost, "/api/tactics/result",
		`{"puzzleId":"`+id+`","fen":"`+puzzle.FEN+`","from":"a1","to":"a8","correct":true}`, sess.Token)
	if result.Code != http.StatusBadRequest {
		t.Fatalf("forged result status = %d: %s", result.Code, result.Body.String())
	}

	// Cross-owner access is forbidden; unknown ids are not found.
	foreignMove := sessionPost(t, h, http.MethodPost, "/api/puzzle/move", moveBody, other.Token)
	if foreignMove.Code != http.StatusForbidden {
		t.Fatalf("cross-owner move = %d: %s", foreignMove.Code, foreignMove.Body.String())
	}
	foreignDelete := sessionPost(t, h, http.MethodDelete, "/api/puzzles/generated?id="+id, "", other.Token)
	if foreignDelete.Code != http.StatusForbidden {
		t.Fatalf("cross-owner delete = %d: %s", foreignDelete.Code, foreignDelete.Body.String())
	}
	unknown := sessionPost(t, h, http.MethodDelete, "/api/puzzles/generated?id=missing", "", sess.Token)
	if unknown.Code != http.StatusNotFound {
		t.Fatalf("unknown delete = %d", unknown.Code)
	}
	if del := sessionPost(t, h, http.MethodDelete, "/api/puzzles/generated?id="+id, "", sess.Token); del.Code != http.StatusOK {
		t.Fatalf("owner delete = %d: %s", del.Code, del.Body.String())
	}
	if _, found, _ := st.GetCustomPuzzle(id); found {
		t.Fatal("deleted generated puzzle still stored")
	}
}
