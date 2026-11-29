package storage

import (
	"testing"
	"time"
)

type memoryStore struct{}

func (memoryStore) PutUser(User) error                                  { return nil }
func (memoryStore) GetUser(string) (User, bool, error)                  { return User{}, false, nil }
func (memoryStore) ListUsers() ([]User, error)                          { return nil, nil }
func (memoryStore) DeleteUser(string) error                             { return nil }
func (memoryStore) PutSession(Session) error                            { return nil }
func (memoryStore) GetSession(string) (Session, bool, error)            { return Session{}, false, nil }
func (memoryStore) ListSessionsForUser(string) ([]Session, error)       { return nil, nil }
func (memoryStore) DeleteSession(string) error                          { return nil }
func (memoryStore) PutGame(GameRecord) error                            { return nil }
func (memoryStore) GetGame(string) (GameRecord, bool, error)            { return GameRecord{}, false, nil }
func (memoryStore) ListGames() ([]GameRecord, error)                    { return nil, nil }
func (memoryStore) DeleteGame(string) error                             { return nil }
func (memoryStore) AppendGameEvent(GameEvent) error                     { return nil }
func (memoryStore) GameEvents(string) ([]GameEvent, error)              { return nil, nil }
func (memoryStore) GameEventsSince(string, uint64) ([]GameEvent, error) { return nil, nil }
func (memoryStore) PutRating(Rating) error                              { return nil }
func (memoryStore) GetRating(string, string) (Rating, bool, error)      { return Rating{}, false, nil }
func (memoryStore) ListRatings(string) ([]Rating, error)                { return nil, nil }
func (memoryStore) PutTournament(TournamentRecord) error                { return nil }
func (memoryStore) GetTournament(string) (TournamentRecord, bool, error) {
	return TournamentRecord{}, false, nil
}
func (memoryStore) ListTournaments() ([]TournamentRecord, error) { return nil, nil }
func (memoryStore) DeleteTournament(string) error                { return nil }
func (memoryStore) PutAnalysis(AnalysisRecord) error             { return nil }
func (memoryStore) GetAnalysis(string) (AnalysisRecord, bool, error) {
	return AnalysisRecord{}, false, nil
}
func (memoryStore) ListAnalyses(string) ([]AnalysisRecord, error) { return nil, nil }
func (memoryStore) DeleteAnalysis(string) error                   { return nil }
func (memoryStore) PutRepertoire(RepertoireRecord) error           { return nil }
func (memoryStore) GetRepertoire(string) (RepertoireRecord, bool, error) {
	return RepertoireRecord{}, false, nil
}
func (memoryStore) ListRepertoires(string) ([]RepertoireRecord, error) { return nil, nil }
func (memoryStore) DeleteRepertoire(string) error                  { return nil }
func (memoryStore) PutReview(ReviewRecord) error                    { return nil }
func (memoryStore) GetReview(string) (ReviewRecord, bool, error) {
	return ReviewRecord{}, false, nil
}
func (memoryStore) ListReviews(string) ([]ReviewRecord, error) { return nil, nil }
func (memoryStore) DeleteReview(string) error                  { return nil }
func (memoryStore) PutPuzzleProgress(PuzzleProgressRecord) error { return nil }
func (memoryStore) GetPuzzleProgress(string) (PuzzleProgressRecord, bool, error) {
	return PuzzleProgressRecord{}, false, nil
}
func (memoryStore) PutStudy(StudyRecord) error                    { return nil }
func (memoryStore) GetStudy(string) (StudyRecord, bool, error) {
	return StudyRecord{}, false, nil
}
func (memoryStore) FindStudyByShareToken(string) (StudyRecord, bool, error) {
	return StudyRecord{}, false, nil
}
func (memoryStore) ListStudies(string) ([]StudyRecord, error) { return nil, nil }
func (memoryStore) DeleteStudy(string) error                  { return nil }
func (memoryStore) Close() error                                  { return nil }

func TestStorageInterfacesAreImplementable(t *testing.T) {
	var s Store = memoryStore{}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.PutRating(Rating{UserID: "u", Variant: "standard", UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}
