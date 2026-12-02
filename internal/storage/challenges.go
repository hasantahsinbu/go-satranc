package storage

import (
	"encoding/json"
	"errors"
	"time"
)

const maxChallengeReplayRecords = 4096

// ChallengeRecord is one single-use challenge nonce and its absolute expiry.
// It is security replay state and is deliberately excluded from portable backups.
type ChallengeRecord struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// MarkChallengeUsed atomically expires old entries and marks code if it has
// never been consumed. used=true means the caller must reject a replay.
func (s *FileStore) MarkChallengeUsed(code string, expiresAt, now time.Time) (used bool, retErr error) {
	if code == "" || expiresAt.IsZero() {
		return false, errors.New("invalid challenge replay record")
	}
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	s.mu.RLock()
	expired := make([]string, 0)
	for existing, expiry := range s.snap.Challenges {
		if !now.Before(expiry) {
			expired = append(expired, existing)
		}
	}
	remaining := len(s.snap.Challenges)
	s.mu.RUnlock()
	for _, existing := range expired {
		payload, _ := json.Marshal(existing)
		line, _ := json.Marshal(logEvent{Kind: "challenge.delete", Payload: payload})
		if err := s.appendLine(line); err != nil {
			return false, err
		}
		s.mu.Lock()
		delete(s.snap.Challenges, existing)
		s.writes++
		s.mu.Unlock()
		remaining--
	}
	s.mu.RLock()
	_, alreadyUsed := s.snap.Challenges[code]
	s.mu.RUnlock()
	if alreadyUsed {
		return true, nil
	}
	if remaining >= maxChallengeReplayRecords {
		// Fail closed under sustained pressure; never clear all replay evidence.
		return false, errors.New("challenge replay cache is full")
	}
	payload, err := json.Marshal(ChallengeRecord{Code: code, ExpiresAt: expiresAt.UTC()})
	if err != nil {
		return false, err
	}
	line, err := json.Marshal(logEvent{Kind: "challenge.put", Payload: payload})
	if err != nil {
		return false, err
	}
	if err := s.appendLine(line); err != nil {
		return false, err
	}
	s.mu.Lock()
	s.snap.Challenges[code] = expiresAt.UTC()
	s.writes++
	s.mu.Unlock()
	return false, nil
}
