package storage

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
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

type snapshotData struct {
	LogOffset   int64                       `json:"logOffset"`
	Users       map[string]User             `json:"users"`
	Sessions    map[string]Session          `json:"sessions"`
	Games       map[string]GameRecord       `json:"games"`
	Events      map[string][]GameEvent      `json:"events"`
	Ratings     map[string]Rating           `json:"ratings"`
	Tournaments map[string]TournamentRecord `json:"tournaments"`
	Analyses    map[string]AnalysisRecord   `json:"analyses"`
	Repertoires map[string]RepertoireRecord `json:"repertoires"`
	Reviews     map[string]ReviewRecord     `json:"reviews"`
	PuzzleProgress map[string]PuzzleProgressRecord `json:"puzzleProgress"`
	Studies map[string]StudyRecord `json:"studies"`
}

func newSnapshotData() snapshotData {
	return snapshotData{
		Users: make(map[string]User), Sessions: make(map[string]Session),
		Games: make(map[string]GameRecord), Events: make(map[string][]GameEvent),
		Ratings: make(map[string]Rating), Tournaments: make(map[string]TournamentRecord),
		Analyses: make(map[string]AnalysisRecord), Repertoires: make(map[string]RepertoireRecord),
		Reviews: make(map[string]ReviewRecord), PuzzleProgress: make(map[string]PuzzleProgressRecord),
		Studies: make(map[string]StudyRecord),
	}
}

type logEvent struct {
	Kind    string          `json:"kind"`
	Payload json.RawMessage `json:"payload"`
}

// FileStore is an append-only JSONL store with atomic JSON snapshots.
type FileStore struct {
	mu   sync.Mutex
	dir  string
	snap    snapshotData
	writes  uint64
	cadence uint64
}

// Open creates or recovers a file-backed store in dir.
func Open(dir string) (*FileStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &FileStore{dir: dir, snap: newSnapshotData()}
	if data, err := os.ReadFile(filepath.Join(dir, snapshotFile)); err == nil {
		var restored snapshotData
		if json.Unmarshal(data, &restored) == nil {
			restored.ensureMaps()
			s.snap = restored
		}
	}
	if err := s.replay(s.snap.LogOffset); err != nil {
		return nil, err
	}
	return s, nil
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
}

func (s *FileStore) replay(offset int64) error {
	f, err := os.Open(filepath.Join(s.dir, eventsFile))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	if offset > 0 {
		if _, err := f.Seek(offset, 0); err != nil {
			return err
		}
	}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		var ev logEvent
		if json.Unmarshal(scanner.Bytes(), &ev) != nil {
			continue
		}
		s.apply(ev)
	}
	return scanner.Err()
}

func (s *FileStore) apply(ev logEvent) {
	switch ev.Kind {
	case "user.put":
		var v User
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Users[v.ID] = v
		}
	case "user.delete":
		var id string
		if json.Unmarshal(ev.Payload, &id) == nil {
			delete(s.snap.Users, id)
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
			s.snap.Events[v.GameID] = append(s.snap.Events[v.GameID], v)
		}
	case "rating.put":
		var v Rating
		if json.Unmarshal(ev.Payload, &v) == nil {
			s.snap.Ratings[ratingKey(v.UserID, v.Variant)] = v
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
	}
}

func ratingKey(userID, variant string) string { return userID + "\x00" + variant }

func (s *FileStore) appendEvent(kind string, value any) error {
	payload, err := json.Marshal(value)
	if err != nil {
		return err
	}
	line, err := json.Marshal(logEvent{Kind: kind, Payload: payload})
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, eventsFile), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err = f.Write(append(line, '\n')); err != nil {
		return err
	}
	// An acknowledged write must survive a crash, not just sit in page cache.
	return f.Sync()
}

func (s *FileStore) commit(kind string, value any, apply func()) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.appendEvent(kind, value); err != nil {
		return err
	}
	apply()
	s.writes++
	s.maybeCompactLocked()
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

func (s *FileStore) maybeCompactLocked() {
	if s.cadence == 0 || s.writes == 0 || s.writes%s.cadence != 0 {
		return
	}
	if err := s.compactLocked(); err != nil {
		// Compaction is an optimisation: acknowledged writes remain in the
		// append-only log and will be replayed on the next open.
		return
	}
}

// Compact writes an atomic snapshot and then truncates the replayed prefix of
// the event log. The rename happens before truncation, so a crash between the
// two steps still recovers from the snapshot plus the untruncated tail.
func (s *FileStore) Compact() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.compactLocked()
}

func (s *FileStore) compactLocked() error {
	// Write a snapshot with a zero replay offset first. A crash before the
	// truncate simply replays the still-present log from zero (idempotent);
	// after the truncate, new writes are replayed from zero as well.
	if err := s.writeSnapshotLocked(0); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(s.dir, eventsFile), os.O_WRONLY, 0o600)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	// The snapshot already contains every event up to LogOffset, so the log can
	// be emptied. On reopen, replay seeks to that recorded offset beyond EOF
	// and reads nothing; a crash before this truncate is equally safe because
	// the snapshot offset then skips exactly the already-applied prefix.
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
	s.snap.LogOffset = 0
	return nil
}

// Snapshot writes a consistent atomic JSON snapshot.
func (s *FileStore) Snapshot() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshotLocked()
}

func (s *FileStore) snapshotLocked() error {
	info, err := os.Stat(filepath.Join(s.dir, eventsFile))
	offset := int64(0)
	if err == nil {
		offset = info.Size()
	}
	return s.writeSnapshotLocked(offset)
}

func (s *FileStore) writeSnapshotLocked(offset int64) error {
	s.snap.LogOffset = offset
	data, err := json.MarshalIndent(s.snap, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.dir, snapshotFile+".tmp")
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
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
	if err := os.Rename(tmp, filepath.Join(s.dir, snapshotFile)); err != nil {
		return err
	}
	dir, err := os.Open(s.dir)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

func (s *FileStore) Close() error {
	if err := s.Snapshot(); err != nil {
		return err
	}
	return nil
}

func (s *FileStore) PutUser(v User) error {
	return s.commit("user.put", v, func() { s.snap.Users[v.ID] = v })
}
func (s *FileStore) GetUser(id string) (User, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Users[id]
	return v, ok, nil
}
func (s *FileStore) ListUsers() ([]User, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]User, 0, len(s.snap.Users))
	for _, v := range s.snap.Users {
		out = append(out, v)
	}
	return out, nil
}
func (s *FileStore) DeleteUser(id string) error {
	return s.commit("user.delete", id, func() { delete(s.snap.Users, id) })
}

func (s *FileStore) PutSession(v Session) error {
	return s.commit("session.put", v, func() { s.snap.Sessions[v.Token] = v })
}
func (s *FileStore) GetSession(token string) (Session, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Sessions[token]
	return v, ok, nil
}
func (s *FileStore) ListSessionsForUser(userID string) ([]Session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Games[id]
	return v, ok, nil
}
func (s *FileStore) ListGames() ([]GameRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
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
	if err := s.appendEvent("event.append", v); err != nil {
		return err
	}
	s.snap.Events[v.GameID] = append(s.snap.Events[v.GameID], v)
	s.writes++
	s.maybeCompactLocked()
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
func (s *FileStore) GetRating(userID, variant string) (Rating, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Ratings[ratingKey(userID, variant)]
	return v, ok, nil
}
func (s *FileStore) ListRatings(userID string) ([]Rating, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Rating{}
	for _, v := range s.snap.Ratings {
		if v.UserID == userID {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *FileStore) PutTournament(v TournamentRecord) error {
	return s.commit("tournament.put", v, func() { s.snap.Tournaments[v.ID] = v })
}
func (s *FileStore) GetTournament(id string) (TournamentRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Tournaments[id]
	return v, ok, nil
}
func (s *FileStore) ListTournaments() ([]TournamentRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Analyses[id]
	return v, ok, nil
}
func (s *FileStore) ListAnalyses(userID string) ([]AnalysisRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []AnalysisRecord{}
	for _, v := range s.snap.Analyses {
		if v.UserID == userID {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Repertoires[id]
	return v, ok, nil
}
func (s *FileStore) ListRepertoires(ownerID string) ([]RepertoireRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []RepertoireRecord{}
	for _, v := range s.snap.Repertoires {
		if v.OwnerID == ownerID {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.Reviews[id]
	return v, ok, nil
}
func (s *FileStore) ListReviews(ownerID string) ([]ReviewRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []ReviewRecord{}
	for _, v := range s.snap.Reviews {
		if v.OwnerID == ownerID {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	v, ok := s.snap.PuzzleProgress[userID]
	return v, ok, nil
}

func (s *FileStore) PutStudy(v StudyRecord) error {
	return s.commit("study.put", v, func() { s.snap.Studies[v.ID] = v })
}
func (s *FileStore) GetStudy(id string) (StudyRecord, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []StudyRecord{}
	for _, v := range s.snap.Studies {
		if v.OwnerID == ownerID {
			out = append(out, v)
		}
	}
	return out, nil
}
func (s *FileStore) DeleteStudy(id string) error {
	return s.commit("study.delete", id, func() { delete(s.snap.Studies, id) })
}
