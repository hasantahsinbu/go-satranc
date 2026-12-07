package storage

import (
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestPhase9StudyAndGeneratedPuzzlePersistence(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	start := chess.NewGame()
	now := time.Now().UTC()
	tree := []*chess.TreeNode{{
		NodeID: "1", Ply: 1, SAN: "e4", Comment: "Merkez",
		Arrows:     []chess.TreeNodeArrow{{From: "e2", To: "e4", Color: "green"}},
		Highlights: []string{"e4"},
		Variations: []*chess.TreeNode{{NodeID: "2", Ply: 2, SAN: "e5"}},
	}}
	study := StudyRecord{
		ID: "s1", OwnerID: "u1", Name: "Tree", CreatedAt: now, UpdatedAt: now,
		Chapters: []StudyChapter{{
			ID: "c1", Name: "Chapter", PGN: "1. e4 e5 *", StartFEN: start.FEN(),
			Tree: tree, NAGs: map[string]string{"1": "$1"},
			Comments: map[string]string{"1": "Merkez"},
			Arrows:   []StudyArrow{{From: "e2", To: "e4", Color: "green"}}, Highlights: []string{"e4"},
		}},
	}
	if err := store.PutStudy(study); err != nil {
		t.Fatal(err)
	}
	puzzle := CustomPuzzle{
		ID: "gp-1", OwnerID: "u1", FEN: start.FEN(), Solution: "e2e4,e7e5",
		Canonical: "canon", Public: false, CreatedAt: now,
		Source: "generated", GameID: "g1", Title: "Çatal · 1. hamle",
		Theme: "fork", Motif: "fork", Rating: 1234, Variant: "standard",
		States: []string{start.FEN(), "after1", "after2"},
	}
	if err := store.PutCustomPuzzle(puzzle); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	gotStudy, found, err := reopened.GetStudy("s1")
	if err != nil || !found {
		t.Fatalf("study: %v found=%v", err, found)
	}
	if len(gotStudy.Chapters) != 1 || len(gotStudy.Chapters[0].Tree) != 1 {
		t.Fatalf("tree lost: %+v", gotStudy.Chapters)
	}
	chapter := gotStudy.Chapters[0]
	if chapter.StartFEN != start.FEN() || chapter.Tree[0].Comment != "Merkez" ||
		len(chapter.Tree[0].Arrows) != 1 || chapter.Tree[0].Variations[0].SAN != "e5" {
		t.Fatalf("chapter fields lost: %+v", chapter)
	}
	gotPuzzle, found, err := reopened.GetCustomPuzzle("gp-1")
	if err != nil || !found {
		t.Fatalf("puzzle: %v found=%v", err, found)
	}
	if gotPuzzle.Source != "generated" || gotPuzzle.GameID != "g1" || gotPuzzle.Motif != "fork" ||
		gotPuzzle.Rating != 1234 || gotPuzzle.Variant != "standard" || len(gotPuzzle.States) != 3 {
		t.Fatalf("generated fields lost: %+v", gotPuzzle)
	}

	// Full backup/restore keeps both additive record shapes.
	archive, err := CreateBackup(reopened, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	restoreDir := t.TempDir()
	if err := RestoreBackup(restoreDir, archive); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(restoreDir)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	restoredStudy, found, _ := restored.GetStudy("s1")
	if !found || len(restoredStudy.Chapters[0].Tree) != 1 {
		t.Fatalf("backup lost study tree: %+v", restoredStudy)
	}
	restoredPuzzle, found, _ := restored.GetCustomPuzzle("gp-1")
	if !found || restoredPuzzle.Source != "generated" || len(restoredPuzzle.States) != 3 {
		t.Fatalf("backup lost generated puzzle: %+v", restoredPuzzle)
	}
}
