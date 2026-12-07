package server

import (
	"testing"

	"go-satranc/internal/chess"
)

func TestRoomRematchKeepsCrazyhouseVariant(t *testing.T) {
	m := newTestManager()
	room, hostID := m.Rooms().Create(Settings{TimeControl: "unlimited", Side: "white", Variant: "crazyhouse"}, chess.White)
	if _, err := m.Rooms().Join(room.ID, ""); err != nil {
		t.Fatal(err)
	}
	if err := m.Rooms().Start(room.ID, hostID); err != nil {
		t.Fatal(err)
	}
	room.mu.Lock()
	g := room.Game
	room.mu.Unlock()
	g.mu.Lock()
	g.finish(chess.Win(chess.Black, "resignation"))
	g.mu.Unlock()
	m.rematch.RecordResult(room.ID, "0-1", false)

	// Reset through room settings exactly like a series/rematch transition.
	room.mu.Lock()
	settings := room.Settings
	room.mu.Unlock()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.reset(settings)
	if g.pos.Variant != string(chess.VariantCrazyhouse) {
		t.Fatalf("rematch variant = %q, want crazyhouse", g.pos.Variant)
	}
}
