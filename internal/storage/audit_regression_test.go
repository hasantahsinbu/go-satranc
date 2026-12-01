package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestSegmentOnlyRecoveryAfterSnapshotLoss(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u1", Username: "segment-survivor"}); err != nil {
		t.Fatal(err)
	}
	if err := store.RotateSegments(); err != nil {
		t.Fatalf("RotateSegments: %v", err)
	}
	if err := os.Remove(filepath.Join(dir, snapshotFile)); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("Open from segment: %v", err)
	}
	defer reopened.Close()
	got, found, err := reopened.GetUser("u1")
	if err != nil || !found || got.Username != "segment-survivor" {
		t.Fatalf("segment-only recovery = %+v, found=%v, err=%v", got, found, err)
	}
}

func TestSegmentRoundTripChecksum(t *testing.T) {
	dir := t.TempDir()
	want := []logEvent{
		{Kind: "user.put", Payload: json.RawMessage(`{"id":"u1","username":"Alice"}`)},
		{Kind: "game.put", Payload: json.RawMessage(`{"id":"g1","variant":"standard"}`)},
	}
	if err := WriteSegment(dir, 7, want); err != nil {
		t.Fatalf("WriteSegment: %v", err)
	}
	got, err := readSegmentFile(filepath.Join(dir, segmentName(7)), 7)
	if err != nil {
		t.Fatalf("valid segment rejected: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("replayed %d events, want %d", len(got), len(want))
	}
	for i := range want {
		if got[i].Kind != want[i].Kind || string(got[i].Payload) != string(want[i].Payload) {
			t.Errorf("event %d = %#v, want %#v", i, got[i], want[i])
		}
	}
	replayed, lastGen, err := ReadSegments(dir, 0)
	if err != nil {
		t.Fatalf("ReadSegments: %v", err)
	}
	if lastGen != 7 || len(replayed) != len(want) {
		t.Fatalf("ReadSegments returned generation %d and %d events, want 7 and %d", lastGen, len(replayed), len(want))
	}
}
