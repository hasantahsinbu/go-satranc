package server

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"go-satranc/internal/chess"
)

func TestAntichessServerWiring(t *testing.T) {
	mgr := NewManagerWithConfig("internal", "")
	h := APIHandler(mgr)
	fen := "7k/8/8/3p4/4P3/8/8/K7 w - - 0 1 +antichess"
	created := postJSON(t, h, "/api/new", `{"variant":"antichess","fen":"`+fen+`","timeControl":"unlimited","side":"white","difficulty":"easy"}`)
	var createdResp GameResponse
	if err := json.Unmarshal(created.Body.Bytes(), &createdResp); err != nil || !createdResp.OK || createdResp.State == nil {
		t.Fatalf("create antichess: %v %s", err, created.Body.String())
	}
	if createdResp.State.Variant != string(chess.VariantAntichess) {
		t.Fatalf("variant = %q", createdResp.State.Variant)
	}
	// The non-capture is illegal while a capture exists; the capture is legal.
	if rec := postJSON(t, h, "/api/move", `{"gameId":"`+createdResp.ID+`","from":"e4","to":"e3"}`); rec.Code != http.StatusBadRequest {
		t.Fatalf("non-capture status = %d: %s", rec.Code, rec.Body.String())
	}
	if rec := postJSON(t, h, "/api/move", `{"gameId":"`+createdResp.ID+`","from":"e4","to":"d5"}`); rec.Code != http.StatusOK {
		t.Fatalf("mandatory capture status = %d: %s", rec.Code, rec.Body.String())
	}

	// Analysis uses the same variant start and terminal strings.
	analysis := postJSON(t, h, "/api/analysis/move", `{"variant":"antichess","fen":"7k/8/8/8/8/8/8/K7 w - - 0 1 +antichess"}`)
	var analysisResp AnalysisMoveResponse
	if err := json.Unmarshal(analysis.Body.Bytes(), &analysisResp); err != nil || !analysisResp.OK {
		t.Fatalf("analysis: %v %s", err, analysis.Body.String())
	}
	if analysisResp.Variant != string(chess.VariantAntichess) {
		t.Fatalf("analysis variant = %q", analysisResp.Variant)
	}
	material := postJSON(t, h, "/api/analysis/move", `{"variant":"antichess","fen":"8/8/8/8/8/8/8/K7 b - - 0 1 +antichess"}`)
	var materialResp AnalysisMoveResponse
	_ = json.Unmarshal(material.Body.Bytes(), &materialResp)
	if materialResp.Status != "white_won" || materialResp.ResultReason != "antichess material" {
		t.Fatalf("material terminal = %+v", materialResp)
	}

	// Direct terminal detection: losing all pieces ends the game.
	pos, err := chess.FromFEN("8/8/8/8/8/8/8/K7 w - - 0 1 +antichess")
	if err != nil {
		t.Fatal(err)
	}
	g := newGame("antichess-terminal", Settings{Variant: "antichess"})
	g.pos = pos
	g.initialFEN = pos.FEN()
	g.checkGameEnd()
	if !g.result.Over || g.result.Reason != "antichess material" || g.result.Winner != chess.White {
		t.Fatalf("terminal result = %+v", g.result)
	}

	// Rating registry and config expose the seventh variant.
	foundRating := false
	for _, variant := range ratedVariants {
		if variant == string(chess.VariantAntichess) {
			foundRating = true
		}
	}
	if !foundRating {
		t.Fatal("antichess missing from rated variants")
	}

	// Room, simul and battle creation accept the seventh variant.
	roomRec := postJSON(t, h, "/api/room/create", `{"variant":"antichess","timeControl":"unlimited"}`)
	var room RoomResponse
	if err := json.Unmarshal(roomRec.Body.Bytes(), &room); err != nil || !room.OK || room.State == nil || room.State.Game == nil {
		t.Fatalf("antichess room: %v %s", err, roomRec.Body.String())
	}
	if room.State.Game.Variant != string(chess.VariantAntichess) {
		t.Fatalf("room variant = %q", room.State.Game.Variant)
	}
	simulRec := postJSON(t, h, "/api/simul/create", `{"hostName":"Host","boards":2,"variant":"antichess","baseSeconds":180}`)
	var simul SimulCreateResponse
	if err := json.Unmarshal(simulRec.Body.Bytes(), &simul); err != nil || !simul.OK {
		t.Fatalf("antichess simul: %v %s", err, simulRec.Body.String())
	}
	battleRec := postJSON(t, h, "/api/battle/create", `{"variant":"antichess","durationSec":180}`)
	var battle BattleCreateResponse
	if err := json.Unmarshal(battleRec.Body.Bytes(), &battle); err != nil || !battle.OK {
		t.Fatalf("antichess battle: %v %s", err, battleRec.Body.String())
	}

	// PGN export carries the variant.
	game, found := mgr.Get(createdResp.ID)
	if !found {
		t.Fatal("created game missing")
	}
	game.mu.Lock()
	pgn := game.pgnLocked()
	game.mu.Unlock()
	if !strings.Contains(pgn, `[Variant "antichess"]`) {
		t.Fatalf("PGN missing antichess variant:\n%s", pgn)
	}
}
