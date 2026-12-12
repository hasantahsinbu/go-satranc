package storage

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	eventsFile   = "events.jsonl"
	snapshotFile = "snapshot.json"
)

// DataDir returns the configured storage directory.
func DataDir() string {
	if dir := strings.TrimSpace(os.Getenv("GO_SATRANC_DATA_DIR")); dir != "" {
		return dir
	}
	return "./data"
}

// snapshotSchemaVersion is the current snapshot.json format version
// (MINIPRO-7). Snapshots written before versioning existed have no version
// field and are read as legacy version 0; a higher version is refused.
const snapshotSchemaVersion = 1

// ErrDuplicateUsername is returned by PutUser when the normalised username
// already belongs to a different account ID. It is checked under diskMu
// before the event is appended, so a rejected write never reaches the log.
var ErrDuplicateUsername = errors.New("duplicate username")

type snapshotData struct {
	Version          int                             `json:"version"`
	LogOffset        int64                           `json:"logOffset"`
	Users            map[string]User                 `json:"users"`
	Sessions         map[string]Session              `json:"sessions"`
	Games            map[string]GameRecord           `json:"games"`
	Events           map[string][]GameEvent          `json:"events"`
	Ratings          map[string]Rating               `json:"ratings"`
	Tournaments      map[string]TournamentRecord     `json:"tournaments"`
	Analyses         map[string]AnalysisRecord       `json:"analyses"`
	Repertoires      map[string]RepertoireRecord     `json:"repertoires"`
	Reviews          map[string]ReviewRecord         `json:"reviews"`
	PuzzleProgress   map[string]PuzzleProgressRecord `json:"puzzleProgress"`
	Studies          map[string]StudyRecord          `json:"studies"`
	RushSessions     map[string]RushSession          `json:"rushSessions"`
	RushBests        map[string]RushBest             `json:"rushBests"`
	CustomPuzzles    map[string]CustomPuzzle         `json:"customPuzzles"`
	Articles         map[string]Article              `json:"articles"`
	ArticleReactions map[string]ArticleReaction      `json:"articleReactions"`
	ArticleComments  map[string]ArticleComment       `json:"articleComments"`
	Challenges       map[string]time.Time            `json:"challenges,omitempty"`
	SegmentGen       uint64                          `json:"segmentGen,omitempty"`
	// Phase 10 additive repositories. Empty maps are omitted so snapshots
	// written before these records existed keep their byte representation.
	Variants          map[string]VariantRecord    `json:"variants,omitempty"`
	LeagueMemberships map[string]LeagueMembership `json:"leagueMemberships,omitempty"`
	LeagueWeeks       map[string]LeagueWeek       `json:"leagueWeeks,omitempty"`
	QuestProgress     map[string]QuestProgress    `json:"questProgress,omitempty"`
}

func newSnapshotData() snapshotData {
	return snapshotData{
		Version: snapshotSchemaVersion,
		Users:   make(map[string]User), Sessions: make(map[string]Session),
		Games: make(map[string]GameRecord), Events: make(map[string][]GameEvent),
		Ratings: make(map[string]Rating), Tournaments: make(map[string]TournamentRecord),
		Analyses: make(map[string]AnalysisRecord), Repertoires: make(map[string]RepertoireRecord),
		Reviews: make(map[string]ReviewRecord), PuzzleProgress: make(map[string]PuzzleProgressRecord),
		Studies:      make(map[string]StudyRecord),
		RushSessions: make(map[string]RushSession), RushBests: make(map[string]RushBest),
		CustomPuzzles: make(map[string]CustomPuzzle), Articles: make(map[string]Article),
		ArticleReactions: make(map[string]ArticleReaction), ArticleComments: make(map[string]ArticleComment),
		Challenges:        make(map[string]time.Time),
		Variants:          make(map[string]VariantRecord),
		LeagueMemberships: make(map[string]LeagueMembership),
		LeagueWeeks:       make(map[string]LeagueWeek),
		QuestProgress:     make(map[string]QuestProgress),
	}
}

type logEvent struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// FileStore is an append-only JSONL store with atomic JSON snapshots.
// mu protects in-memory state (including the username index); diskMu
// serialises all physical writes so fsync never happens under mu.
type FileStore struct {
	mu            sync.RWMutex
	diskMu        sync.Mutex
	dir           string
	snap          snapshotData
	writes        uint64
	cadence       uint64
	usernameIndex map[string]string // normalised username -> user id
}

const compactionLogKind = "log.compact"

// Open creates or recovers a file-backed store in dir.
func Open(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &FileStore{dir: dir, snap: newSnapshotData(), usernameIndex: make(map[string]string)}
	data, snapshotErr := os.ReadFile(filepath.Join(dir, snapshotFile))
	switch {
	case snapshotErr == nil:
		restored, err := decodeSnapshot(data)
		if err != nil {
			// Legacy stores without a compaction marker can still recover from a
			// complete, non-empty log. A compacted/segmented log is only a suffix
			// and is never accepted as a substitute for the missing snapshot.
			paths, _, pathErr := segmentPathList(dir)
			if pathErr != nil {
				return nil, pathErr
			}
			outcome, replayErr := s.replay(0)
			if replayErr != nil {
				return nil, fmt.Errorf("snapshot is corrupt (%v); event-log fallback failed: %w", err, replayErr)
			}
			if outcome.compacted || len(paths) != 0 || outcome.records == 0 {
				return nil, fmt.Errorf("snapshot is corrupt and no verified complete event log exists: %w", err)
			}
		} else {
			restored.ensureMaps()
			deduplicateGameEvents(restored.Events)
			s.snap = restored
			if err := validateLogOffset(dir, s.snap.LogOffset); err != nil {
				return nil, err
			}
			if _, err := s.replay(s.snap.LogOffset); err != nil {
				return nil, err
			}
		}
	case os.IsNotExist(snapshotErr):
		outcome, err := s.replay(0)
		if err != nil {
			return nil, err
		}
		if outcome.compacted {
			return nil, fmt.Errorf("snapshot is missing and the compacted event log is not a complete recovery source")
		}
	default:
		return nil, snapshotErr
	}
	// Segments written after the snapshot are replayed in generation order;
	// corruption aborts recovery instead of creating a silent generation gap.
	segmented, lastGen, err := ReadSegments(dir, s.snap.SegmentGen)
	if err != nil {
		return nil, err
	}
	for _, ev := range segmented {
		if err := s.apply(ev); err != nil {
			return nil, fmt.Errorf("replay segmented %s event: %w", ev.Kind, err)
		}
	}
	s.snap.SegmentGen = lastGen
	s.rebuildUsernameIndex()
	return s, nil
}

// decodeSnapshot rejects both malformed JSON and JSON objects which cannot be
// snapshots written by any version of FileStore. Additive repository fields may
// be absent, but the original persistence envelope is required.
func decodeSnapshot(data []byte) (snapshotData, error) {
	var restored snapshotData
	if err := json.Unmarshal(data, &restored); err != nil {
		return restored, err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return restored, err
	}
	for _, name := range []string{
		"logOffset", "users", "sessions", "games", "events", "ratings", "tournaments", "analyses",
	} {
		value, found := fields[name]
		if !found || string(value) == "null" {
			return restored, fmt.Errorf("snapshot is missing required field %q", name)
		}
	}
	// Format version (MINIPRO-7): absent means a legacy pre-versioning
	// snapshot (accepted and upgraded on the next write); a version newer
	// than this binary understands is refused rather than misread.
	if raw, found := fields["version"]; found {
		var version int
		if err := json.Unmarshal(raw, &version); err != nil {
			return restored, fmt.Errorf("snapshot version is not an integer: %w", err)
		}
		if version < 0 || version > snapshotSchemaVersion {
			return restored, fmt.Errorf("unsupported snapshot version %d (this build understands up to %d)", version, snapshotSchemaVersion)
		}
	}
	return restored, nil
}

func validateLogOffset(dir string, offset int64) error {
	if offset < 0 {
		return fmt.Errorf("invalid negative snapshot log offset %d", offset)
	}
	path := filepath.Join(dir, eventsFile)
	info, err := os.Stat(path)
	if os.IsNotExist(err) {
		if offset == 0 {
			return nil
		}
		return fmt.Errorf("snapshot log offset %d exceeds a missing event log", offset)
	}
	if err != nil {
		return err
	}
	if offset > info.Size() {
		return fmt.Errorf("snapshot log offset %d exceeds event log size %d", offset, info.Size())
	}
	if offset == 0 {
		return nil
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	var previous [1]byte
	if _, err := file.ReadAt(previous[:], offset-1); err != nil {
		return fmt.Errorf("validate snapshot log offset %d: %w", offset, err)
	}
	if previous[0] != '\n' {
		return fmt.Errorf("snapshot log offset %d is inside an event record", offset)
	}
	return nil
}

func usernameKey(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// rebuildUsernameIndex reconstructs the O(1) lookup from the authoritative
// user map after load/replay. It runs only during Open (single-threaded).
func (s *FileStore) rebuildUsernameIndex() {
	s.usernameIndex = make(map[string]string, len(s.snap.Users))
	for id, user := range s.snap.Users {
		s.usernameIndex[usernameKey(user.Username)] = id
	}
}

// indexUser keeps the index consistent with a user write. Caller holds mu.
func (s *FileStore) indexUser(user User) {
	if old, exists := s.snap.Users[user.ID]; exists {
		delete(s.usernameIndex, usernameKey(old.Username))
	}
	s.snap.Users[user.ID] = user
	s.usernameIndex[usernameKey(user.Username)] = user.ID
}

// unindexUser removes a user from both maps. Caller holds mu.
func (s *FileStore) unindexUser(id string) {
	if old, exists := s.snap.Users[id]; exists {
		delete(s.usernameIndex, usernameKey(old.Username))
	}
	delete(s.snap.Users, id)
}

func (d *snapshotData) ensureMaps() {
	if d.Users == nil {
		d.Users = make(map[string]User)
	}
	if d.Sessions == nil {
		d.Sessions = make(map[string]Session)
	}
	if d.Games == nil {
		d.Games = make(map[string]GameRecord)
	}
	if d.Events == nil {
		d.Events = make(map[string][]GameEvent)
	}
	if d.Ratings == nil {
		d.Ratings = make(map[string]Rating)
	}
	if d.Tournaments == nil {
		d.Tournaments = make(map[string]TournamentRecord)
	}
	if d.Analyses == nil {
		d.Analyses = make(map[string]AnalysisRecord)
	}
	if d.Repertoires == nil {
		d.Repertoires = make(map[string]RepertoireRecord)
	}
	if d.Reviews == nil {
		d.Reviews = make(map[string]ReviewRecord)
	}
	if d.PuzzleProgress == nil {
		d.PuzzleProgress = make(map[string]PuzzleProgressRecord)
	}
	if d.Studies == nil {
		d.Studies = make(map[string]StudyRecord)
	}
	if d.RushSessions == nil {
		d.RushSessions = make(map[string]RushSession)
	}
	if d.RushBests == nil {
		d.RushBests = make(map[string]RushBest)
	}
	if d.CustomPuzzles == nil {
		d.CustomPuzzles = make(map[string]CustomPuzzle)
	}
	if d.Articles == nil {
		d.Articles = make(map[string]Article)
	}
	if d.ArticleReactions == nil {
		d.ArticleReactions = make(map[string]ArticleReaction)
	}
	if d.ArticleComments == nil {
		d.ArticleComments = make(map[string]ArticleComment)
	}
	if d.Challenges == nil {
		d.Challenges = make(map[string]time.Time)
	}
	if d.Variants == nil {
		d.Variants = make(map[string]VariantRecord)
	}
	if d.LeagueMemberships == nil {
		d.LeagueMemberships = make(map[string]LeagueMembership)
	}
	if d.LeagueWeeks == nil {
		d.LeagueWeeks = make(map[string]LeagueWeek)
	}
	if d.QuestProgress == nil {
		d.QuestProgress = make(map[string]QuestProgress)
	}
}

type replayOutcome struct {
	records   int
	compacted bool
}

// replay applies only complete newline-terminated records. A malformed
// terminated record is corruption, including at the end of the file. The sole
// tolerated damage is an unterminated final write; it is removed before any
// subsequent append can turn it into a malformed middle record.
func (s *FileStore) replay(offset int64) (replayOutcome, error) {
	var outcome replayOutcome
	path := filepath.Join(s.dir, eventsFile)
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return outcome, nil
	}
	if err != nil {
		return outcome, err
	}
	defer func() { _ = f.Close() }()
	if offset > 0 {
		if _, err := f.Seek(offset, 0); err != nil {
			return outcome, err
		}
	}
	reader := bufio.NewReader(f)
	position := offset
	for {
		line, readErr := reader.ReadBytes('\n')
		terminated := len(line) != 0 && line[len(line)-1] == '\n'
		if terminated {
			recordOffset := position
			position += int64(len(line))
			var ev logEvent
			if err := json.Unmarshal(line, &ev); err != nil {
				return outcome, fmt.Errorf("malformed event record at byte %d: %w", recordOffset, err)
			}
			if ev.Kind == compactionLogKind {
				if err := validateLogPayload(ev); err != nil {
					return outcome, fmt.Errorf("invalid compaction marker at byte %d: %w", recordOffset, err)
				}
				outcome.compacted = true
			} else {
				if err := s.apply(ev); err != nil {
					return outcome, fmt.Errorf("invalid event record at byte %d: %w", recordOffset, err)
				}
				outcome.records++
			}
			if readErr != nil && readErr != io.EOF {
				return outcome, readErr
			}
			continue
		}
		if readErr == io.EOF {
			if len(line) != 0 {
				if err := truncateEventLog(path, position); err != nil {
					return outcome, fmt.Errorf("repair incomplete event tail at byte %d: %w", position, err)
				}
			}
			return outcome, nil
		}
		if readErr != nil {
			return outcome, readErr
		}
		return outcome, fmt.Errorf("event log reader returned an unterminated record without EOF")
	}
}

func truncateEventLog(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := f.Truncate(size); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// appendUniqueGameEvent makes overlapping snapshot/log and segment/log replay
// idempotent. Sequence numbers are the ordering identity for normal events;
// the persistent ID also protects legacy records whose sequence is zero.
func appendUniqueGameEvent(events []GameEvent, v GameEvent) []GameEvent {
	for _, existing := range events {
		if v.Seq != 0 && existing.Seq == v.Seq {
			return events
		}
		if v.ID != "" && existing.ID == v.ID {
			return events
		}
	}
	return trimEvents(append(events, v))
}

func deduplicateGameEvents(all map[string][]GameEvent) {
	for gameID, events := range all {
		unique := make([]GameEvent, 0, len(events))
		for _, event := range events {
			unique = appendUniqueGameEvent(unique, event)
		}
		all[gameID] = unique
	}
}

func validateLogPayload(ev logEvent) error {
	if ev.Kind == "" {
		return fmt.Errorf("event kind is missing")
	}
	if len(ev.Payload) == 0 || string(ev.Payload) == "null" {
		return fmt.Errorf("%s event payload is missing", ev.Kind)
	}
	var destination any
	switch ev.Kind {
	case "user.put":
		destination = new(User)
	case "user.delete", "session.delete", "game.delete", "tournament.delete",
		"analysis.delete", "repertoire.delete", "review.delete", "study.delete",
		"customPuzzle.delete", "article.delete", "articleReaction.delete":
		destination = new(string)
	case "session.put":
		destination = new(Session)
	case "game.put":
		destination = new(GameRecord)
	case "event.append":
		destination = new(GameEvent)
	case "rating.put":
		destination = new(Rating)
	case "rating.batch":
		destination = new(ratingBatch)
	case "tournament.put":
		destination = new(TournamentRecord)
	case "analysis.put":
		destination = new(AnalysisRecord)
	case "repertoire.put":
		destination = new(RepertoireRecord)
	case "review.put":
		destination = new(ReviewRecord)
	case "puzzleProgress.put":
		destination = new(PuzzleProgressRecord)
	case "study.put":
		destination = new(StudyRecord)
	case "rushSession.put":
		destination = new(RushSession)
	case "rushBest.put":
		destination = new(RushBest)
	case "customPuzzle.put":
		destination = new(CustomPuzzle)
	case "variant.put":
		destination = new(VariantRecord)
	case "variant.delete":
		destination = new(string)
	case "leagueMembership.put":
		destination = new(LeagueMembership)
	case "leagueWeek.put":
		destination = new(LeagueWeek)
	case "questProgress.put":
		destination = new(QuestProgress)
	case "article.put":
		destination = new(Article)
	case "articleReaction.put":
		destination = new(ArticleReaction)
	case "articleComment.put":
		destination = new(ArticleComment)
	case "backup.import":
		destination = new(backupImport)
	case "challenge.put":
		destination = new(ChallengeRecord)
	case "challenge.delete":
		destination = new(string)
	case compactionLogKind:
		destination = new(map[string]any)
	default:
		// Unknown non-empty event kinds remain forward-compatible.
		return nil
	}
	if err := json.Unmarshal(ev.Payload, destination); err != nil {
		return fmt.Errorf("decode %s payload: %w", ev.Kind, err)
	}
	return nil
}

func (s *FileStore) apply(ev logEvent) error {
	if err := validateLogPayload(ev); err != nil {
		return err
	}
	switch ev.Kind {
	case "user.put":
		var v User
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.indexUser(v)
		}
	case "user.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			s.unindexUser(id)
		}
	case "session.put":
		var v Session
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Sessions[v.Token] = v
		}
	case "session.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Sessions, id)
		}
	case "game.put":
		var v GameRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Games[v.ID] = v
		}
	case "game.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Games, id)
		}
	case "event.append":
		var v GameEvent
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Events[v.GameID] = appendUniqueGameEvent(s.snap.Events[v.GameID], v)
		}
	case "rating.put":
		var v Rating
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Ratings[ratingKey(v.UserID, v.Variant)] = v
		}
	case "rating.batch":
		var batch ratingBatch
		if json.Unmarshal(ev.Payload, &batch) == nil {
			for _, v := range batch.Ratings {
				s.snap.Ratings[ratingKey(v.UserID, v.Variant)] = v
			}
		}
	case "tournament.put":
		var v TournamentRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Tournaments[v.ID] = v
		}
	case "tournament.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Tournaments, id)
		}
	case "analysis.put":
		var v AnalysisRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Analyses[v.ID] = v
		}
	case "analysis.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Analyses, id)
		}
	case "repertoire.put":
		var v RepertoireRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Repertoires[v.ID] = v
		}
	case "repertoire.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Repertoires, id)
		}
	case "review.put":
		var v ReviewRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Reviews[v.ID] = v
		}
	case "review.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Reviews, id)
		}
	case "puzzleProgress.put":
		var v PuzzleProgressRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.PuzzleProgress[v.UserID] = v
		}
	case "study.put":
		var v StudyRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Studies[v.ID] = v
		}
	case "study.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Studies, id)
		}
	case "rushSession.put":
		var v RushSession
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.RushSessions[v.ID] = v
		}
	case "rushBest.put":
		var v RushBest
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.RushBests[rushBestKey(v.OwnerID, v.Mode)] = v
		}
	case "customPuzzle.put":
		var v CustomPuzzle
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.CustomPuzzles[v.ID] = v
		}
	case "customPuzzle.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.CustomPuzzles, id)
		}
	case "variant.put":
		var v VariantRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Variants[v.ID] = v
		}
	case "variant.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Variants, id)
		}
	case "leagueMembership.put":
		var v LeagueMembership
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.LeagueMemberships[v.UserID] = v
		}
	case "leagueWeek.put":
		var v LeagueWeek
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.LeagueWeeks[leagueWeekKey(v.WeekKey, v.Tier)] = v
		}
	case "questProgress.put":
		var v QuestProgress
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.QuestProgress[questProgressKey(v.UserID, v.DayKey, v.QuestID)] = v
		}
	case "article.put":
		var v Article
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Articles[v.ID] = v
		}
	case "article.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Articles, id)
		}
	case "articleReaction.put":
		var v ArticleReaction
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.ArticleReactions[articleReactionKey(v.ArticleID, v.UserID, v.Kind)] = v
		}
	case "articleReaction.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.ArticleReactions, id)
		}
	case "articleComment.put":
		var v ArticleComment
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.ArticleComments[v.ID] = v
		}
	case "challenge.put":
		var v ChallengeRecord
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Challenges[v.Code] = v.ExpiresAt
		}
	case "challenge.delete":
		var code string
		if json.Unmarshal(ev.Payload, &code) == nil {
			delete(s.snap.Challenges, code)
		}
	case "backup.import":
		var plan backupImport
		if json.Unmarshal(ev.Payload, &plan) == nil {
			s.applyBackupImport(plan)
		}
	case compactionLogKind:
		// The marker only attests that the live log starts after compaction.
	}
	return nil
}

func ratingKey(userID, variant string) string { return userID + "\x00" + variant }

func articleReactionKey(articleID, userID, kind string) string {
	return articleID + "\x00" + userID + "\x00" + kind
}

func rushBestKey(ownerID, mode string) string { return ownerID + "\x00" + mode }

// appendLine appends one already-encoded event. The caller holds diskMu.
func (s *FileStore) appendLine(line []byte) error {
	path := filepath.Join(s.dir, eventsFile)
	_, statErr := os.Stat(path)
	created := os.IsNotExist(statErr)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	if _, err = f.Write(append(line, '\n')); err != nil {
		return err
	}
	// An acknowledged write must survive a crash, not just sit in page cache.
	if err := f.Sync(); err != nil {
		return err
	}
	if created {
		// The directory entry for a brand-new log must be durable too,
		// or a power loss can lose acknowledged writes with the file
		// itself. Best-effort: some filesystems refuse directory sync.
		_ = syncDirectory(s.dir)
	}
	return nil
}

// commit serialises the durable event (under diskMu) and separately applies
// the in-memory change under a short mu lock. Reads never wait for fsync;
// concurrent commits cannot reorder because diskMu is held through apply.
func (s *FileStore) commit(kind string, value any, apply func()) error {
	return s.commitChecked(kind, value, nil, apply)
}

// commitChecked is commit with a precondition evaluated under diskMu BEFORE
// the event is appended. Because every writer serialises on diskMu through
// append+apply, the check and the write are atomic against other writers:
// a rejected write never reaches the log (MINIPRO-7 username uniqueness).
func (s *FileStore) commitChecked(kind string, value any, check func() error, apply func()) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	line, err := json.Marshal(logEvent{Kind: kind, Payload: payload})
	if err != nil {
		return err
	}
	return s.commitEncoded(line, check, apply)
}

// commitEncoded durably appends one pre-encoded log line and then applies
// the in-memory change. check (may be nil) runs under diskMu before the
// append; apply runs under mu after the durable append.
func (s *FileStore) commitEncoded(line []byte, check func() error, apply func()) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	if check != nil {
		if err := check(); err != nil {
			return err
		}
	}
	if err := s.appendLine(line); err != nil {
		return err
	}
	s.mu.Lock()
	apply()
	s.writes++
	s.trimMapsLocked()
	compact := s.cadence > 0 && s.writes%s.cadence == 0
	s.mu.Unlock()
	if compact {
		// Compaction is an optimisation: acknowledged writes remain in the
		// append-only log if it cannot be written.
		_ = s.compactOnDisk()
	}
	return nil
}

// SetSnapshotCadence configures compaction after every N acknowledged writes.
// Zero (the default) disables automatic compaction; Close always snapshots.
func (s *FileStore) SetSnapshotCadence(n int) {
	if n < 0 {
		n = 0
	}
	s.mu.Lock()
	s.cadence = uint64(n)
	s.writes = 0
	s.mu.Unlock()
}

// Compact writes an atomic snapshot and then truncates the replayed prefix of
// the event log. The rename happens before truncation, so a crash between the
// two steps still recovers from the snapshot plus the untruncated tail.
// The caller must hold diskMu (Compact acquires it for external callers).
func (s *FileStore) Compact() error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	return s.compactOnDisk()
}

func (s *FileStore) compactOnDisk() error {
	// Write a snapshot with a zero replay offset first. A crash before the
	// truncate simply replays the still-present log from zero (idempotent);
	// after the truncate, new writes are replayed from zero as well.
	if err := s.writeSnapshotOnDisk(0); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, eventsFile), os.O_WRONLY, 0o600)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := f.Truncate(0); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	// A marker distinguishes a compacted suffix log from a legacy complete
	// log. If the snapshot is later damaged, Open must never mistake writes
	// made after this point for a full recovery source.
	marker, err := json.Marshal(logEvent{Kind: compactionLogKind, Payload: json.RawMessage(`{}`)})
	if err != nil {
		return err
	}
	if err := s.appendLine(marker); err != nil {
		return err
	}
	s.mu.Lock()
	s.snap.LogOffset = 0
	s.mu.Unlock()
	return nil
}

// Snapshot writes a consistent atomic JSON snapshot without holding mu
// across disk I/O.
func (s *FileStore) Snapshot() error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	info, err := os.Stat(filepath.Join(s.dir, eventsFile))
	offset := int64(0)
	if err == nil {
		offset = info.Size()
	}
	return s.writeSnapshotOnDisk(offset)
}

// writeSnapshotOnDisk requires diskMu. The snapshot is serialised under a
// read lock so its maps cannot change mid-encoding; filesystem I/O and fsync
// happen after the lock is released.
func (s *FileStore) writeSnapshotOnDisk(offset int64) error {
	s.mu.RLock()
	snapshot := s.snap
	snapshot.LogOffset = offset
	if snapshot.Version < 1 {
		// Upgrade a legacy in-memory snapshot on write (MINIPRO-7).
		snapshot.Version = snapshotSchemaVersion
	}
	data, err := json.MarshalIndent(&snapshot, "", "  ")
	s.mu.RUnlock()
	if err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, snapshotFile), data, 0o600)
}

func (s *FileStore) Close() error {
	if err := s.Snapshot(); err != nil {
		return err
	}
	return nil
}

func (s *FileStore) PutUser(v User) error {
	// Uniqueness constraint (MINIPRO-7): the normalised username must be
	// unique across accounts, enforced by the store itself before the
	// event reaches the log. Callers that raced the check (OAuth signup)
	// get ErrDuplicateUsername and can resolve the existing account.
	// Empty IDs/usernames keep the legacy permissive behaviour (some
	// fixtures and backup imports store ID-only records).
	return s.commitChecked("user.put", v, func() error {
		if v.ID == "" {
			return nil
		}
		key := usernameKey(v.Username)
		if key == "" {
			return nil
		}
		s.mu.RLock()
		defer s.mu.RUnlock()
		if owner, ok := s.usernameIndex[key]; ok && owner != v.ID {
			return ErrDuplicateUsername
		}
		return nil
	}, func() { s.indexUser(v) })
}

// GetUserByUsername is an O(1) lookup through the normalised username index.
func (s *FileStore) GetUserByUsername(username string) (User, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	id, ok := s.usernameIndex[usernameKey(username)]
	if !ok {
		return User{}, false, nil
	}
	user, found := s.snap.Users[id]
	return user, found, nil
}
func (s *FileStore) GetUser(id string) (User, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Users[id]
	return v, ok, nil
}
func (s *FileStore) ListUsers() ([]User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]User, 0, len(s.snap.Users))
	for _, v := range s.snap.Users {
		out = append(out, v)
	}
	return out, nil
}
func (s *FileStore) DeleteUser(id string) error {
	return s.commit("user.delete", id, func() { s.unindexUser(id) })
}

func (s *FileStore) PutSession(v Session) error {
	return s.commit("session.put", v, func() { s.snap.Sessions[v.Token] = v })
}
func (s *FileStore) GetSession(token string) (Session, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Sessions[token]
	return v, ok, nil
}
func (s *FileStore) ListSessionsForUser(userID string) ([]Session, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Session{}
	for _, v := range s.snap.Sessions {
		if v.UserID == userID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteSession(token string) error {
	return s.commit("session.delete", token, func() { delete(s.snap.Sessions, token) })
}

func (s *FileStore) PutGame(v GameRecord) error {
	return s.commit("game.put", v, func() { s.snap.Games[v.ID] = v })
}
func (s *FileStore) GetGame(id string) (GameRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Games[id]
	return v, ok, nil
}
func (s *FileStore) ListGames() ([]GameRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]GameRecord, 0, len(s.snap.Games))
	for _, v := range s.snap.Games {
		out = append(out, v)
	}
	return out, nil
}
func (s *FileStore) DeleteGame(id string) error {
	return s.commit("game.delete", id, func() { delete(s.snap.Games, id) })
}

func (s *FileStore) AppendGameEvent(v GameEvent) error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	s.mu.Lock()
	if v.Seq == 0 {
		var max uint64
		for _, e := range s.snap.Events[v.GameID] {
			if e.Seq > max {
				max = e.Seq
			}
		}
		v.Seq = max + 1
	}
	if v.ID == "" {
		v.ID = fmt.Sprintf("%s:%d", v.GameID, v.Seq)
	}
	s.mu.Unlock()
	payload, err := json.Marshal(v)
	if err != nil {
		return err
	}
	line, err := json.Marshal(logEvent{Kind: "event.append", Payload: payload})
	if err != nil {
		return err
	}
	if err := s.appendLine(line); err != nil {
		return err
	}
	s.mu.Lock()
	s.snap.Events[v.GameID] = trimEvents(append(s.snap.Events[v.GameID], v))
	s.writes++
	s.trimMapsLocked()
	compact := s.cadence > 0 && s.writes%s.cadence == 0
	s.mu.Unlock()
	if compact {
		_ = s.compactOnDisk()
	}
	return nil
}
func (s *FileStore) GameEvents(gameID string) ([]GameEvent, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]GameEvent(nil), s.snap.Events[gameID]...), nil
}
func (s *FileStore) GameEventsSince(gameID string, seq uint64) ([]GameEvent, error) {
	all, err := s.GameEvents(gameID)
	if err != nil {
		return nil, err
	}
	out := []GameEvent{}
	for _, e := range all {
		if e.Seq > seq {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *FileStore) PutRating(v Rating) error {
	return s.commit("rating.put", v, func() { s.snap.Ratings[ratingKey(v.UserID, v.Variant)] = v })
}

// ratingBatch is the single-log-line payload for PutRatingsAtomic.
type ratingBatch struct {
	Ratings []Rating `json:"ratings"`
}

// PutRatingsAtomic durably writes a whole rating pair (e.g. both players of
// one finished game) as ONE log line (MINIPRO-7, closing the crash window
// MINIPRO-6 deferred): replay applies either every record or none — a torn
// final line is truncated by recovery, never half-applied. It is an
// optional-interface extension; stores without it keep the caller's
// two-write-plus-rollback path.
func (s *FileStore) PutRatingsAtomic(records []Rating) error {
	if len(records) == 0 {
		return nil
	}
	payload, err := json.Marshal(ratingBatch{Ratings: records})
	if err != nil {
		return err
	}
	line, err := json.Marshal(logEvent{Kind: "rating.batch", Payload: payload})
	if err != nil {
		return err
	}
	return s.commitEncoded(line, nil, func() {
		for _, v := range records {
			s.snap.Ratings[ratingKey(v.UserID, v.Variant)] = v
		}
	})
}
func (s *FileStore) GetRating(userID, variant string) (Rating, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Ratings[ratingKey(userID, variant)]
	return v, ok, nil
}
func (s *FileStore) ListRatings(userID string) ([]Rating, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Rating{}
	for _, v := range s.snap.Ratings {
		if userID == "" || v.UserID == userID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *FileStore) PutTournament(v TournamentRecord) error {
	return s.commit("tournament.put", v, func() { s.snap.Tournaments[v.ID] = v })
}
func (s *FileStore) GetTournament(id string) (TournamentRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Tournaments[id]
	return v, ok, nil
}
func (s *FileStore) ListTournaments() ([]TournamentRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]TournamentRecord, 0, len(s.snap.Tournaments))
	for _, v := range s.snap.Tournaments {
		out = append(out, v)
	}
	return out, nil
}
func (s *FileStore) DeleteTournament(id string) error {
	return s.commit("tournament.delete", id, func() { delete(s.snap.Tournaments, id) })
}

func (s *FileStore) PutAnalysis(v AnalysisRecord) error {
	return s.commit("analysis.put", v, func() { s.snap.Analyses[v.ID] = v })
}
func (s *FileStore) GetAnalysis(id string) (AnalysisRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Analyses[id]
	return v, ok, nil
}
func (s *FileStore) ListAnalyses(userID string) ([]AnalysisRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []AnalysisRecord{}
	for _, v := range s.snap.Analyses {
		if userID == "" || v.UserID == userID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteAnalysis(id string) error {
	return s.commit("analysis.delete", id, func() { delete(s.snap.Analyses, id) })
}

var _ Store = (*FileStore)(nil)

func (s *FileStore) PutRepertoire(v RepertoireRecord) error {
	return s.commit("repertoire.put", v, func() { s.snap.Repertoires[v.ID] = v })
}
func (s *FileStore) GetRepertoire(id string) (RepertoireRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Repertoires[id]
	return v, ok, nil
}
func (s *FileStore) ListRepertoires(ownerID string) ([]RepertoireRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []RepertoireRecord{}
	for _, v := range s.snap.Repertoires {
		if ownerID == "" || v.OwnerID == ownerID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteRepertoire(id string) error {
	return s.commit("repertoire.delete", id, func() { delete(s.snap.Repertoires, id) })
}

func (s *FileStore) PutReview(v ReviewRecord) error {
	return s.commit("review.put", v, func() { s.snap.Reviews[v.ID] = v })
}
func (s *FileStore) GetReview(id string) (ReviewRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Reviews[id]
	return v, ok, nil
}
func (s *FileStore) ListReviews(ownerID string) ([]ReviewRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []ReviewRecord{}
	for _, v := range s.snap.Reviews {
		if ownerID == "" || v.OwnerID == ownerID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteReview(id string) error {
	return s.commit("review.delete", id, func() { delete(s.snap.Reviews, id) })
}

func (s *FileStore) PutPuzzleProgress(v PuzzleProgressRecord) error {
	return s.commit("puzzleProgress.put", v, func() { s.snap.PuzzleProgress[v.UserID] = v })
}
func (s *FileStore) GetPuzzleProgress(userID string) (PuzzleProgressRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.PuzzleProgress[userID]
	return v, ok, nil
}

func (s *FileStore) PutStudy(v StudyRecord) error {
	return s.commit("study.put", v, func() { s.snap.Studies[v.ID] = v })
}
func (s *FileStore) GetStudy(id string) (StudyRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Studies[id]
	return v, ok, nil
}
func (s *FileStore) FindStudyByShareToken(token string) (StudyRecord, bool, error) {
	if token == "" {
		return StudyRecord{}, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.snap.Studies {
		if v.ShareToken == token {
			return v, true, nil
		}
	}
	return StudyRecord{}, false, nil
}
func (s *FileStore) ListStudies(ownerID string) ([]StudyRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []StudyRecord{}
	for _, v := range s.snap.Studies {
		if ownerID == "" || v.OwnerID == ownerID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteStudy(id string) error {
	return s.commit("study.delete", id, func() { delete(s.snap.Studies, id) })
}

// --- Rush/Survival sessions (V30-01) ---

func (s *FileStore) PutRushSession(v RushSession) error {
	return s.commit("rushSession.put", v, func() { s.snap.RushSessions[v.ID] = v })
}

func (s *FileStore) GetRushSession(id string) (RushSession, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.RushSessions[id]
	return v, ok, nil
}

func (s *FileStore) ListRushSessions(ownerID string) ([]RushSession, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []RushSession{}
	for _, v := range s.snap.RushSessions {
		if ownerID == "" || v.OwnerID == ownerID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *FileStore) PutRushBest(v RushBest) error {
	return s.commit("rushBest.put", v, func() { s.snap.RushBests[rushBestKey(v.OwnerID, v.Mode)] = v })
}

func (s *FileStore) GetRushBest(ownerID, mode string) (RushBest, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.RushBests[rushBestKey(ownerID, mode)]
	return v, ok, nil
}

func (s *FileStore) PutCustomPuzzle(v CustomPuzzle) error {
	return s.commit("customPuzzle.put", v, func() { s.snap.CustomPuzzles[v.ID] = v })
}

func (s *FileStore) GetCustomPuzzle(id string) (CustomPuzzle, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.CustomPuzzles[id]
	return v, ok, nil
}

func (s *FileStore) ListCustomPuzzles(ownerID string) ([]CustomPuzzle, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []CustomPuzzle{}
	for _, v := range s.snap.CustomPuzzles {
		if v.OwnerID == ownerID || v.Public {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *FileStore) DeleteCustomPuzzle(id string) error {
	return s.commit("customPuzzle.delete", id, func() { delete(s.snap.CustomPuzzles, id) })
}

// --- Phase 10 repositories -------------------------------------------------

func (s *FileStore) PutVariant(v VariantRecord) error {
	return s.commit("variant.put", v, func() { s.snap.Variants[v.ID] = v })
}

func (s *FileStore) GetVariant(id string) (VariantRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Variants[id]
	return v, ok, nil
}

func (s *FileStore) ListVariants(ownerID string, publicOnly bool, limit int) ([]VariantRecord, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []VariantRecord{}
	for _, v := range s.snap.Variants {
		if publicOnly && !v.Public {
			continue
		}
		if ownerID != "" && v.OwnerID != ownerID && !v.Public {
			continue
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].ID < out[j].ID
		}
		return out[i].CreatedAt.After(out[j].CreatedAt)
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (s *FileStore) DeleteVariant(id string) error {
	return s.commit("variant.delete", id, func() { delete(s.snap.Variants, id) })
}

func (s *FileStore) FindVariantByShareCode(code string) (VariantRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, v := range s.snap.Variants {
		if v.ShareCode != "" && v.ShareCode == code {
			return v, true, nil
		}
	}
	return VariantRecord{}, false, nil
}

func (s *FileStore) PutLeagueMembership(v LeagueMembership) error {
	return s.commit("leagueMembership.put", v, func() { s.snap.LeagueMemberships[v.UserID] = v })
}

func (s *FileStore) GetLeagueMembership(userID string) (LeagueMembership, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.LeagueMemberships[userID]
	return v, ok, nil
}

func (s *FileStore) ListLeagueMemberships(tier int) ([]LeagueMembership, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []LeagueMembership{}
	for _, v := range s.snap.LeagueMemberships {
		if tier < 0 || v.Tier == tier {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].UserID < out[j].UserID })
	return out, nil
}

func (s *FileStore) PutLeagueWeek(v LeagueWeek) error {
	return s.commit("leagueWeek.put", v, func() {
		s.snap.LeagueWeeks[leagueWeekKey(v.WeekKey, v.Tier)] = v
	})
}

func (s *FileStore) GetLeagueWeek(weekKey string, tier int) (LeagueWeek, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.LeagueWeeks[leagueWeekKey(weekKey, tier)]
	return v, ok, nil
}

func (s *FileStore) ListLeagueWeeks() ([]LeagueWeek, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []LeagueWeek{}
	for _, v := range s.snap.LeagueWeeks {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].WeekKey == out[j].WeekKey {
			return out[i].Tier < out[j].Tier
		}
		return out[i].WeekKey < out[j].WeekKey
	})
	return out, nil
}

func (s *FileStore) PutQuestProgress(v QuestProgress) error {
	return s.commit("questProgress.put", v, func() {
		s.snap.QuestProgress[questProgressKey(v.UserID, v.DayKey, v.QuestID)] = v
	})
}

func (s *FileStore) GetQuestProgress(userID, dayKey, questID string) (QuestProgress, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.QuestProgress[questProgressKey(userID, dayKey, questID)]
	return v, ok, nil
}

func (s *FileStore) ListQuestProgress(userID, dayKey string) ([]QuestProgress, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []QuestProgress{}
	for _, v := range s.snap.QuestProgress {
		if v.UserID == userID && v.DayKey == dayKey {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].QuestID < out[j].QuestID })
	return out, nil
}

func leagueWeekKey(week string, tier int) string {
	return week + "\x00" + strconv.Itoa(tier)
}

func questProgressKey(userID, dayKey, questID string) string {
	return userID + "\x00" + dayKey + "\x00" + questID
}

func (s *FileStore) PutArticle(v Article) error {
	return s.commit("article.put", v, func() { s.snap.Articles[v.ID] = v })
}

func (s *FileStore) GetArticle(id string) (Article, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.Articles[id]
	return v, ok, nil
}

func (s *FileStore) ListArticles() ([]Article, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []Article{}
	for _, v := range s.snap.Articles {
		out = append(out, v)
	}
	return out, nil
}

func (s *FileStore) DeleteArticle(id string) error {
	return s.commit("article.delete", id, func() { delete(s.snap.Articles, id) })
}

func (s *FileStore) PutArticleReaction(v ArticleReaction) error {
	return s.commit("articleReaction.put", v, func() {
		s.snap.ArticleReactions[articleReactionKey(v.ArticleID, v.UserID, v.Kind)] = v
	})
}

func (s *FileStore) DeleteArticleReaction(articleID, userID, kind string) error {
	id := articleReactionKey(articleID, userID, kind)
	return s.commit("articleReaction.delete", id, func() { delete(s.snap.ArticleReactions, id) })
}

func (s *FileStore) HasArticleReaction(articleID, userID, kind string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.snap.ArticleReactions[articleReactionKey(articleID, userID, kind)]
	return ok
}

func (s *FileStore) PutArticleComment(v ArticleComment) error {
	return s.commit("articleComment.put", v, func() { s.snap.ArticleComments[v.ID] = v })
}

func (s *FileStore) GetArticleComment(id string) (ArticleComment, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	v, ok := s.snap.ArticleComments[id]
	return v, ok, nil
}

func (s *FileStore) ListArticleComments(articleID string) ([]ArticleComment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := []ArticleComment{}
	for _, v := range s.snap.ArticleComments {
		if v.ArticleID == articleID {
			out = append(out, v)
		}
	}
	return out, nil
}

// Bounded in-memory maps (V40-50). Attachments to a single game and stale
// session identities cannot grow without limit; the oldest records are
// dropped on insert, while snapshots and the append-only log retain history.
const (
	maxEventsPerGame = 2048
	maxSessions      = 4096
	maxRushSessions  = 4096
	maxCustomPuzzles = 8192
	maxVariants      = 8192
	maxQuestProgress = 32768
)

func trimEvents(events []GameEvent) []GameEvent {
	if len(events) <= maxEventsPerGame {
		return events
	}
	return append([]GameEvent(nil), events[len(events)-maxEventsPerGame:]...)
}

func (s *FileStore) trimMapsLocked() {
	if len(s.snap.Sessions) > maxSessions {
		// Deterministic eviction: smallest creation time first.
		type entry struct {
			key string
			at  time.Time
		}
		entries := []entry{}
		for key, session := range s.snap.Sessions {
			entries = append(entries, entry{key: key, at: session.CreatedAt})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
		for _, e := range entries[:len(entries)-maxSessions] {
			delete(s.snap.Sessions, e.key)
		}
	}
	if len(s.snap.RushSessions) > maxRushSessions {
		type entry struct {
			key string
			at  time.Time
		}
		entries := []entry{}
		for key, session := range s.snap.RushSessions {
			entries = append(entries, entry{key: key, at: session.StartedAt})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
		for _, e := range entries[:len(entries)-maxRushSessions] {
			delete(s.snap.RushSessions, e.key)
		}
	}
	if len(s.snap.Variants) > maxVariants {
		type entry struct {
			key string
			at  time.Time
		}
		entries := []entry{}
		for key, variant := range s.snap.Variants {
			entries = append(entries, entry{key: key, at: variant.UpdatedAt})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
		for _, e := range entries[:len(entries)-maxVariants] {
			delete(s.snap.Variants, e.key)
		}
	}
	if len(s.snap.QuestProgress) > maxQuestProgress {
		type entry struct {
			key string
			at  time.Time
		}
		entries := []entry{}
		for key, progress := range s.snap.QuestProgress {
			entries = append(entries, entry{key: key, at: progress.UpdatedAt})
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].at.Before(entries[j].at) })
		for _, e := range entries[:len(entries)-maxQuestProgress] {
			delete(s.snap.QuestProgress, e.key)
		}
	}
}
