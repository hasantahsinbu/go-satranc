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

// BackupVersion is the current version of the versioned, checksummed, stdlib-only backup archive format. Session
// credentials and password hashes are never included. Older archives without
// a version field are migrated on restore by treating them as version 1.
//
// Version 3 adds the article repositories to the portable record set. The new
// fields are omitted when empty, so checksums for version 1 and 2 archives are
// still verified against their original JSON representation.
const BackupVersion = 3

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

// BackupArchive is the complete portable user-data record set. Sessions,
// revocation epochs, and password hashes are deliberately not portable.
type BackupArchive struct {
	Version          int                    `json:"version"`
	CreatedAt        time.Time              `json:"createdAt"`
	Users            []BackupUser           `json:"users,omitempty"`
	Games            []GameRecord           `json:"games,omitempty"`
	Events           []GameEvent            `json:"events,omitempty"`
	Ratings          []Rating               `json:"ratings,omitempty"`
	Tournaments      []TournamentRecord     `json:"tournaments,omitempty"`
	Analyses         []AnalysisRecord       `json:"analyses,omitempty"`
	Repertoires      []RepertoireRecord     `json:"repertoires,omitempty"`
	Reviews          []ReviewRecord         `json:"reviews,omitempty"`
	PuzzleProgress   []PuzzleProgressRecord `json:"puzzleProgress,omitempty"`
	Studies          []StudyRecord          `json:"studies,omitempty"`
	RushSessions     []RushSession          `json:"rushSessions,omitempty"`
	RushBests        []RushBest             `json:"rushBests,omitempty"`
	CustomPuzzles    []CustomPuzzle         `json:"customPuzzles,omitempty"`
	Articles         []Article              `json:"articles,omitempty"`
	ArticleReactions []ArticleReaction      `json:"articleReactions,omitempty"`
	ArticleComments  []ArticleComment       `json:"articleComments,omitempty"`
	Checksum         string                 `json:"checksum"`
}

type archiveWithoutChecksum struct {
	Version          int                    `json:"version"`
	CreatedAt        time.Time              `json:"createdAt"`
	Users            []BackupUser           `json:"users,omitempty"`
	Games            []GameRecord           `json:"games,omitempty"`
	Events           []GameEvent            `json:"events,omitempty"`
	Ratings          []Rating               `json:"ratings,omitempty"`
	Tournaments      []TournamentRecord     `json:"tournaments,omitempty"`
	Analyses         []AnalysisRecord       `json:"analyses,omitempty"`
	Repertoires      []RepertoireRecord     `json:"repertoires,omitempty"`
	Reviews          []ReviewRecord         `json:"reviews,omitempty"`
	PuzzleProgress   []PuzzleProgressRecord `json:"puzzleProgress,omitempty"`
	Studies          []StudyRecord          `json:"studies,omitempty"`
	RushSessions     []RushSession          `json:"rushSessions,omitempty"`
	RushBests        []RushBest             `json:"rushBests,omitempty"`
	CustomPuzzles    []CustomPuzzle         `json:"customPuzzles,omitempty"`
	Articles         []Article              `json:"articles,omitempty"`
	ArticleReactions []ArticleReaction      `json:"articleReactions,omitempty"`
	ArticleComments  []ArticleComment       `json:"articleComments,omitempty"`
}

func archiveChecksum(a BackupArchive) (string, error) {
	data, err := json.Marshal(archiveWithoutChecksum{
		Version: a.Version, CreatedAt: a.CreatedAt, Users: a.Users, Games: a.Games,
		Events: a.Events, Ratings: a.Ratings, Tournaments: a.Tournaments,
		Analyses: a.Analyses, Repertoires: a.Repertoires, Reviews: a.Reviews,
		PuzzleProgress: a.PuzzleProgress, Studies: a.Studies, RushSessions: a.RushSessions,
		RushBests: a.RushBests, CustomPuzzles: a.CustomPuzzles, Articles: a.Articles,
		ArticleReactions: a.ArticleReactions, ArticleComments: a.ArticleComments,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

// CreateBackup snapshots every portable record type from a store into an
// ordered, deterministic archive. Sessions, epochs, and password hashes are
// deliberately absent.
func CreateBackup(store Store, now time.Time) (BackupArchive, error) {
	if file, ok := store.(*FileStore); ok {
		// Besides giving the file-backed store a consistent point-in-time view,
		// this path includes records which Store's keyed lookup interfaces cannot
		// enumerate (orphan event streams, all rush bests, and article reactions).
		file.mu.RLock()
		defer file.mu.RUnlock()
		out := backupFromSnapshot(file.snap, now)
		checksum, err := archiveChecksum(out)
		out.Checksum = checksum
		return out, err
	}
	return createGenericBackup(store, now)
}

func backupFromSnapshot(snap snapshotData, now time.Time) BackupArchive {
	out := BackupArchive{Version: BackupVersion, CreatedAt: now.UTC()}
	for _, user := range snap.Users {
		out.Users = append(out.Users, BackupUser{
			ID: user.ID, Username: user.Username, EmailHash: user.EmailHash, CreatedAt: user.CreatedAt,
		})
	}
	for _, game := range snap.Games {
		out.Games = append(out.Games, game)
	}
	for _, events := range snap.Events {
		out.Events = append(out.Events, events...)
	}
	for _, rating := range snap.Ratings {
		out.Ratings = append(out.Ratings, rating)
	}
	for _, tournament := range snap.Tournaments {
		out.Tournaments = append(out.Tournaments, tournament)
	}
	for _, analysis := range snap.Analyses {
		out.Analyses = append(out.Analyses, analysis)
	}
	for _, repertoire := range snap.Repertoires {
		out.Repertoires = append(out.Repertoires, repertoire)
	}
	for _, review := range snap.Reviews {
		out.Reviews = append(out.Reviews, review)
	}
	for _, progress := range snap.PuzzleProgress {
		out.PuzzleProgress = append(out.PuzzleProgress, progress)
	}
	for _, study := range snap.Studies {
		out.Studies = append(out.Studies, study)
	}
	for _, session := range snap.RushSessions {
		out.RushSessions = append(out.RushSessions, session)
	}
	for _, best := range snap.RushBests {
		out.RushBests = append(out.RushBests, best)
	}
	for _, puzzle := range snap.CustomPuzzles {
		out.CustomPuzzles = append(out.CustomPuzzles, puzzle)
	}
	for _, article := range snap.Articles {
		out.Articles = append(out.Articles, article)
	}
	for _, reaction := range snap.ArticleReactions {
		out.ArticleReactions = append(out.ArticleReactions, reaction)
	}
	for _, comment := range snap.ArticleComments {
		out.ArticleComments = append(out.ArticleComments, comment)
	}
	finalizeBackup(&out)
	return out
}

// createGenericBackup retains compatibility with other Store implementations.
// Their optional article-reaction and orphan-event data cannot be enumerated by
// the historical Store interface; FileStore uses the complete path above.
func createGenericBackup(store Store, now time.Time) (BackupArchive, error) {
	out := BackupArchive{Version: BackupVersion, CreatedAt: now.UTC()}
	users, err := store.ListUsers()
	if err != nil {
		return out, err
	}
	for _, user := range users {
		out.Users = append(out.Users, BackupUser{
			ID: user.ID, Username: user.Username, EmailHash: user.EmailHash, CreatedAt: user.CreatedAt,
		})
	}
	if out.Games, err = store.ListGames(); err != nil {
		return out, err
	}
	for _, game := range out.Games {
		events, err := store.GameEvents(game.ID)
		if err != nil {
			return out, err
		}
		out.Events = append(out.Events, events...)
	}
	if out.Ratings, err = store.ListRatings(""); err != nil {
		return out, err
	}
	if out.Tournaments, err = store.ListTournaments(); err != nil {
		return out, err
	}
	for _, user := range users {
		analyses, err := store.ListAnalyses(user.ID)
		if err != nil {
			return out, err
		}
		out.Analyses = append(out.Analyses, analyses...)
	}
	if out.Repertoires, err = store.ListRepertoires(""); err != nil {
		return out, err
	}
	if out.Reviews, err = store.ListReviews(""); err != nil {
		return out, err
	}
	if out.Studies, err = store.ListStudies(""); err != nil {
		return out, err
	}
	if out.RushSessions, err = store.ListRushSessions(""); err != nil {
		return out, err
	}
	for _, user := range users {
		progress, found, err := store.GetPuzzleProgress(user.ID)
		if err != nil {
			return out, err
		}
		if found {
			out.PuzzleProgress = append(out.PuzzleProgress, progress)
		}
		puzzles, err := store.ListCustomPuzzles(user.ID)
		if err != nil {
			return out, err
		}
		out.CustomPuzzles = append(out.CustomPuzzles, puzzles...)
	}
	// The historical interface has no ListRushBests method. Derive the modes
	// visible through sessions for non-file stores; FileStore exports every key.
	for _, session := range out.RushSessions {
		best, found, err := store.GetRushBest(session.OwnerID, session.Mode)
		if err != nil {
			return out, err
		}
		if found {
			out.RushBests = append(out.RushBests, best)
		}
	}
	if out.Articles, err = store.ListArticles(); err != nil {
		return out, err
	}
	for _, article := range out.Articles {
		comments, err := store.ListArticleComments(article.ID)
		if err != nil {
			return out, err
		}
		out.ArticleComments = append(out.ArticleComments, comments...)
	}
	finalizeBackup(&out)
	out.Checksum, err = archiveChecksum(out)
	return out, err
}

func finalizeBackup(out *BackupArchive) {
	sort.Slice(out.Users, func(i, j int) bool { return out.Users[i].ID < out.Users[j].ID })
	sort.Slice(out.Games, func(i, j int) bool { return out.Games[i].ID < out.Games[j].ID })
	sort.Slice(out.Events, func(i, j int) bool {
		if out.Events[i].GameID != out.Events[j].GameID {
			return out.Events[i].GameID < out.Events[j].GameID
		}
		if out.Events[i].Seq != out.Events[j].Seq {
			return out.Events[i].Seq < out.Events[j].Seq
		}
		return out.Events[i].ID < out.Events[j].ID
	})
	sort.Slice(out.Ratings, func(i, j int) bool {
		if out.Ratings[i].UserID != out.Ratings[j].UserID {
			return out.Ratings[i].UserID < out.Ratings[j].UserID
		}
		return out.Ratings[i].Variant < out.Ratings[j].Variant
	})
	sort.Slice(out.Tournaments, func(i, j int) bool { return out.Tournaments[i].ID < out.Tournaments[j].ID })
	sort.Slice(out.Analyses, func(i, j int) bool { return out.Analyses[i].ID < out.Analyses[j].ID })
	sort.Slice(out.Repertoires, func(i, j int) bool { return out.Repertoires[i].ID < out.Repertoires[j].ID })
	sort.Slice(out.Reviews, func(i, j int) bool { return out.Reviews[i].ID < out.Reviews[j].ID })
	sort.Slice(out.PuzzleProgress, func(i, j int) bool { return out.PuzzleProgress[i].UserID < out.PuzzleProgress[j].UserID })
	sort.Slice(out.Studies, func(i, j int) bool { return out.Studies[i].ID < out.Studies[j].ID })
	sort.Slice(out.RushSessions, func(i, j int) bool { return out.RushSessions[i].ID < out.RushSessions[j].ID })
	out.RushBests = dedupeBests(out.RushBests)
	sort.Slice(out.CustomPuzzles, func(i, j int) bool { return out.CustomPuzzles[i].ID < out.CustomPuzzles[j].ID })
	sort.Slice(out.Articles, func(i, j int) bool { return out.Articles[i].ID < out.Articles[j].ID })
	sort.Slice(out.ArticleReactions, func(i, j int) bool {
		a, b := out.ArticleReactions[i], out.ArticleReactions[j]
		if a.ArticleID != b.ArticleID {
			return a.ArticleID < b.ArticleID
		}
		if a.UserID != b.UserID {
			return a.UserID < b.UserID
		}
		return a.Kind < b.Kind
	})
	sort.Slice(out.ArticleComments, func(i, j int) bool { return out.ArticleComments[i].ID < out.ArticleComments[j].ID })
}

func dedupeBests(in []RushBest) []RushBest {
	seen := map[string]bool{}
	var out []RushBest
	for _, best := range in {
		key := rushBestKey(best.OwnerID, best.Mode)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, best)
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
	if in.Version < 1 || in.Version > BackupVersion {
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

// backupImport is the internal, atomic FileStore representation of an archive.
// User records may contain an existing password hash only after owner import
// has merged it; this representation is never serialized into BackupArchive.
type backupImport struct {
	Users            []User                 `json:"users,omitempty"`
	Games            []GameRecord           `json:"games,omitempty"`
	Events           []GameEvent            `json:"events,omitempty"`
	Ratings          []Rating               `json:"ratings,omitempty"`
	Tournaments      []TournamentRecord     `json:"tournaments,omitempty"`
	Analyses         []AnalysisRecord       `json:"analyses,omitempty"`
	Repertoires      []RepertoireRecord     `json:"repertoires,omitempty"`
	Reviews          []ReviewRecord         `json:"reviews,omitempty"`
	PuzzleProgress   []PuzzleProgressRecord `json:"puzzleProgress,omitempty"`
	Studies          []StudyRecord          `json:"studies,omitempty"`
	RushSessions     []RushSession          `json:"rushSessions,omitempty"`
	RushBests        []RushBest             `json:"rushBests,omitempty"`
	CustomPuzzles    []CustomPuzzle         `json:"customPuzzles,omitempty"`
	Articles         []Article              `json:"articles,omitempty"`
	ArticleReactions []ArticleReaction      `json:"articleReactions,omitempty"`
	ArticleComments  []ArticleComment       `json:"articleComments,omitempty"`
}

// RestoreRecordsForOwner imports only records belonging to owner into an
// existing store. Every archive record and existing-ID collision is checked
// before writing. FileStore commits the complete import as one durable record,
// so a validation, write, replay, or crash boundary never exposes half an
// import. Other Store implementations retain the same complete preflight.
func RestoreRecordsForOwner(store Store, archive BackupArchive, owner string) error {
	if err := VerifyBackup(archive); err != nil {
		return err
	}
	if owner == "" {
		return errors.New("backup owner is required")
	}
	if err := validateArchiveOwnership(archive, owner); err != nil {
		return err
	}
	if atomic, ok := store.(interface {
		restoreBackupArchive(BackupArchive, string, bool, bool) error
	}); ok {
		return atomic.restoreBackupArchive(archive, owner, true, true)
	}
	plan, err := prepareBackupImport(store, archive, owner, true, true)
	if err != nil {
		return err
	}
	return writeBackupImport(store, plan)
}

func validateArchiveOwnership(archive BackupArchive, owner string) error {
	for _, user := range archive.Users {
		if user.ID != owner {
			return errors.New("archive contains a foreign user record")
		}
	}
	for _, game := range archive.Games {
		if game.WhiteID != owner && game.BlackID != owner {
			return errors.New("archive contains a foreign game record")
		}
	}
	for _, rating := range archive.Ratings {
		if rating.UserID != owner {
			return errors.New("archive contains a foreign rating")
		}
	}
	for _, tournament := range archive.Tournaments {
		if tournament.HostID != owner {
			return errors.New("archive contains a foreign tournament")
		}
	}
	for _, analysis := range archive.Analyses {
		if analysis.UserID != owner {
			return errors.New("archive contains a foreign analysis")
		}
	}
	for _, repertoire := range archive.Repertoires {
		if repertoire.OwnerID != owner {
			return errors.New("archive contains a foreign repertoire")
		}
	}
	for _, review := range archive.Reviews {
		if review.OwnerID != owner {
			return errors.New("archive contains a foreign review")
		}
	}
	for _, progress := range archive.PuzzleProgress {
		if progress.UserID != owner {
			return errors.New("archive contains a foreign progress record")
		}
	}
	for _, study := range archive.Studies {
		if study.OwnerID != owner {
			return errors.New("archive contains a foreign study")
		}
	}
	for _, session := range archive.RushSessions {
		if session.OwnerID != owner {
			return errors.New("archive contains a foreign rush session")
		}
	}
	for _, best := range archive.RushBests {
		if best.OwnerID != owner {
			return errors.New("archive contains a foreign best score")
		}
	}
	for _, puzzle := range archive.CustomPuzzles {
		if puzzle.OwnerID != owner {
			return errors.New("archive contains a foreign puzzle")
		}
	}
	for _, article := range archive.Articles {
		if article.OwnerID != owner {
			return errors.New("archive contains a foreign article")
		}
	}
	for _, reaction := range archive.ArticleReactions {
		if reaction.UserID != owner {
			return errors.New("archive contains a foreign article reaction")
		}
	}
	for _, comment := range archive.ArticleComments {
		if comment.AuthorID != owner {
			return errors.New("archive contains a foreign article comment")
		}
	}
	return nil
}

func collision(kind, id string) error {
	return fmt.Errorf("backup %s ID %q collides with a foreign record", kind, id)
}

func prepareBackupImport(store Store, archive BackupArchive, owner string, preservePassword, checkCollisions bool) (backupImport, error) {
	plan := backupImport{
		Games:            append([]GameRecord(nil), archive.Games...),
		Ratings:          append([]Rating(nil), archive.Ratings...),
		Tournaments:      append([]TournamentRecord(nil), archive.Tournaments...),
		Analyses:         append([]AnalysisRecord(nil), archive.Analyses...),
		Repertoires:      append([]RepertoireRecord(nil), archive.Repertoires...),
		Reviews:          append([]ReviewRecord(nil), archive.Reviews...),
		PuzzleProgress:   append([]PuzzleProgressRecord(nil), archive.PuzzleProgress...),
		Studies:          append([]StudyRecord(nil), archive.Studies...),
		RushSessions:     append([]RushSession(nil), archive.RushSessions...),
		RushBests:        append([]RushBest(nil), archive.RushBests...),
		CustomPuzzles:    append([]CustomPuzzle(nil), archive.CustomPuzzles...),
		Articles:         append([]Article(nil), archive.Articles...),
		ArticleReactions: append([]ArticleReaction(nil), archive.ArticleReactions...),
		ArticleComments:  append([]ArticleComment(nil), archive.ArticleComments...),
	}
	archiveUsernames := make(map[string]string)
	for _, archived := range archive.Users {
		user := User{ID: archived.ID, Username: archived.Username, EmailHash: archived.EmailHash, CreatedAt: archived.CreatedAt}
		// Two different accounts inside one archive must not claim the same
		// normalised username (MINIPRO-7): the import would otherwise
		// silently hijack the username index.
		if user.Username != "" {
			key := usernameKey(user.Username)
			if owner, dup := archiveUsernames[key]; dup && owner != user.ID {
				return plan, collision("username", user.Username)
			}
			archiveUsernames[key] = user.ID
		}
		if checkCollisions && user.Username != "" {
			existing, found, err := store.GetUserByUsername(user.Username)
			if err != nil {
				return plan, err
			}
			if found && existing.ID != user.ID {
				return plan, collision("username", user.Username)
			}
		}
		if preservePassword {
			existing, found, err := store.GetUser(user.ID)
			if err != nil {
				return plan, err
			}
			if found {
				user.PasswordHash = existing.PasswordHash
			}
		}
		plan.Users = append(plan.Users, user)
	}
	if checkCollisions {
		for _, game := range plan.Games {
			existing, found, err := store.GetGame(game.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.WhiteID != owner && existing.BlackID != owner {
				return plan, collision("game", game.ID)
			}
		}
		for _, tournament := range plan.Tournaments {
			existing, found, err := store.GetTournament(tournament.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.HostID != owner {
				return plan, collision("tournament", tournament.ID)
			}
		}
		for _, analysis := range plan.Analyses {
			existing, found, err := store.GetAnalysis(analysis.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.UserID != owner {
				return plan, collision("analysis", analysis.ID)
			}
		}
		for _, repertoire := range plan.Repertoires {
			existing, found, err := store.GetRepertoire(repertoire.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("repertoire", repertoire.ID)
			}
		}
		for _, review := range plan.Reviews {
			existing, found, err := store.GetReview(review.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("review", review.ID)
			}
		}
		for _, study := range plan.Studies {
			existing, found, err := store.GetStudy(study.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("study", study.ID)
			}
		}
		for _, session := range plan.RushSessions {
			existing, found, err := store.GetRushSession(session.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("rush session", session.ID)
			}
		}
		for _, puzzle := range plan.CustomPuzzles {
			existing, found, err := store.GetCustomPuzzle(puzzle.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("custom puzzle", puzzle.ID)
			}
		}
		for _, article := range plan.Articles {
			existing, found, err := store.GetArticle(article.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.OwnerID != owner {
				return plan, collision("article", article.ID)
			}
		}
		for _, comment := range plan.ArticleComments {
			existing, found, err := store.GetArticleComment(comment.ID)
			if err != nil {
				return plan, err
			}
			if found && existing.AuthorID != owner {
				return plan, collision("article comment", comment.ID)
			}
		}
	}
	events, err := prepareBackupEvents(store, archive, plan.Games, owner, checkCollisions)
	if err != nil {
		return plan, err
	}
	plan.Events = events
	return plan, nil
}

func prepareBackupEvents(store Store, archive BackupArchive, games []GameRecord, owner string, checkOwnership bool) ([]GameEvent, error) {
	ownedGames := make(map[string]bool, len(games))
	for _, game := range games {
		ownedGames[game.ID] = true
	}
	streams := make(map[string][]GameEvent)
	var out []GameEvent
	for _, event := range archive.Events {
		if checkOwnership && !ownedGames[event.GameID] {
			game, found, err := store.GetGame(event.GameID)
			if err != nil {
				return nil, err
			}
			if !found || (game.WhiteID != owner && game.BlackID != owner) {
				return nil, errors.New("archive contains an event for a foreign game")
			}
		}
		events, loaded := streams[event.GameID]
		if !loaded {
			var err error
			events, err = store.GameEvents(event.GameID)
			if err != nil {
				return nil, err
			}
		}
		if event.Seq == 0 {
			var max uint64
			for _, existing := range events {
				if existing.Seq > max {
					max = existing.Seq
				}
			}
			event.Seq = max + 1
		}
		if event.ID == "" {
			event.ID = fmt.Sprintf("%s:%d", event.GameID, event.Seq)
		}
		duplicate := false
		for _, existing := range events {
			if (event.Seq != 0 && existing.Seq == event.Seq) || (event.ID != "" && existing.ID == event.ID) {
				if equalGameEvent(existing, event) {
					duplicate = true
					break
				}
				return nil, fmt.Errorf("backup event identity collides on game %q sequence %d", event.GameID, event.Seq)
			}
		}
		if duplicate {
			streams[event.GameID] = events
			continue
		}
		events = append(events, event)
		streams[event.GameID] = events
		out = append(out, event)
	}
	return out, nil
}

func equalGameEvent(a, b GameEvent) bool {
	return a.ID == b.ID && a.GameID == b.GameID && a.Seq == b.Seq &&
		a.Type == b.Type && a.Payload == b.Payload && a.CreatedAt.Equal(b.CreatedAt)
}

func writeBackupImport(store Store, plan backupImport) error {
	for _, user := range plan.Users {
		if err := store.PutUser(user); err != nil {
			return err
		}
	}
	for _, game := range plan.Games {
		if err := store.PutGame(game); err != nil {
			return err
		}
	}
	for _, event := range plan.Events {
		if err := store.AppendGameEvent(event); err != nil {
			return err
		}
	}
	for _, rating := range plan.Ratings {
		if err := store.PutRating(rating); err != nil {
			return err
		}
	}
	for _, tournament := range plan.Tournaments {
		if err := store.PutTournament(tournament); err != nil {
			return err
		}
	}
	for _, analysis := range plan.Analyses {
		if err := store.PutAnalysis(analysis); err != nil {
			return err
		}
	}
	for _, repertoire := range plan.Repertoires {
		if err := store.PutRepertoire(repertoire); err != nil {
			return err
		}
	}
	for _, review := range plan.Reviews {
		if err := store.PutReview(review); err != nil {
			return err
		}
	}
	for _, progress := range plan.PuzzleProgress {
		if err := store.PutPuzzleProgress(progress); err != nil {
			return err
		}
	}
	for _, study := range plan.Studies {
		if err := store.PutStudy(study); err != nil {
			return err
		}
	}
	for _, session := range plan.RushSessions {
		if err := store.PutRushSession(session); err != nil {
			return err
		}
	}
	for _, best := range plan.RushBests {
		if err := store.PutRushBest(best); err != nil {
			return err
		}
	}
	for _, puzzle := range plan.CustomPuzzles {
		if err := store.PutCustomPuzzle(puzzle); err != nil {
			return err
		}
	}
	for _, article := range plan.Articles {
		if err := store.PutArticle(article); err != nil {
			return err
		}
	}
	for _, reaction := range plan.ArticleReactions {
		if err := store.PutArticleReaction(reaction); err != nil {
			return err
		}
	}
	for _, comment := range plan.ArticleComments {
		if err := store.PutArticleComment(comment); err != nil {
			return err
		}
	}
	return nil
}

// restoreBackupArchive serializes the whole preflight against FileStore writes,
// then durably appends and applies one batch. The caller may safely retry after
// any error without observing records from a failed in-memory import.
func (s *FileStore) restoreBackupArchive(archive BackupArchive, owner string, preservePassword, checkCollisions bool) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	plan, err := prepareBackupImport(s, archive, owner, preservePassword, checkCollisions)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(plan)
	if err != nil {
		return err
	}
	line, err := json.Marshal(logEvent{Kind: "backup.import", Payload: payload})
	if err != nil {
		return err
	}
	if err := s.appendLine(line); err != nil {
		return err
	}
	s.mu.Lock()
	s.applyBackupImport(plan)
	s.writes++
	s.trimMapsLocked()
	compact := s.cadence > 0 && s.writes%s.cadence == 0
	s.mu.Unlock()
	if compact {
		_ = s.compactOnDisk()
	}
	return nil
}

func (s *FileStore) applyBackupImport(plan backupImport) {
	for _, user := range plan.Users {
		s.indexUser(user)
	}
	for _, game := range plan.Games {
		s.snap.Games[game.ID] = game
	}
	for _, event := range plan.Events {
		s.snap.Events[event.GameID] = appendUniqueGameEvent(s.snap.Events[event.GameID], event)
	}
	for _, rating := range plan.Ratings {
		s.snap.Ratings[ratingKey(rating.UserID, rating.Variant)] = rating
	}
	for _, tournament := range plan.Tournaments {
		s.snap.Tournaments[tournament.ID] = tournament
	}
	for _, analysis := range plan.Analyses {
		s.snap.Analyses[analysis.ID] = analysis
	}
	for _, repertoire := range plan.Repertoires {
		s.snap.Repertoires[repertoire.ID] = repertoire
	}
	for _, review := range plan.Reviews {
		s.snap.Reviews[review.ID] = review
	}
	for _, progress := range plan.PuzzleProgress {
		s.snap.PuzzleProgress[progress.UserID] = progress
	}
	for _, study := range plan.Studies {
		s.snap.Studies[study.ID] = study
	}
	for _, session := range plan.RushSessions {
		s.snap.RushSessions[session.ID] = session
	}
	for _, best := range plan.RushBests {
		s.snap.RushBests[rushBestKey(best.OwnerID, best.Mode)] = best
	}
	for _, puzzle := range plan.CustomPuzzles {
		s.snap.CustomPuzzles[puzzle.ID] = puzzle
	}
	for _, article := range plan.Articles {
		s.snap.Articles[article.ID] = article
	}
	for _, reaction := range plan.ArticleReactions {
		s.snap.ArticleReactions[articleReactionKey(reaction.ArticleID, reaction.UserID, reaction.Kind)] = reaction
	}
	for _, comment := range plan.ArticleComments {
		s.snap.ArticleComments[comment.ID] = comment
	}
}

// RestoreBackup writes an archive into a fresh, isolated store. The caller
// supplies the target directory; this function never opens the production
// directory and refuses a target containing any repository state.
func RestoreBackup(targetDir string, archive BackupArchive) error {
	if err := VerifyBackup(archive); err != nil {
		return err
	}
	store, err := Open(targetDir)
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()
	if snapshotHasRecords(store.snap) {
		return errors.New("refusing to restore over a non-empty store")
	}
	epochs, err := store.GetEpochs()
	if err != nil {
		return err
	}
	if len(epochs) != 0 {
		return errors.New("refusing to restore over a non-empty store")
	}
	if err := store.restoreBackupArchive(archive, "", false, false); err != nil {
		return err
	}
	return store.Snapshot()
}

func snapshotHasRecords(snap snapshotData) bool {
	if len(snap.Users) != 0 || len(snap.Sessions) != 0 || len(snap.Games) != 0 ||
		len(snap.Ratings) != 0 || len(snap.Tournaments) != 0 || len(snap.Analyses) != 0 ||
		len(snap.Repertoires) != 0 || len(snap.Reviews) != 0 || len(snap.PuzzleProgress) != 0 ||
		len(snap.Studies) != 0 || len(snap.RushSessions) != 0 || len(snap.RushBests) != 0 ||
		len(snap.CustomPuzzles) != 0 || len(snap.Articles) != 0 || len(snap.ArticleReactions) != 0 ||
		len(snap.ArticleComments) != 0 || len(snap.Challenges) != 0 ||
		len(snap.Variants) != 0 || len(snap.LeagueMemberships) != 0 ||
		len(snap.LeagueWeeks) != 0 || len(snap.QuestProgress) != 0 {
		return true
	}
	for _, events := range snap.Events {
		if len(events) != 0 {
			return true
		}
	}
	return false
}
