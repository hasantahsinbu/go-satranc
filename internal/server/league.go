package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/storage"
)

var leagueTierNames = []string{"Bronz", "Gümüş", "Altın", "Platin", "Zümrüt", "Elmas"}

// LeagueRepository is the durable subset used by LeagueService.
type LeagueRepository interface {
	PutLeagueMembership(storage.LeagueMembership) error
	GetLeagueMembership(userID string) (storage.LeagueMembership, bool, error)
	ListLeagueMemberships(tier int) ([]storage.LeagueMembership, error)
	PutLeagueWeek(storage.LeagueWeek) error
	GetLeagueWeek(weekKey string, tier int) (storage.LeagueWeek, bool, error)
	ListLeagueWeeks() ([]storage.LeagueWeek, error)
}

type leagueMemory struct {
	mu    sync.RWMutex
	byID  map[string]storage.LeagueMembership
	weeks map[string]storage.LeagueWeek
}

var fallbackLeague = &leagueMemory{byID: make(map[string]storage.LeagueMembership), weeks: make(map[string]storage.LeagueWeek)}

func (m *leagueMemory) PutLeagueMembership(v storage.LeagueMembership) error {
	m.mu.Lock()
	m.byID[v.UserID] = v
	m.mu.Unlock()
	return nil
}
func (m *leagueMemory) GetLeagueMembership(userID string) (storage.LeagueMembership, bool, error) {
	m.mu.RLock()
	v, ok := m.byID[userID]
	m.mu.RUnlock()
	return v, ok, nil
}
func (m *leagueMemory) ListLeagueMemberships(tier int) ([]storage.LeagueMembership, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []storage.LeagueMembership{}
	for _, v := range m.byID {
		if tier < 0 || v.Tier == tier {
			out = append(out, v)
		}
	}
	return out, nil
}
func (m *leagueMemory) PutLeagueWeek(v storage.LeagueWeek) error {
	m.mu.Lock()
	m.weeks[fmt.Sprintf("%s|%d", v.WeekKey, v.Tier)] = v
	m.mu.Unlock()
	return nil
}
func (m *leagueMemory) GetLeagueWeek(week string, tier int) (storage.LeagueWeek, bool, error) {
	m.mu.RLock()
	v, ok := m.weeks[fmt.Sprintf("%s|%d", week, tier)]
	m.mu.RUnlock()
	return v, ok, nil
}
func (m *leagueMemory) ListLeagueWeeks() ([]storage.LeagueWeek, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []storage.LeagueWeek{}
	for _, v := range m.weeks {
		out = append(out, v)
	}
	return out, nil
}

// LeagueService owns weekly points and idempotent settlement.
type LeagueService struct {
	mu   sync.Mutex
	repo LeagueRepository
	now  func() time.Time
}

func NewLeagueService() *LeagueService {
	return &LeagueService{repo: fallbackLeague, now: time.Now}
}

func (s *LeagueService) SetRepository(repo LeagueRepository) {
	s.mu.Lock()
	if repo != nil {
		s.repo = repo
	}
	s.mu.Unlock()
}

// WeekKey returns the ISO week key of the UTC Monday-based week.
func WeekKey(t time.Time) string {
	y, w := t.UTC().ISOWeek()
	return fmt.Sprintf("%d-W%02d", y, w)
}

func dayKey(t time.Time) string { return t.UTC().Format("2006-01-02") }

func weekStart(t time.Time) time.Time {
	t = t.UTC()
	days := (int(t.Weekday()) + 6) % 7
	start := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -days)
	return start
}

// Join is idempotent and starts at Bronz with zero points.
func (s *LeagueService) Join(userID string) (storage.LeagueMembership, error) {
	if strings.TrimSpace(userID) == "" {
		return storage.LeagueMembership{}, fmt.Errorf("account required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	if v, ok, _ := s.repo.GetLeagueMembership(userID); ok {
		return v, nil
	}
	v := storage.LeagueMembership{UserID: userID, Tier: 0, Points: 0, WeekKey: WeekKey(now),
		JoinedAt: now, UpdatedAt: now, WeekOpponents: map[string]int{}}
	if err := s.repo.PutLeagueMembership(v); err != nil {
		return storage.LeagueMembership{}, err
	}
	return v, nil
}

// RecordRatedGame awards authoritative points with daily/repeat caps.
func (s *LeagueService) RecordRatedGame(userID, opponentID, result string) error {
	if userID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	v, ok, _ := s.repo.GetLeagueMembership(userID)
	if !ok {
		return nil // guests/players who did not join do not accrue points
	}
	week := WeekKey(now)
	if v.WeekKey != week {
		v.WeekKey, v.Points, v.WeekWins, v.PuzzleWeekPoints = week, 0, 0, 0
		v.WeekOpponents = map[string]int{}
	}
	if v.DayKey != dayKey(now) {
		v.DayKey, v.DayRatedGames = dayKey(now), 0
	}
	if v.DayRatedGames >= 20 || v.WeekOpponents[opponentID] >= 3 {
		return nil
	}
	v.DayRatedGames++
	if opponentID != "" {
		v.WeekOpponents[opponentID]++
	}
	switch result {
	case "win":
		v.Points += 3
		v.WeekWins++
	case "draw":
		v.Points++
	}
	v.UpdatedAt = now
	return s.repo.PutLeagueMembership(v)
}

func (s *LeagueService) RecordPuzzle(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	v, ok, _ := s.repo.GetLeagueMembership(userID)
	if !ok {
		return nil
	}
	if v.WeekKey != WeekKey(now) {
		v.WeekKey, v.Points, v.WeekWins, v.PuzzleWeekPoints = WeekKey(now), 0, 0, 0
	}
	if v.PuzzleWeekPoints >= 50 {
		return nil
	}
	v.PuzzleWeekPoints++
	v.Points++
	v.UpdatedAt = now
	return s.repo.PutLeagueMembership(v)
}

func (s *LeagueService) RecordQuest(userID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	v, ok, _ := s.repo.GetLeagueMembership(userID)
	if !ok {
		return nil
	}
	if v.WeekKey != WeekKey(now) {
		v.WeekKey, v.Points, v.WeekWins, v.PuzzleWeekPoints = WeekKey(now), 0, 0, 0
	}
	v.Points += 2
	v.UpdatedAt = now
	return s.repo.PutLeagueMembership(v)
}

// Settle settles the previous week exactly once per (weekKey,tier).
func (s *LeagueService) Settle(now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := weekStart(now).AddDate(0, 0, -7)
	prevKey := WeekKey(prev)
	current := WeekKey(now)
	for tier := 0; tier < len(leagueTierNames); tier++ {
		if _, ok, _ := s.repo.GetLeagueWeek(prevKey, tier); ok {
			continue
		}
		all, _ := s.repo.ListLeagueMemberships(tier)
		members := make([]storage.LeagueMembership, 0, len(all))
		for _, m := range all {
			if m.SettledWeek != prevKey && m.WeekKey == prevKey {
				members = append(members, m)
			}
		}
		if len(members) == 0 {
			continue
		}
		sort.Slice(members, func(i, j int) bool {
			if members[i].Points != members[j].Points {
				return members[i].Points > members[j].Points
			}
			if members[i].WeekWins != members[j].WeekWins {
				return members[i].WeekWins > members[j].WeekWins
			}
			return members[i].UserID < members[j].UserID
		})
		n := len(members)
		zone := (n + 4) / 5
		if zone < 1 {
			zone = 1
		}
		if zone > 10 {
			zone = 10
		}
		week := storage.LeagueWeek{WeekKey: prevKey, Tier: tier, SettledAt: now.UTC()}
		for i, m := range members {
			entry := storage.LeagueWeekEntry{UserID: m.UserID, Points: m.Points, Wins: m.WeekWins, Rank: i + 1}
			if i < zone && tier < len(leagueTierNames)-1 {
				entry.Promoted = true
				m.Tier++
			} else if i >= n-zone && tier > 0 {
				entry.Demoted = true
				m.Tier--
			}
			week.Entries = append(week.Entries, entry)
			m.Points, m.WeekWins, m.PuzzleWeekPoints = 0, 0, 0
			m.DayRatedGames, m.DayKey = 0, ""
			m.WeekKey = current
			m.SettledWeek = prevKey
			m.WeekOpponents = map[string]int{}
			m.UpdatedAt = now
			_ = s.repo.PutLeagueMembership(m)
		}
		data, _ := json.Marshal(week.Entries)
		sum := sha256.Sum256(data)
		week.EntriesHash = hex.EncodeToString(sum[:])[:16]
		_ = s.repo.PutLeagueWeek(week)
	}
	return nil
}

// SettleIfDue is called from read paths and the background janitor.
func (s *LeagueService) SettleIfDue(now time.Time) { _ = s.Settle(now) }

// Standing is the public projection.
type LeagueStanding struct {
	UserID   string `json:"userId"`
	Username string `json:"username"`
	Tier     int    `json:"tier"`
	TierName string `json:"tierName"`
	Points   int    `json:"points"`
	Rank     int    `json:"rank"`
	Wins     int    `json:"wins"`
	Draws    int    `json:"draws"`
	Losses   int    `json:"losses"`
	Zone     string `json:"zone"`
}

func (s *LeagueService) Standings(tier, limit int, mgr *Manager) []LeagueStanding {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SettleIfDueLocked(s.now())
	if tier < 0 || tier >= len(leagueTierNames) {
		tier = 0
	}
	members, _ := s.repo.ListLeagueMemberships(tier)
	sort.Slice(members, func(i, j int) bool {
		if members[i].Points != members[j].Points {
			return members[i].Points > members[j].Points
		}
		if members[i].WeekWins != members[j].WeekWins {
			return members[i].WeekWins > members[j].WeekWins
		}
		return members[i].UserID < members[j].UserID
	})
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	if len(members) > limit {
		members = members[:limit]
	}
	n := len(members)
	zone := (n + 4) / 5
	if zone < 1 {
		zone = 1
	}
	if zone > 10 {
		zone = 10
	}
	out := make([]LeagueStanding, 0, n)
	for i, m := range members {
		name := m.UserID
		if mgr != nil && mgr.Store() != nil {
			if u, ok, _ := mgr.Store().GetUser(m.UserID); ok && u.Username != "" {
				name = u.Username
			}
		}
		z := "stay"
		if i < zone && tier < len(leagueTierNames)-1 {
			z = "promote"
		}
		if i >= n-zone && tier > 0 {
			z = "demote"
		}
		out = append(out, LeagueStanding{UserID: m.UserID, Username: name, Tier: m.Tier,
			TierName: leagueTierNames[m.Tier], Points: m.Points, Rank: i + 1,
			Wins: m.WeekWins, Zone: z})
	}
	return out
}

func (s *LeagueService) SettleIfDueLocked(now time.Time) {
	// Settle acquires the same mutex; inline a small unlocked variant.
	prev := weekStart(now).AddDate(0, 0, -7)
	prevKey := WeekKey(prev)
	for tier := 0; tier < len(leagueTierNames); tier++ {
		if _, ok, _ := s.repo.GetLeagueWeek(prevKey, tier); ok {
			continue
		}
		all, _ := s.repo.ListLeagueMemberships(tier)
		members := make([]storage.LeagueMembership, 0, len(all))
		for _, m := range all {
			if m.SettledWeek != prevKey && m.WeekKey == prevKey {
				members = append(members, m)
			}
		}
		if len(members) == 0 {
			continue
		}
		sort.Slice(members, func(i, j int) bool { return members[i].Points > members[j].Points })
		n := len(members)
		zone := (n + 4) / 5
		if zone < 1 {
			zone = 1
		}
		if zone > 10 {
			zone = 10
		}
		week := storage.LeagueWeek{WeekKey: prevKey, Tier: tier, SettledAt: now.UTC()}
		for i, m := range members {
			entry := storage.LeagueWeekEntry{UserID: m.UserID, Points: m.Points, Wins: m.WeekWins, Rank: i + 1}
			if i < zone && tier < len(leagueTierNames)-1 {
				entry.Promoted = true
				m.Tier++
			}
			if i >= n-zone && tier > 0 {
				entry.Demoted = true
				m.Tier--
			}
			week.Entries = append(week.Entries, entry)
			m.Points = 0
			m.WeekWins = 0
			m.WeekKey = WeekKey(now)
			m.SettledWeek = prevKey
			m.UpdatedAt = now
			_ = s.repo.PutLeagueMembership(m)
		}
		data, _ := json.Marshal(week.Entries)
		sum := sha256.Sum256(data)
		week.EntriesHash = hex.EncodeToString(sum[:])[:16]
		_ = s.repo.PutLeagueWeek(week)
	}
}

func (s *LeagueService) Membership(userID string) (storage.LeagueMembership, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.SettleIfDueLocked(s.now())
	v, ok, _ := s.repo.GetLeagueMembership(userID)
	return v, ok
}

func (s *LeagueService) History(userID string) []storage.LeagueWeek {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, _ := s.repo.ListLeagueWeeks()
	out := []storage.LeagueWeek{}
	for _, w := range all {
		for _, e := range w.Entries {
			if e.UserID == userID {
				out = append(out, w)
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].WeekKey > out[j].WeekKey })
	if len(out) > 12 {
		out = out[:12]
	}
	return out
}
