package server

import (
	"testing"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

func ratingTestManager(t *testing.T) (*Manager, storage.Store) {
	t.Helper()
	store, err := storage.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"host", "guest"} {
		if err := store.PutUser(storage.User{ID: id, Username: id}); err != nil {
			store.Close()
			t.Fatal(err)
		}
	}
	mgr := newTestManager()
	mgr.SetStore(store)
	return mgr, store
}

func TestPrivateAndCustomRoomsDoNotTouchRatingsOrLeague(t *testing.T) {
	mgr, store := ratingTestManager(t)
	defer store.Close()
	if _, err := mgr.League().Join("host"); err != nil {
		t.Fatal(err)
	}
	if _, err := mgr.League().Join("guest"); err != nil {
		t.Fatal(err)
	}
	private, _ := mgr.Rooms().CreateWithVisibility(Settings{Variant: string(chess.VariantStandard)}, chess.White, false)
	private.mu.Lock()
	private.Host.Identity = "host"
	private.Guest = &Seat{ID: "guest-1", Token: "gt", Identity: "guest", Color: chess.Black, Connected: true}
	private.mu.Unlock()
	result := chess.Win(chess.White, "checkmate")
	mgr.recordProgressForRoom(private, result)
	mgr.Ratings().RecordRoomResult(private, result)
	if host, ok := mgr.League().Membership("host"); !ok || host.Points != 0 {
		t.Fatalf("private room awarded league points: %+v", host)
	}
	if _, ok, _ := store.GetRating("host", "standard"); ok {
		t.Fatal("private room wrote a Glicko rating")
	}

	// A non-canonical/custom variant that normalizes to standard must never
	// land in the standard rating pool.
	custom := &Room{ID: "custom-room", IsPublic: true,
		Host: &Seat{ID: "host", Color: chess.White}, Guest: &Seat{ID: "guest", Color: chess.Black},
		Settings: Settings{Variant: "custom:geometry-10x8"}}
	mgr.Ratings().RecordRoomResult(custom, result)
	if _, ok, _ := store.GetRating("host", "standard"); ok {
		t.Fatal("custom variant corrupted the standard rating")
	}

	// A public standard room remains rated.
	public, _ := mgr.Rooms().CreateWithVisibility(Settings{Variant: string(chess.VariantStandard), BaseSeconds: 180}, chess.White, true)
	public.mu.Lock()
	public.Host.Identity = "host"
	public.Guest = &Seat{ID: "guest-2", Token: "gt2", Identity: "guest", Color: chess.Black, Connected: true}
	public.mu.Unlock()
	mgr.Ratings().RecordRoomResult(public, result)
	rating, ok, err := store.GetRating("host", "standard")
	if err != nil || !ok || rating.Rating <= 1500 {
		t.Fatalf("public standard win did not rate: %+v %v %v", rating, ok, err)
	}
}
