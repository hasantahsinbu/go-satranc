package storage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"
)

// V30-45/46: versioned, checksummed, stdlib-only backup archive. Session
// credentials and password hashes are never included. Older archives without
// a version field are migrated on restore by treating them as version 1.
const BackupVersion = 2

var (
	ErrBackupChecksum = errors.New("backup checksum mismatch")
	ErrBackupVersion  = errors.New("unsupported backup version")
)

// BackupUser omits authentication secrets from a portable archive.
type BackupUser struct {
	ID        string    `json:"id"`
	Username  string    `json:"username"`
	EmailHash string    `json:"emailHash,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// BackupArchive is the complete portable user-data record set.
type BackupArchive struct {
	Version       int                 `json:"version"`
	CreatedAt     time.Time           `json:"createdAt"`
	Users         []BackupUser        `json:"users,omitempty"`
	Games         []GameRecord        `json:"games,omitempty"`
	Events        []GameEvent         `json:"events,omitempty"`
	Ratings       []Rating            `json:"ratings,omitempty"`
	Tournaments   []TournamentRecord  `json:"tournaments,omitempty"`
	Analyses      []AnalysisRecord    `json:"analyses,omitempty"`
	Repertoires   []RepertoireRecord  `json:"repertoires,omitempty"`
	Reviews       []ReviewRecord      `json:"reviews,omitempty"`
	PuzzleProgress []PuzzleProgressRecord `json:"puzzleProgress,omitempty"`
	Studies       []StudyRecord       `json:"studies,omitempty"`
	RushSessions  []RushSession       `json:"rushSessions,omitempty"`
	RushBests     []RushBest          `json:"rushBests,omitempty"`
	CustomPuzzles []CustomPuzzle      `json:"customPuzzles,omitempty"`
	Checksum      string              `json:"checksum"`
}

type archiveWithoutChecksum struct {
	Version       int                    `json:"version"`
	CreatedAt     time.Time              `json:"createdAt"`
	Users         []BackupUser           `json:"users,omitempty"`
	Games         []GameRecord           `json:"games,omitempty"`
	Events        []GameEvent            `json:"events,omitempty"`
	Ratings       []Rating               `json:"ratings,omitempty"`
	Tournaments   []TournamentRecord     `json:"tournaments,omitempty"`
	Analyses      []AnalysisRecord       `json:"analyses,omitempty"`
	Repertoires   []RepertoireRecord     `json:"repertoires,omitempty"`
	Reviews       []ReviewRecord         `json:"reviews,omitempty"`
	PuzzleProgress []PuzzleProgressRecord `json:"puzzleProgress,omitempty"`
	Studies       []StudyRecord          `json:"studies,omitempty"`
	RushSessions  []RushSession          `json:"rushSessions,omitempty"`
	RushBests     []RushBest             `json:"rushBests,omitempty"`
	CustomPuzzles []CustomPuzzle         `json:"customPuzzles,omitempty"`
}

func archiveChecksum(a BackupArchive) (string, error) {
	data, err := json.Marshal(archiveWithoutChecksum{
		Version: a.Version, CreatedAt: a.CreatedAt, Users: a.Users, Games: a.Games,
		Events: a.Events, Ratings: a.Ratings, Tournaments: a.Tournaments,
		Analyses: a.Analyses, Repertoires: a.Repertoires, Reviews: a.Reviews,
		PuzzleProgress: a.PuzzleProgress, Studies: a.Studies, RushSessions: a.RushSessions,
		RushBests: a.RushBests, CustomPuzzles: a.CustomPuzzles,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// CreateBackup snapshots every record type from a store into an ordered,
// deterministic archive. Sessions are deliberately absent.
func CreateBackup(store Store, now time.Time) (BackupArchive, error) {
	out := BackupArchive{Version: BackupVersion, CreatedAt: now.UTC()}
	users, err := store.ListUsers()
	if err != nil {
		return out, err
	}
	for _, u := range users {
		out.Users = append(out.Users, BackupUser{ID: u.ID, Username: u.Username, EmailHash: u.EmailHash, CreatedAt: u.CreatedAt})
	}
	sort.Slice(out.Users, func(i, j int) bool { return out.Users[i].ID < out.Users[j].ID })
	if out.Games, err = store.ListGames(); err != nil {
		return out, err
	}
	sort.Slice(out.Games, func(i, j int) bool { return out.Games[i].ID < out.Games[j].ID })
	for _, game := range out.Games {
		evs, err := store.GameEvents(game.ID)
		if err != nil {
			return out, err
		}
		out.Events = append(out.Events, evs...)
	}
	sort.Slice(out.Events, func(i, j int) bool {
		if out.Events[i].GameID != out.Events[j].GameID {
			return out.Events[i].GameID < out.Events[j].GameID
		}
		return out.Events[i].Seq < out.Events[j].Seq
	})
	if out.Ratings, err = store.ListRatings(""); err != nil {
		return out, err
	}
	sort.Slice(out.Ratings, func(i, j int) bool {
		if out.Ratings[i].UserID != out.Ratings[j].UserID {
			return out.Ratings[i].UserID < out.Ratings[j].UserID
		}
		return out.Ratings[i].Variant < out.Ratings[j].Variant
	})
	if out.Tournaments, err = store.ListTournaments(); err != nil {
		return out, err
	}
	if out.Analyses, err = store.ListAnalyses(""); err != nil {
		return out, err
	}
	if out.Repertoires, err = store.ListRepertoires(""); err != nil {
		return out, err
	}
	if out.Reviews, err = store.ListReviews(""); err != nil {
		return out, err
	}
	for _, u := range users {
		progress, found, err := store.GetPuzzleProgress(u.ID)
		if err == nil && found {
			out.PuzzleProgress = append(out.PuzzleProgress, progress)
		}
		studies, err := store.ListStudies(u.ID)
		if err == nil {
			out.Studies = append(out.Studies, studies...)
		}
		sessions, err := store.ListRushSessions(u.ID)
		if err == nil {
			out.RushSessions = append(out.RushSessions, sessions...)
		}
		puzzles, err := store.ListCustomPuzzles(u.ID)
		if err == nil {
			out.CustomPuzzles = append(out.CustomPuzzles, puzzles...)
		}
	}
	// Rush bests are keyed by owner/mode; collect from sessions' owners.
	for _, session := range out.RushSessions {
		best, found, err := store.GetRushBest(session.OwnerID, session.Mode)
		if err == nil && found {
			out.RushBests = append(out.RushBests, best)
		}
	}
	out.RushBests = dedupeBests(out.RushBests)
	out.Checksum, err = archiveChecksum(out)
	return out, err
}

func dedupeBests(in []RushBest) []RushBest {
	seen := map[string]bool{}
	out := []RushBest{}
	for _, b := range in {
		key := rushBestKey(b.OwnerID, b.Mode)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, b)
	}
	sort.Slice(out, func(i, j int) bool {
		return rushBestKey(out[i].OwnerID, out[i].Mode) < rushBestKey(out[j].OwnerID, out[j].Mode)
	})
	return out
}

// VerifyBackup validates the version and the content checksum. Archives
// without a version field are migrated to version 1 before verification.
func VerifyBackup(in BackupArchive) error {
	if in.Version == 0 {
		in.Version = 1
	}
	if in.Version > BackupVersion {
		return ErrBackupVersion
	}
	want, err := archiveChecksum(in)
	if err != nil {
		return err
	}
	if want != in.Checksum {
		return ErrBackupChecksum
	}
	for _, token := range []string{"Token", "token", "PasswordHash", "passwordHash"} {
		data, _ := json.Marshal(in)
		if containsJSONKey(data, token) {
			return fmt.Errorf("archive contains forbidden key %q", token)
		}
	}
	return nil
}

func containsJSONKey(data []byte, key string) bool {
	var raw map[string]any
	if json.Unmarshal(data, &raw) != nil {
		return false
	}
	if _, ok := raw[key]; ok {
		return true
	}
	for _, value := range raw {
		switch v := value.(type) {
		case map[string]any:
			if containsJSONKey(mustJSON(v), key) {
				return true
			}
		case []any:
			for _, item := range v {
				if m, ok := item.(map[string]any); ok && containsJSONKey(mustJSON(m), key) {
					return true
				}
			}
		}
	}
	return false
}

func mustJSON(v any) []byte {
	data, _ := json.Marshal(v)
	return data
}

// BackupChecksumFor computes the content checksum for a filtered archive.
func BackupChecksumFor(a BackupArchive) (string, error) { return archiveChecksum(a) }

// RestoreRecordsForOwner imports only records belonging to owner into an
// existing store. Any foreign record aborts the whole operation.
func RestoreRecordsForOwner(store Store, archive BackupArchive, owner string) error {
	for _, u := range archive.Users {
		if u.ID != owner {
			return fmt.Errorf("archive contains a foreign user record")
		}
	}
	for _, game := range archive.Games {
		if game.WhiteID != owner && game.BlackID != owner {
			return fmt.Errorf("archive contains a foreign game record")
		}
	}
	for _, rating := range archive.Ratings {
		if rating.UserID != owner {
			return fmt.Errorf("archive contains a foreign rating")
		}
	}
	for _, analysis := range archive.Analyses {
		if analysis.UserID != owner {
			return fmt.Errorf("archive contains a foreign analysis")
		}
	}
	for _, repertoire := range archive.Repertoires {
		if repertoire.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign repertoire")
		}
	}
	for _, review := range archive.Reviews {
		if review.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign review")
		}
	}
	for _, progress := range archive.PuzzleProgress {
		if progress.UserID != owner {
			return fmt.Errorf("archive contains a foreign progress record")
		}
	}
	for _, study := range archive.Studies {
		if study.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign study")
		}
	}
	for _, session := range archive.RushSessions {
		if session.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign rush session")
		}
	}
	for _, best := range archive.RushBests {
		if best.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign best score")
		}
	}
	for _, puzzle := range archive.CustomPuzzles {
		if puzzle.OwnerID != owner {
			return fmt.Errorf("archive contains a foreign puzzle")
		}
	}
	for _, u := range archive.Users {
		if err := store.PutUser(User{ID: u.ID, Username: u.Username, EmailHash: u.EmailHash, CreatedAt: u.CreatedAt}); err != nil {
			return err
		}
	}
	for _, game := range archive.Games {
		if err := store.PutGame(game); err != nil {
			return err
		}
	}
	for _, rating := range archive.Ratings {
		if err := store.PutRating(rating); err != nil {
			return err
		}
	}
	for _, analysis := range archive.Analyses {
		if err := store.PutAnalysis(analysis); err != nil {
			return err
		}
	}
	for _, repertoire := range archive.Repertoires {
		if err := store.PutRepertoire(repertoire); err != nil {
			return err
		}
	}
	for _, progress := range archive.PuzzleProgress {
		if err := store.PutPuzzleProgress(progress); err != nil {
			return err
		}
	}
	for _, session := range archive.RushSessions {
		if err := store.PutRushSession(session); err != nil {
			return err
		}
	}
	for _, best := range archive.RushBests {
		if err := store.PutRushBest(best); err != nil {
			return err
		}
	}
	for _, puzzle := range archive.CustomPuzzles {
		if err := store.PutCustomPuzzle(puzzle); err != nil {
			return err
		}
	}
	return nil
}

// RestoreBackup writes an archive into a fresh, isolated store. The caller
// supplies the target directory; this function never opens the production
// directory and refuses a non-empty target that already has a store.
func RestoreBackup(targetDir string, archive BackupArchive) error {
	if err := VerifyBackup(archive); err != nil {
		return err
	}
	store, err := Open(targetDir)
	if err != nil {
		return err
	}
	defer store.Close()
	if len(store.snap.Users)+len(store.snap.Games)+len(store.snap.RushSessions) > 0 {
		return errors.New("refusing to restore over a non-empty store")
	}
	for _, u := range archive.Users {
		if err := store.PutUser(User{ID: u.ID, Username: u.Username, EmailHash: u.EmailHash, CreatedAt: u.CreatedAt}); err != nil {
			return err
		}
	}
	for _, game := range archive.Games {
		if err := store.PutGame(game); err != nil {
			return err
		}
	}
	for _, ev := range archive.Events {
		if err := store.AppendGameEvent(ev); err != nil {
			return err
		}
	}
	for _, rating := range archive.Ratings {
		if err := store.PutRating(rating); err != nil {
			return err
		}
	}
	for _, tournament := range archive.Tournaments {
		if err := store.PutTournament(tournament); err != nil {
			return err
		}
	}
	for _, analysis := range archive.Analyses {
		if err := store.PutAnalysis(analysis); err != nil {
			return err
		}
	}
	for _, repertoire := range archive.Repertoires {
		if err := store.PutRepertoire(repertoire); err != nil {
			return err
		}
	}
	for _, review := range archive.Reviews {
		if err := store.PutReview(review); err != nil {
			return err
		}
	}
	for _, progress := range archive.PuzzleProgress {
		if err := store.PutPuzzleProgress(progress); err != nil {
			return err
		}
	}
	for _, study := range archive.Studies {
		if err := store.PutStudy(study); err != nil {
			return err
		}
	}
	for _, session := range archive.RushSessions {
		if err := store.PutRushSession(session); err != nil {
			return err
		}
	}
	for _, best := range archive.RushBests {
		if err := store.PutRushBest(best); err != nil {
			return err
		}
	}
	for _, puzzle := range archive.CustomPuzzles {
		if err := store.PutCustomPuzzle(puzzle); err != nil {
			return err
		}
	}
	return store.Snapshot()
}
