package storage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func validAuditArchive(t *testing.T, archive BackupArchive) BackupArchive {
	t.Helper()
	if archive.Version == 0 {
		archive.Version = BackupVersion
	}
	if archive.CreatedAt.IsZero() {
		archive.CreatedAt = time.Unix(1700000000, 0).UTC()
	}
	checksum, err := BackupChecksumFor(archive)
	if err != nil {
		t.Fatal(err)
	}
	archive.Checksum = checksum
	return archive
}

func TestOwnerBackupImportRejectsForeignCollisionBeforeWriting(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	originalOwner := User{ID: "u1", Username: "owner", PasswordHash: "owner-hash"}
	foreignAnalysis := AnalysisRecord{ID: "shared-id", UserID: "u2", Name: "foreign"}
	if err := store.PutUser(originalOwner); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u2", Username: "other", PasswordHash: "other-hash"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutAnalysis(foreignAnalysis); err != nil {
		t.Fatal(err)
	}
	archive := validAuditArchive(t, BackupArchive{
		Users:    []BackupUser{{ID: "u1", Username: "changed"}},
		Analyses: []AnalysisRecord{{ID: "shared-id", UserID: "u1", Name: "takeover"}},
		Studies:  []StudyRecord{{ID: "must-not-be-written", OwnerID: "u1"}},
	})
	if err := RestoreRecordsForOwner(store, archive, "u1"); err == nil {
		t.Fatal("foreign analysis ID collision was accepted")
	}
	gotUser, found, err := store.GetUser("u1")
	if err != nil || !found {
		t.Fatalf("owner missing after rejected import: %+v, %v", gotUser, err)
	}
	if gotUser.Username != originalOwner.Username || gotUser.PasswordHash != originalOwner.PasswordHash {
		t.Fatalf("rejected import partially changed owner: %+v", gotUser)
	}
	gotAnalysis, found, err := store.GetAnalysis(foreignAnalysis.ID)
	if err != nil || !found || gotAnalysis.UserID != "u2" || gotAnalysis.Name != "foreign" {
		t.Fatalf("foreign analysis was changed: %+v, found=%v, err=%v", gotAnalysis, found, err)
	}
	if _, found, err := store.GetStudy("must-not-be-written"); err != nil || found {
		t.Fatalf("later record was written by rejected import: found=%v, err=%v", found, err)
	}
}

func TestOwnerBackupImportRejectsLateForeignEventBeforeWriting(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(User{ID: "u1", Username: "before", PasswordHash: "hash"}); err != nil {
		t.Fatal(err)
	}
	if err := store.PutGame(GameRecord{ID: "foreign-game", WhiteID: "u2"}); err != nil {
		t.Fatal(err)
	}
	archive := validAuditArchive(t, BackupArchive{
		Users:   []BackupUser{{ID: "u1", Username: "after"}},
		Studies: []StudyRecord{{ID: "owned-study", OwnerID: "u1"}},
		Events:  []GameEvent{{ID: "foreign-event", GameID: "foreign-game", Seq: 1}},
	})
	if err := RestoreRecordsForOwner(store, archive, "u1"); err == nil {
		t.Fatal("event for a foreign game was accepted")
	}
	user, _, _ := store.GetUser("u1")
	if user.Username != "before" || user.PasswordHash != "hash" {
		t.Fatalf("late rejection partially imported the user: %+v", user)
	}
	if _, found, _ := store.GetStudy("owned-study"); found {
		t.Fatal("late rejection partially imported an earlier record")
	}
}

func TestOwnerBackupImportRoundTripPreservesPasswordAndEvents(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.PutUser(User{ID: "u1", Username: "before", PasswordHash: "keep-this-hash"}); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000001, 0).UTC()
	archive := validAuditArchive(t, BackupArchive{
		CreatedAt: now,
		Users:     []BackupUser{{ID: "u1", Username: "after", EmailHash: "email", CreatedAt: now}},
		Games:     []GameRecord{{ID: "g1", WhiteID: "u1", BlackID: "u2", CreatedAt: now}},
		Events:    []GameEvent{{ID: "e1", GameID: "g1", Seq: 1, Type: "move", Payload: "e2e4", CreatedAt: now}},
		Ratings:   []Rating{{UserID: "u1", Variant: "standard", Rating: 1500}},
		Tournaments: []TournamentRecord{{
			ID: "t1", HostID: "u1", Status: "open", CreatedAt: now,
		}},
		Analyses:    []AnalysisRecord{{ID: "a1", UserID: "u1", Name: "analysis"}},
		Repertoires: []RepertoireRecord{{ID: "r1", OwnerID: "u1", Name: "repertoire"}},
		Reviews:     []ReviewRecord{{ID: "rv1", OwnerID: "u1", RepertoireID: "r1"}},
		PuzzleProgress: []PuzzleProgressRecord{{
			UserID: "u1", Rating: 1200, SolvedIDs: []string{"p1"},
		}},
		Studies:      []StudyRecord{{ID: "s1", OwnerID: "u1", Name: "study"}},
		RushSessions: []RushSession{{ID: "rs1", OwnerID: "u1", Mode: "rush"}},
		RushBests:    []RushBest{{OwnerID: "u1", Mode: "rush", Score: 42}},
		CustomPuzzles: []CustomPuzzle{{
			ID: "cp1", OwnerID: "u1", FEN: "8/8/8/8/8/8/8/4K3 w - - 0 1",
		}},
		Articles: []Article{{
			ID: "article1", OwnerID: "u1", Title: "article", Status: "published",
		}},
		ArticleReactions: []ArticleReaction{{
			ArticleID: "article1", UserID: "u1", Kind: "bookmark", At: now,
		}},
		ArticleComments: []ArticleComment{{
			ID: "comment1", ArticleID: "article1", AuthorID: "u1", Text: "comment",
		}},
	})
	// Re-importing the same owner archive must be idempotent as well as lossless.
	for attempt := 0; attempt < 2; attempt++ {
		if err := RestoreRecordsForOwner(store, archive, "u1"); err != nil {
			t.Fatalf("owner import %d: %v", attempt+1, err)
		}
	}
	user, found, err := store.GetUser("u1")
	if err != nil || !found || user.Username != "after" || user.PasswordHash != "keep-this-hash" {
		t.Fatalf("credentials or user changed incorrectly: %+v, found=%v, err=%v", user, found, err)
	}
	events, err := store.GameEvents("g1")
	if err != nil || len(events) != 1 || events[0].ID != "e1" {
		t.Fatalf("events did not round trip exactly once: %+v, %v", events, err)
	}
	if _, found, _ := store.GetTournament("t1"); !found {
		t.Error("tournament was not restored")
	}
	if _, found, _ := store.GetAnalysis("a1"); !found {
		t.Error("analysis was not restored")
	}
	if _, found, _ := store.GetReview("rv1"); !found {
		t.Error("review was not restored")
	}
	if _, found, _ := store.GetStudy("s1"); !found {
		t.Error("study was not restored")
	}
	if _, found, _ := store.GetRepertoire("r1"); !found {
		t.Error("repertoire was not restored")
	}
	if _, found, _ := store.GetPuzzleProgress("u1"); !found {
		t.Error("puzzle progress was not restored")
	}
	if _, found, _ := store.GetRushSession("rs1"); !found {
		t.Error("rush session was not restored")
	}
	if best, found, _ := store.GetRushBest("u1", "rush"); !found || best.Score != 42 {
		t.Errorf("rush best was not restored: %+v, found=%v", best, found)
	}
	if _, found, _ := store.GetCustomPuzzle("cp1"); !found {
		t.Error("custom puzzle was not restored")
	}
	if _, found, _ := store.GetArticle("article1"); !found {
		t.Error("article was not restored")
	}
	if !store.HasArticleReaction("article1", "u1", "bookmark") {
		t.Error("article reaction was not restored")
	}
	if _, found, _ := store.GetArticleComment("comment1"); !found {
		t.Error("article comment was not restored")
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(store.dir)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	user, found, err = reopened.GetUser("u1")
	if err != nil || !found || user.PasswordHash != "keep-this-hash" {
		t.Fatalf("atomic import replay erased credentials: %+v, found=%v, err=%v", user, found, err)
	}
}

func TestFullBackupRoundTripIncludesEveryPortableRecord(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Unix(1700000002, 0).UTC()
	writes := []func() error{
		func() error {
			return store.PutUser(User{ID: "u1", Username: "owner", PasswordHash: "not-exported", CreatedAt: now})
		},
		func() error { return store.PutSession(Session{Token: "not-exported", UserID: "u1"}) },
		func() error { return store.PutGame(GameRecord{ID: "g1", WhiteID: "u1", CreatedAt: now}) },
		func() error { return store.AppendGameEvent(GameEvent{ID: "e1", GameID: "g1", Seq: 1, Payload: "e2e4"}) },
		func() error { return store.AppendGameEvent(GameEvent{ID: "orphan", GameID: "deleted-game", Seq: 1}) },
		func() error { return store.PutRating(Rating{UserID: "u1", Variant: "standard", Rating: 1500}) },
		func() error { return store.PutTournament(TournamentRecord{ID: "t1", HostID: "u1"}) },
		func() error { return store.PutAnalysis(AnalysisRecord{ID: "a1", UserID: "u1", Name: "saved"}) },
		func() error { return store.PutRepertoire(RepertoireRecord{ID: "r1", OwnerID: "u1"}) },
		func() error { return store.PutReview(ReviewRecord{ID: "rv1", OwnerID: "u1"}) },
		func() error { return store.PutPuzzleProgress(PuzzleProgressRecord{UserID: "u1", Rating: 1300}) },
		func() error { return store.PutStudy(StudyRecord{ID: "s1", OwnerID: "u1"}) },
		func() error { return store.PutRushSession(RushSession{ID: "rs1", OwnerID: "u1", Mode: "rush"}) },
		func() error { return store.PutRushBest(RushBest{OwnerID: "u1", Mode: "survival", Score: 99}) },
		func() error { return store.PutCustomPuzzle(CustomPuzzle{ID: "cp1", OwnerID: "u1"}) },
		func() error {
			return store.PutArticle(Article{
				ID: "article1", OwnerID: "u1", Title: "article", Tags: []string{"tag"},
				Blocks: []ContentBlock{{Type: "text", Text: "body"}}, Status: "published",
			})
		},
		func() error {
			return store.PutArticleReaction(ArticleReaction{ArticleID: "article1", UserID: "u1", Kind: "upvote", At: now})
		},
		func() error {
			return store.PutArticleComment(ArticleComment{ID: "comment1", ArticleID: "article1", AuthorID: "u1", Text: "text"})
		},
	}
	for i, write := range writes {
		if err := write(); err != nil {
			t.Fatalf("fixture write %d: %v", i, err)
		}
	}
	archive, err := CreateBackup(store, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if len(archive.Analyses) != 1 {
		t.Fatalf("full backup omitted analyses: %+v", archive.Analyses)
	}
	if len(archive.Events) != 2 {
		t.Fatalf("full backup omitted an event stream: %+v", archive.Events)
	}
	if len(archive.RushBests) != 1 || archive.RushBests[0].Mode != "survival" {
		t.Fatalf("full backup omitted a best without a matching session: %+v", archive.RushBests)
	}
	if len(archive.Articles) != 1 || len(archive.ArticleReactions) != 1 || len(archive.ArticleComments) != 1 {
		t.Fatalf("full backup omitted article repositories: %+v", archive)
	}
	target := filepath.Join(t.TempDir(), "restored")
	if err := RestoreBackup(target, archive); err != nil {
		t.Fatal(err)
	}
	restored, err := Open(target)
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	roundTrip, err := CreateBackup(restored, now)
	if err != nil {
		t.Fatal(err)
	}
	if roundTrip.Checksum != archive.Checksum {
		t.Fatalf("full backup round trip changed records:\nfirst:  %+v\nsecond: %+v", archive, roundTrip)
	}
	if _, found, _ := restored.GetSession("not-exported"); found {
		t.Fatal("session credentials were included in a portable backup")
	}
	users, err := restored.ListUsers()
	if err != nil || len(users) != 1 || users[0].PasswordHash != "" {
		t.Fatalf("password hash was not redacted: %+v, %v", users, err)
	}
}

func TestOpenRejectsCorruptSnapshotWithoutVerifiedFullLog(t *testing.T) {
	for _, withPostCompactionWrite := range []bool{false, true} {
		t.Run(map[bool]string{false: "empty-log", true: "post-compaction-log"}[withPostCompactionWrite], func(t *testing.T) {
			dir := t.TempDir()
			store, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.PutUser(User{ID: "u1", Username: "snapshot-only"}); err != nil {
				t.Fatal(err)
			}
			if err := store.Compact(); err != nil {
				t.Fatal(err)
			}
			if withPostCompactionWrite {
				if err := store.PutUser(User{ID: "u2", Username: "tail-only"}); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(dir, snapshotFile), []byte("not json"), 0o600); err != nil {
				t.Fatal(err)
			}
			if reopened, err := Open(dir); err == nil {
				reopened.Close()
				t.Fatal("corrupt compacted snapshot opened from an incomplete log")
			}
		})
	}
}

func TestOpenRejectsMissingCompactedSnapshot(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u1", Username: "snapshot-only"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Compact(); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u2", Username: "tail-only"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(dir, snapshotFile)); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(dir); err == nil {
		reopened.Close()
		t.Fatal("missing compacted snapshot opened from a suffix-only log")
	}
}

func TestOpenRejectsMalformedTerminatedLogRecord(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u1", Username: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Compact(); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u2", Username: "two"}); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(dir, eventsFile), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString("not-json\n"); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u3", Username: "three"}); err != nil {
		t.Fatal(err)
	}
	if reopened, err := Open(dir); err == nil {
		reopened.Close()
		t.Fatal("malformed terminated log record was silently skipped")
	}
}

func TestOpenRepairsOnlyIncompleteTailBeforeNewWrites(t *testing.T) {
	dir := t.TempDir()
	store, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u1", Username: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Compact(); err != nil {
		t.Fatal(err)
	}
	if err := store.PutUser(User{ID: "u2", Username: "two"}); err != nil {
		t.Fatal(err)
	}
	if err := store.Snapshot(); err != nil {
		t.Fatal(err)
	}
	file, err := os.OpenFile(filepath.Join(dir, eventsFile), os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.WriteString(`{"kind":"user.put"`); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dir)
	if err != nil {
		t.Fatalf("valid incomplete tail was not tolerated: %v", err)
	}
	if err := reopened.PutUser(User{ID: "u3", Username: "three"}); err != nil {
		t.Fatal(err)
	}
	// Deliberately do not Close reopened: u3 must be recovered from the log.
	crashed, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer crashed.Close()
	for _, id := range []string{"u1", "u2", "u3"} {
		if _, found, err := crashed.GetUser(id); err != nil || !found {
			t.Errorf("%s was lost around tail repair: found=%v, err=%v", id, found, err)
		}
	}
}

func TestOpenRejectsInvalidSnapshotLogOffsets(t *testing.T) {
	for _, test := range []struct {
		name   string
		offset int64
	}{
		{name: "negative", offset: -1},
		{name: "inside-record", offset: 1},
		{name: "beyond-eof", offset: 1 << 30},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			store, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			if err := store.PutUser(User{ID: "u1", Username: "one"}); err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, snapshotFile)
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			var snapshot map[string]any
			if err := json.Unmarshal(data, &snapshot); err != nil {
				t.Fatal(err)
			}
			snapshot["logOffset"] = test.offset
			data, err = json.Marshal(snapshot)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if reopened, err := Open(dir); err == nil {
				reopened.Close()
				t.Fatalf("invalid log offset %d was accepted", test.offset)
			}
		})
	}
}

func TestRestoreBackupRejectsEveryNonEmptyRepository(t *testing.T) {
	tests := []struct {
		name  string
		write func(*FileStore) error
	}{
		{name: "users", write: func(s *FileStore) error { return s.PutUser(User{ID: "u"}) }},
		{name: "sessions", write: func(s *FileStore) error { return s.PutSession(Session{Token: "t"}) }},
		{name: "games", write: func(s *FileStore) error { return s.PutGame(GameRecord{ID: "g"}) }},
		{name: "events", write: func(s *FileStore) error { return s.AppendGameEvent(GameEvent{GameID: "g", Seq: 1}) }},
		{name: "ratings", write: func(s *FileStore) error { return s.PutRating(Rating{UserID: "u"}) }},
		{name: "tournaments", write: func(s *FileStore) error { return s.PutTournament(TournamentRecord{ID: "t"}) }},
		{name: "analyses", write: func(s *FileStore) error { return s.PutAnalysis(AnalysisRecord{ID: "a"}) }},
		{name: "repertoires", write: func(s *FileStore) error { return s.PutRepertoire(RepertoireRecord{ID: "r"}) }},
		{name: "reviews", write: func(s *FileStore) error { return s.PutReview(ReviewRecord{ID: "r"}) }},
		{name: "puzzle-progress", write: func(s *FileStore) error { return s.PutPuzzleProgress(PuzzleProgressRecord{UserID: "u"}) }},
		{name: "studies", write: func(s *FileStore) error { return s.PutStudy(StudyRecord{ID: "s"}) }},
		{name: "rush-sessions", write: func(s *FileStore) error { return s.PutRushSession(RushSession{ID: "r"}) }},
		{name: "rush-bests", write: func(s *FileStore) error { return s.PutRushBest(RushBest{OwnerID: "u"}) }},
		{name: "custom-puzzles", write: func(s *FileStore) error { return s.PutCustomPuzzle(CustomPuzzle{ID: "c"}) }},
		{name: "articles", write: func(s *FileStore) error { return s.PutArticle(Article{ID: "a"}) }},
		{name: "article-reactions", write: func(s *FileStore) error { return s.PutArticleReaction(ArticleReaction{ArticleID: "a", UserID: "u"}) }},
		{name: "article-comments", write: func(s *FileStore) error { return s.PutArticleComment(ArticleComment{ID: "c"}) }},
		{name: "session-epochs", write: func(s *FileStore) error { return s.PutEpochs(map[string]uint64{"u": 1}) }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			target := t.TempDir()
			store, err := Open(target)
			if err != nil {
				t.Fatal(err)
			}
			if err := test.write(store); err != nil {
				t.Fatal(err)
			}
			if err := store.Close(); err != nil {
				t.Fatal(err)
			}
			if err := RestoreBackup(target, validAuditArchive(t, BackupArchive{})); err == nil {
				t.Fatal("restore accepted a non-empty target")
			}
		})
	}
}
