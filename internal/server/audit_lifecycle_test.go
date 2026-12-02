package server

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestAuditBerserkRequiresCredentialAndTournament(t *testing.T) {
	mgr, arena, gameID, _, _ := tournamentBerserkFixture(t, true)
	h := APIHandler(mgr)
	room, _ := mgr.Rooms().Get(arena.Pairings[0].RoomID)
	bare := fmt.Sprintf(`{"gameId":%q,"clientId":%q}`, gameID, room.Host.ID)
	if rec := postJSON(t, h, "/api/games/"+gameID+"/berserk", bare); rec.Code != http.StatusForbidden {
		t.Fatalf("bare public seat ID = %d %s, want 403", rec.Code, rec.Body.String())
	}

	casual, host := mgr.Rooms().CreateWithVisibility(Settings{BaseSeconds: 180}, chess.White, false)
	if _, err := mgr.Rooms().Join(casual.ID, "guest"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(casual.ID, host); err != nil {
		t.Fatal(err)
	}
	body := fmt.Sprintf(`{"roomId":%q,"clientId":%q}`, casual.ID, casual.Host.Token)
	if rec := postJSON(t, h, "/api/games/"+casual.Game.ID+"/berserk", body); rec.Code != http.StatusForbidden {
		t.Fatalf("ordinary room berserk = %d %s, want 403", rec.Code, rec.Body.String())
	}
	casual.Game.mu.Lock()
	used := casual.Game.berserkWhite || casual.Game.berserkBlack
	casual.Game.mu.Unlock()
	if used {
		t.Fatal("rejected berserk mutated game state")
	}
}

func TestAuditFinishedRoomCannotTakeBackAndDoubleFinalize(t *testing.T) {
	mgr := newTestManager()
	room, host := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "guest")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, host); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Move(room.ID, room.Host.Token, "e2", "e4", ""); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Action(room.ID, room.Host.Token, "resign"); err != nil {
		t.Fatal(err)
	}
	if room.FinishedAt.IsZero() {
		t.Fatal("resignation was not finalized")
	}
	if mgr.Rooms().finalizeGame(room) {
		t.Fatal("resignation finalized more than once")
	}
	for _, credential := range []string{room.Host.Token, guest.Token} {
		applied, err := mgr.Rooms().RequestTakeback(room.ID, credential, "")
		if err == nil || applied {
			t.Fatalf("post-finalization takeback reopened result: applied=%v err=%v", applied, err)
		}
	}
	room.Game.mu.Lock()
	over, plies := room.Game.result.Over, len(room.Game.history)
	room.Game.mu.Unlock()
	if !over || plies != 1 || room.FinishedAt.IsZero() {
		t.Fatalf("rejected takeback changed finalized state: over=%v plies=%d finished=%v", over, plies, room.FinishedAt)
	}
	if mgr.Rooms().finalizeGame(room) {
		t.Fatal("finalization hook ran twice")
	}
}

func TestAuditJanitorPreservesActiveZeroMoveRoom(t *testing.T) {
	mgr := newTestManager()
	now := time.Now()
	active, host := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	if _, err := mgr.Rooms().Join(active.ID, "guest"); err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(active.ID, host); err != nil {
		t.Fatal(err)
	}
	active.mu.Lock()
	active.Created = now.Add(-24 * time.Hour)
	active.LastActivityAt = now
	active.mu.Unlock()
	stale, _ := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	stale.mu.Lock()
	stale.Created = now.Add(-24 * time.Hour)
	stale.LastActivityAt = stale.Created
	stale.mu.Unlock()

	removed := mgr.Rooms().CleanupExpired(now)
	if _, found := mgr.Rooms().Get(active.ID); !found {
		t.Fatal("active zero-move room was deleted")
	}
	if _, found := mgr.Rooms().Get(stale.ID); found {
		t.Fatal("genuinely stale unstarted room survived")
	}
	for _, id := range removed {
		if id == active.ID {
			t.Fatal("active room appeared in removal list")
		}
	}
}

func TestAuditMultiplayerDrawClaimAuthorizedAndFinalized(t *testing.T) {
	mgr := newTestManager()
	room, host := mgr.Rooms().CreateWithVisibility(Settings{TimeControl: "unlimited"}, chess.White, false)
	guest, err := mgr.Rooms().Join(room.ID, "guest")
	if err != nil {
		t.Fatal(err)
	}
	if err := mgr.Rooms().Start(room.ID, host); err != nil {
		t.Fatal(err)
	}
	room.Game.mu.Lock()
	room.Game.claimableReason = "threefold repetition"
	gameID := room.Game.ID
	room.Game.mu.Unlock()
	h := APIHandler(mgr)
	for _, credential := range []string{"", room.Host.ID, guest.Token} {
		body := fmt.Sprintf(`{"gameId":%q,"reason":"threefold repetition","clientId":%q}`, gameID, credential)
		rec := postJSON(t, h, "/api/claim", body)
		if rec.Code == http.StatusOK {
			t.Fatalf("unauthorized/wrong-turn claim succeeded with %q", credential)
		}
	}
	body := fmt.Sprintf(`{"gameId":%q,"reason":"threefold repetition","clientId":%q}`, gameID, room.Host.Token)
	rec := postJSON(t, h, "/api/claim", body)
	if rec.Code != http.StatusOK {
		t.Fatalf("legitimate room claim: %d %s", rec.Code, rec.Body.String())
	}
	room.Game.mu.Lock()
	result := room.Game.result
	room.Game.mu.Unlock()
	if !result.Over || result.Winner != 0 || result.Reason != "threefold repetition" || room.FinishedAt.IsZero() {
		t.Fatalf("room claim was not finalized: result=%+v finished=%v", result, room.FinishedAt)
	}
	_ = guest
}
