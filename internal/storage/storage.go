// Package storage defines persistence contracts for go-satranc. Implementations
// must use only the Go standard library unless a new ADR approves a dependency.
package storage

import (
	"time"

	"go-satranc/internal/chess"
)

// User is a persisted account record.
type User struct {
	ID           string
	Username     string
	EmailHash    string
	PasswordHash string
	CreatedAt    time.Time
}

// Session is a server-issued credential bound to a user or guest identity.
type Session struct {
	Token     string
	UserID    string
	GuestID   string
	ExpiresAt time.Time
	CreatedAt time.Time
	Epoch     uint64 // per-user revocation epoch; 0 for legacy sessions
}

// GameRecord is the durable metadata of a game.
type GameRecord struct {
	ID           string
	Variant      string
	WhiteID      string
	BlackID      string
	Result       string
	PGN          string
	SnapshotJSON string `json:"snapshotJson,omitempty"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// GameEvent is one append-only state event for a game.
type GameEvent struct {
	ID        string
	GameID    string
	Seq       uint64
	Type      string
	Payload   string
	CreatedAt time.Time
}

// Rating is a per-user, per-variant Glicko-2 rating record.
type Rating struct {
	UserID     string
	Variant    string
	Rating     float64
	Deviation  float64
	Volatility float64
	UpdatedAt  time.Time
}

// TournamentRecord is persisted tournament metadata and standings.
type TournamentRecord struct {
	ID        string
	HostID    string
	Format    string
	Settings  string
	Status    string
	Standings string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// AnalysisRecord is a named saved analysis (move tree JSON).
type AnalysisRecord struct {
	ID      string
	UserID  string
	Name    string
	Variant string
	Tree    string
	// Tags and Version are additive (V40-11): tags power search and
	// duplicate detection; Version is an optimistic-concurrency guard.
	Tags      []string `json:"tags,omitempty"`
	Version   uint64   `json:"version,omitempty"`
	CreatedAt time.Time
	UpdatedAt time.Time
}

// UserRepository stores accounts.
type UserRepository interface {
	PutUser(User) error
	GetUser(id string) (User, bool, error)
	GetUserByUsername(username string) (User, bool, error)
	ListUsers() ([]User, error)
	DeleteUser(id string) error
}

// SessionRepository stores server-issued credentials.
type SessionRepository interface {
	PutSession(Session) error
	GetSession(token string) (Session, bool, error)
	ListSessionsForUser(userID string) ([]Session, error)
	DeleteSession(token string) error
	// PutEpochs/GetEpochs persist per-user revocation epochs across restarts.
	PutEpochs(map[string]uint64) error
	GetEpochs() (map[string]uint64, error)
}

// GameRepository stores finished and active game records.
type GameRepository interface {
	PutGame(GameRecord) error
	GetGame(id string) (GameRecord, bool, error)
	ListGames() ([]GameRecord, error)
	DeleteGame(id string) error
}

// GameEventRepository stores append-only game event streams.
type GameEventRepository interface {
	AppendGameEvent(GameEvent) error
	GameEvents(gameID string) ([]GameEvent, error)
	GameEventsSince(gameID string, seq uint64) ([]GameEvent, error)
}

// RatingRepository stores per-variant ratings.
type RatingRepository interface {
	PutRating(Rating) error
	GetRating(userID, variant string) (Rating, bool, error)
	ListRatings(userID string) ([]Rating, error)
}

// TournamentRepository stores tournaments and standings.
type TournamentRepository interface {
	PutTournament(TournamentRecord) error
	GetTournament(id string) (TournamentRecord, bool, error)
	ListTournaments() ([]TournamentRecord, error)
	DeleteTournament(id string) error
}

// AnalysisRepository stores named analyses.
type AnalysisRepository interface {
	PutAnalysis(AnalysisRecord) error
	GetAnalysis(id string) (AnalysisRecord, bool, error)
	ListAnalyses(userID string) ([]AnalysisRecord, error)
	DeleteAnalysis(id string) error
}

// RepertoireRecord is a named opening repertoire with its PGN kept verbatim
// (including variations and comments) for a lossless round trip. Version is
// used for optimistic concurrency: updates must carry the current version.
type RepertoireRecord struct {
	ID        string
	OwnerID   string
	Color     string // white | black
	Name      string
	PGN       string
	Version   uint64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// RepertoireRepository stores opening repertoires.
type RepertoireRepository interface {
	PutRepertoire(RepertoireRecord) error
	GetRepertoire(id string) (RepertoireRecord, bool, error)
	ListRepertoires(ownerID string) ([]RepertoireRecord, error)
	DeleteRepertoire(id string) error
}

// ReviewRecord is one SM-2 scheduling card for a repertoire position.
type ReviewRecord struct {
	ID           string
	OwnerID      string
	RepertoireID string
	MoveUCI      string
	Easiness     float64
	IntervalDays int
	Repetitions  int
	Attempts     int
	LastGrade    int
	DueAt        time.Time
	UpdatedAt    time.Time
}

// ReviewRepository stores spaced-repetition progress.
type ReviewRepository interface {
	PutReview(ReviewRecord) error
	GetReview(id string) (ReviewRecord, bool, error)
	ListReviews(ownerID string) ([]ReviewRecord, error)
	DeleteReview(id string) error
}

// PuzzleProgressRecord is one user's puzzle rating, daily streak and solved
// puzzle ledger. The ledger prevents a solved puzzle from inflating rating.
type PuzzleProgressRecord struct {
	UserID     string
	Rating     float64
	Streak     int
	BestStreak int
	LastDay    string
	SolvedIDs  []string
	UpdatedAt  time.Time
}

// PuzzleProgressRepository stores puzzle training progress.
type PuzzleProgressRepository interface {
	PutPuzzleProgress(PuzzleProgressRecord) error
	GetPuzzleProgress(userID string) (PuzzleProgressRecord, bool, error)
}

// StudyArrow is one drawn arrow attached to a chapter position.
type StudyArrow struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Color string `json:"color,omitempty"`
}

// StudyChapter is one line of study. PGN is kept verbatim while the structured
// maps preserve annotations that the PGN tag/movetext round trip can lose.
type StudyChapter struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	PGN        string            `json:"pgn"`
	NAGs       map[string]string `json:"nags,omitempty"`
	Comments   map[string]string `json:"comments,omitempty"`
	Arrows     []StudyArrow      `json:"arrows,omitempty"`
	Highlights []string          `json:"highlights,omitempty"`
	// StartFEN and Tree are additive Phase 9 fields. Older records omit them
	// and are interpreted as standard chess with a tree derived from PGN.
	StartFEN string            `json:"startFen,omitempty"`
	Tree     []*chess.TreeNode `json:"tree,omitempty"`
}

// StudyChapterSummary is the bounded list projection of a chapter: it keeps
// annotations and PGN for compatibility but never carries a potentially huge
// move tree. ChapterCount is filled by the list endpoint.
type StudyChapterSummary struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	PGN        string            `json:"pgn,omitempty"`
	StartFEN   string            `json:"startFen,omitempty"`
	NodeCount  int               `json:"nodeCount"`
	NAGs       map[string]string `json:"nags,omitempty"`
	Comments   map[string]string `json:"comments,omitempty"`
	Arrows     []StudyArrow      `json:"arrows,omitempty"`
	Highlights []string          `json:"highlights,omitempty"`
}

// StudyRecord is a shareable collection of chapters with one read-only token.
type StudyRecord struct {
	ID         string         `json:"id"`
	OwnerID    string         `json:"ownerId"`
	Name       string         `json:"name"`
	Chapters   []StudyChapter `json:"chapters"`
	ShareToken string         `json:"shareToken,omitempty"`
	CreatedAt  time.Time      `json:"createdAt"`
	UpdatedAt  time.Time      `json:"updatedAt"`
	// ChapterCount and ChapterSummaries are additive list projections. Full
	// records leave them empty; the list endpoint fills them and strips trees.
	ChapterCount     int                   `json:"chapterCount,omitempty"`
	ChapterSummaries []StudyChapterSummary `json:"chapterSummaries,omitempty"`
}

// StudyRepository stores study collections.
type StudyRepository interface {
	PutStudy(StudyRecord) error
	GetStudy(id string) (StudyRecord, bool, error)
	FindStudyByShareToken(token string) (StudyRecord, bool, error)
	ListStudies(ownerID string) ([]StudyRecord, error)
	DeleteStudy(id string) error
}

// VariantRecord is a saved custom starting position or Puzzle Studio draft.
// It is deliberately separate from CustomPuzzle: the studio needs owner-bound
// sharing, tags and a reproducible soundness proof, while the legacy custom
// puzzle catalog stays byte-compatible.
type VariantRecord struct {
	ID        string    `json:"id"`
	OwnerID   string    `json:"ownerId"`
	FEN       string    `json:"fen"`
	Side      string    `json:"side"` // w | b, must match the FEN active colour
	Variant   string    `json:"variant"`
	Title     string    `json:"title"`
	Theme     string    `json:"theme,omitempty"`
	Tags      []string  `json:"tags,omitempty"`
	Solution  []string  `json:"solution"`
	Public    bool      `json:"public"`
	ShareCode string    `json:"shareCode,omitempty"`
	Canonical string    `json:"canonical,omitempty"`
	Width     uint8     `json:"width,omitempty"`
	Height    uint8     `json:"height,omitempty"`
	Version   uint64    `json:"version,omitempty"`
	Verified  bool      `json:"verified"`
	Proof     string    `json:"proof,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// VariantRepository stores owner-bound custom positions and studio puzzles.
type VariantRepository interface {
	PutVariant(VariantRecord) error
	GetVariant(id string) (VariantRecord, bool, error)
	ListVariants(ownerID string, publicOnly bool, limit int) ([]VariantRecord, error)
	DeleteVariant(id string) error
	FindVariantByShareCode(code string) (VariantRecord, bool, error)
}

// LeagueMembership is one account's weekly league standing and the bounded
// authoritative counters which enforce point caps. Points always belong to
// WeekKey; SettledWeek records the last week whose promotion/demotion was
// applied, making crash recovery idempotent.
type LeagueMembership struct {
	UserID           string         `json:"userId"`
	Tier             int            `json:"tier"`
	Points           int            `json:"points"`
	WeekKey          string         `json:"weekKey"`
	SettledWeek      string         `json:"settledWeek,omitempty"`
	WeekWins         int            `json:"weekWins,omitempty"`
	DayKey           string         `json:"dayKey,omitempty"`
	DayRatedGames    int            `json:"dayRatedGames,omitempty"`
	PuzzleWeekPoints int            `json:"puzzleWeekPoints,omitempty"`
	WeekOpponents    map[string]int `json:"weekOpponents,omitempty"`
	RecentGames      []string       `json:"recentGames,omitempty"`
	RecentPuzzles    []string       `json:"recentPuzzles,omitempty"`
	RecentQuests     []string       `json:"recentQuests,omitempty"`
	JoinedAt         time.Time      `json:"joinedAt"`
	UpdatedAt        time.Time      `json:"updatedAt"`
}

// LeagueWeekEntry is one member's immutable settlement result.
type LeagueWeekEntry struct {
	UserID   string `json:"userId"`
	Points   int    `json:"points"`
	Wins     int    `json:"wins"`
	Rank     int    `json:"rank"`
	Promoted bool   `json:"promoted,omitempty"`
	Demoted  bool   `json:"demoted,omitempty"`
}

// LeagueWeek is the unique settlement record for one (weekKey, tier) pair.
// It is written before memberships are updated so a crash can be reconciled
// from the record without settling the week twice.
type LeagueWeek struct {
	WeekKey     string            `json:"weekKey"`
	Tier        int               `json:"tier"`
	Entries     []LeagueWeekEntry `json:"entries"`
	EntriesHash string            `json:"hash,omitempty"`
	SettledAt   time.Time         `json:"settledAt"`
}

// LeagueRepository stores weekly memberships and immutable settlement weeks.
type LeagueRepository interface {
	PutLeagueMembership(LeagueMembership) error
	GetLeagueMembership(userID string) (LeagueMembership, bool, error)
	ListLeagueMemberships(tier int) ([]LeagueMembership, error)
	PutLeagueWeek(LeagueWeek) error
	GetLeagueWeek(weekKey string, tier int) (LeagueWeek, bool, error)
	ListLeagueWeeks() ([]LeagueWeek, error)
}

// QuestProgress is one account's progress on one deterministic daily quest.
// Progress is written only by authoritative server hooks.
type QuestProgress struct {
	UserID    string    `json:"userId"`
	DayKey    string    `json:"dayKey"`
	QuestID   string    `json:"questId"`
	Progress  int       `json:"progress"`
	Target    int       `json:"target"`
	Claimed   bool      `json:"claimed"`
	ClaimedAt time.Time `json:"claimedAt,omitempty"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// QuestRepository stores per-day quest progress.
type QuestRepository interface {
	PutQuestProgress(QuestProgress) error
	GetQuestProgress(userID, dayKey, questID string) (QuestProgress, bool, error)
	ListQuestProgress(userID, dayKey string) ([]QuestProgress, error)
}

// Store groups all repositories. A file-backed implementation and a future
// pure-Go SQL implementation can both satisfy it.
type Store interface {
	UserRepository
	SessionRepository
	GameRepository
	GameEventRepository
	RatingRepository
	TournamentRepository
	AnalysisRepository
	RepertoireRepository
	ReviewRepository
	PuzzleProgressRepository
	StudyRepository
	RushSessionRepository
	RushBestRepository
	CustomPuzzleRepository
	ArticleRepository
	Close() error
}

// ContentBlock is one structured article block. Raw HTML is never accepted:
// text is plain, and diagrams carry FEN/PGN data validated by the server.
type ContentBlock struct {
	Type    string `json:"type"`
	Text    string `json:"text,omitempty"`
	FEN     string `json:"fen,omitempty"`
	PGN     string `json:"pgn,omitempty"`
	Caption string `json:"caption,omitempty"`
}

// Article is a community-authored chess article.
type Article struct {
	ID        string         `json:"id"`
	OwnerID   string         `json:"ownerId"`
	Title     string         `json:"title"`
	Summary   string         `json:"summary,omitempty"`
	Category  string         `json:"category,omitempty"`
	Tags      []string       `json:"tags,omitempty"`
	Blocks    []ContentBlock `json:"blocks"`
	Status    string         `json:"status"`
	CreatedAt time.Time      `json:"createdAt"`
	UpdatedAt time.Time      `json:"updatedAt"`
}

// ArticleReaction is one deduplicated bookmark or upvote.
type ArticleReaction struct {
	ArticleID string    `json:"articleId"`
	UserID    string    `json:"userId"`
	Kind      string    `json:"kind"`
	At        time.Time `json:"at"`
}

// ArticleComment is a user comment awaiting owner moderation.
type ArticleComment struct {
	ID        string    `json:"id"`
	ArticleID string    `json:"articleId"`
	AuthorID  string    `json:"authorId"`
	Text      string    `json:"text"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type ArticleRepository interface {
	PutArticle(Article) error
	GetArticle(id string) (Article, bool, error)
	ListArticles() ([]Article, error)
	DeleteArticle(id string) error
	PutArticleReaction(ArticleReaction) error
	DeleteArticleReaction(articleID, userID, kind string) error
	HasArticleReaction(articleID, userID, kind string) bool
	PutArticleComment(ArticleComment) error
	GetArticleComment(id string) (ArticleComment, bool, error)
	ListArticleComments(articleID string) ([]ArticleComment, error)
}
