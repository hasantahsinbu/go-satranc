package server

import (
	"errors"
	"testing"

	"go-satranc/internal/storage"
)

type failingSessionRepository struct{}

func (failingSessionRepository) PutSession(storage.Session) error { return errors.New("disk full") }
func (failingSessionRepository) GetSession(string) (storage.Session, bool, error) {
	return storage.Session{}, false, nil
}
func (failingSessionRepository) ListSessionsForUser(string) ([]storage.Session, error) {
	return nil, nil
}
func (failingSessionRepository) DeleteSession(string) error        { return nil }
func (failingSessionRepository) PutEpochs(map[string]uint64) error { return nil }
func (failingSessionRepository) GetEpochs() (map[string]uint64, error) {
	return map[string]uint64{}, nil
}

func TestAuditFailedSessionIssueDoesNotLeaveUsableCredential(t *testing.T) {
	sessions := NewSessionManager(failingSessionRepository{})
	if _, err := sessions.Issue("", "guest"); err == nil {
		t.Fatal("durable session failure was ignored")
	}
	sessions.mu.RLock()
	remaining := len(sessions.local)
	sessions.mu.RUnlock()
	if remaining != 0 {
		t.Fatalf("failed issue left %d cached credentials", remaining)
	}
}
