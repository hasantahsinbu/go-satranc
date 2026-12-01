package server

import (
	"testing"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func TestAuditSeriesRatesFinishedGameBeforeColorSwap(t *testing.T) {
	for _, winner := range []chess.Color{chess.White, chess.Black} {
		t.Run(colorName(winner), func(t *testing.T) {
			store, err := storage.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			mgr := NewManagerWithConfig("internal", "")
			mgr.SetStore(store)
			hostUser, _, err := mgr.Accounts().Register("series-host", "password123", "")
			if err != nil {
				t.Fatal(err)
			}
			guestUser, _, err := mgr.Accounts().Register("series-guest", "password123", "")
			if err != nil {
				t.Fatal(err)
			}
			room, _ := mgr.Rooms().Create(Settings{Variant: "standard", BaseSeconds: 180}, chess.White)
			guest, err := mgr.Rooms().Join(room.ID, guestUser.ID)
			if err != nil {
				t.Fatal(err)
			}
			room.mu.Lock()
			room.Host.ID = hostUser.ID
			room.bestOf = 3
			room.seriesHost = chess.White
			room.seriesGame = 1
			room.Started = true
			room.mu.Unlock()
			if guest.Color != chess.Black {
				t.Fatal("test setup requires the guest to be Black")
			}

			mgr.rooms.notifyGameOver(room, chess.Win(winner, "series game"))

			hostRating := mgr.Ratings().Get(hostUser.ID, "standard").Rating
			guestRating := mgr.Ratings().Get(guestUser.ID, "standard").Rating
			if winner == chess.White {
				if hostRating <= 1500 || guestRating >= 1500 {
					t.Fatalf("White host won but ratings reversed: host=%f guest=%f", hostRating, guestRating)
				}
			} else if guestRating <= 1500 || hostRating >= 1500 {
				t.Fatalf("Black guest won but ratings reversed: host=%f guest=%f", hostRating, guestRating)
			}
		})
	}
}
