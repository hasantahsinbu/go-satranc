package server

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/storage"
)

// QuestDefinition is one curated daily objective.
type QuestDefinition struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Metric string `json:"metric"`
	Target int    `json:"target"`
	Reward int    `json:"reward"`
	Active bool   `json:"active"`
}

var questPool = []QuestDefinition{
	{ID: "play3", Title: "3 oyun oyna", Metric: "games", Target: 3, Reward: 2, Active: true},
	{ID: "win2", Title: "2 oyun kazan", Metric: "wins", Target: 2, Reward: 2, Active: true},
	{ID: "solve5", Title: "5 bulmaca çöz", Metric: "puzzles", Target: 5, Reward: 2, Active: true},
	{ID: "mate3", Title: "3 mat bul", Metric: "mates", Target: 3, Reward: 2, Active: true},
	{ID: "check10", Title: "10 şah çek", Metric: "checkmates", Target: 10, Reward: 2, Active: true},
	{ID: "arena1", Title: "Bir turnuva oyunu oyna", Metric: "tournament", Target: 1, Reward: 2, Active: true},
	{ID: "study10", Title: "10 dakika çalış", Metric: "study", Target: 10, Reward: 2, Active: true},
	{ID: "win1", Title: "Günün ilk galibiyeti", Metric: "wins", Target: 1, Reward: 2, Active: true},
}

// QuestRepository is the durable subset used by QuestService.
type QuestRepository interface {
	PutQuestProgress(storage.QuestProgress) error
	GetQuestProgress(userID, dayKey, questID string) (storage.QuestProgress, bool, error)
	ListQuestProgress(userID, dayKey string) ([]storage.QuestProgress, error)
}

type questMemory struct {
	mu sync.RWMutex
	m  map[string]storage.QuestProgress
}

var fallbackQuests = &questMemory{m: make(map[string]storage.QuestProgress)}

func (q *questMemory) PutQuestProgress(v storage.QuestProgress) error {
	q.mu.Lock()
	q.m[v.UserID+"|"+v.DayKey+"|"+v.QuestID] = v
	q.mu.Unlock()
	return nil
}
func (q *questMemory) GetQuestProgress(user, day, id string) (storage.QuestProgress, bool, error) {
	q.mu.RLock()
	v, ok := q.m[user+"|"+day+"|"+id]
	q.mu.RUnlock()
	return v, ok, nil
}
func (q *questMemory) ListQuestProgress(user, day string) ([]storage.QuestProgress, error) {
	q.mu.RLock()
	defer q.mu.RUnlock()
	out := []storage.QuestProgress{}
	for _, v := range q.m {
		if v.UserID == user && v.DayKey == day {
			out = append(out, v)
		}
	}
	return out, nil
}

// QuestService selects and tracks deterministic daily quests.
type QuestService struct {
	mu     sync.Mutex
	repo   QuestRepository
	league *LeagueService
	now    func() time.Time
}

func NewQuestService(league *LeagueService) *QuestService {
	return &QuestService{repo: fallbackQuests, league: league, now: time.Now}
}

func (s *QuestService) SetRepository(repo QuestRepository) {
	s.mu.Lock()
	if repo != nil {
		s.repo = repo
	}
	s.mu.Unlock()
}

// DailyQuest picks exactly three deterministic quests for a user/day.
func DailyQuest(userID, day string) []QuestDefinition {
	pool := append([]QuestDefinition(nil), questPool...)
	mac := hmac.New(sha256.New, []byte(questVersion))
	_, _ = mac.Write([]byte(userID + "|" + day))
	sum := mac.Sum(nil)
	type scored struct {
		def QuestDefinition
		key uint64
	}
	items := make([]scored, 0, len(pool))
	for i, def := range pool {
		var b [8]byte
		copy(b[:], sum[(i*8)%len(sum):])
		items = append(items, scored{def: def, key: binary.BigEndian.Uint64(b[:])})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].key < items[j].key })
	out := make([]QuestDefinition, 0, 3)
	for _, it := range items {
		if it.def.Active {
			out = append(out, it.def)
			if len(out) == 3 {
				break
			}
		}
	}
	return out
}

// Today returns definitions plus the caller's progress.
func (s *QuestService) Today(userID string) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	day := dayKey(now)
	defs := DailyQuest(userID, day)
	out := make([]map[string]any, 0, 3)
	for _, def := range defs {
		p, ok, _ := s.repo.GetQuestProgress(userID, day, def.ID)
		if !ok {
			p = storage.QuestProgress{UserID: userID, DayKey: day, QuestID: def.ID, Target: def.Target, UpdatedAt: now}
			_ = s.repo.PutQuestProgress(p)
		}
		out = append(out, map[string]any{"id": def.ID, "title": def.Title, "metric": def.Metric,
			"target": def.Target, "reward": def.Reward, "progress": p.Progress, "claimed": p.Claimed,
			"claimedAt": p.ClaimedAt, "resetAt": now.AddDate(0, 0, 1).Truncate(24 * time.Hour)})
	}
	return out
}

// RecordEvent increments authoritative quest progress.
func (s *QuestService) RecordEvent(userID, metric string, delta int) {
	if userID == "" || delta <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	day := dayKey(now)
	for _, def := range DailyQuest(userID, day) {
		if def.Metric != metric {
			continue
		}
		p, ok, _ := s.repo.GetQuestProgress(userID, day, def.ID)
		if !ok {
			p = storage.QuestProgress{UserID: userID, DayKey: day, QuestID: def.ID, Target: def.Target}
		}
		if p.Claimed {
			continue
		}
		p.Progress += delta
		if p.Progress > p.Target {
			p.Progress = p.Target
		}
		p.UpdatedAt = now
		_ = s.repo.PutQuestProgress(p)
	}
}

// Claim marks a completed quest claimed exactly once.
func (s *QuestService) Claim(userID, questID string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	day := dayKey(now)
	valid := false
	for _, def := range DailyQuest(userID, day) {
		if def.ID == questID {
			valid = true
			break
		}
	}
	if !valid {
		return 0, fmt.Errorf("quest not found")
	}
	p, ok, _ := s.repo.GetQuestProgress(userID, day, questID)
	if !ok {
		return 0, fmt.Errorf("quest not found")
	}
	if p.Claimed {
		return 0, errQuestClaimed
	}
	if p.Progress < p.Target {
		return 0, fmt.Errorf("quest not complete")
	}
	p.Claimed = true
	p.ClaimedAt = now
	p.UpdatedAt = now
	if err := s.repo.PutQuestProgress(p); err != nil {
		return 0, err
	}
	reward := 2
	if s.league != nil {
		_ = s.league.RecordQuest(userID)
	}
	return reward, nil
}

var errQuestClaimed = fmt.Errorf("quest already claimed")

const questVersion = "tr-1"

func questMetricLabel(metric string) string {
	switch metric {
	case "games":
		return "oyun"
	case "wins":
		return "galibiyet"
	case "puzzles":
		return "bulmaca"
	case "mates":
		return "mat"
	case "tournament":
		return "turnuva oyunu"
	}
	return strings.TrimSpace(metric)
}
