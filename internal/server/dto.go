package server

import (
	"encoding/json"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

type NewGameRequest struct {
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	DelaySeconds     int    `json:"delaySeconds"`
	DelayType        string `json:"delayType"`
	Side             string `json:"side"`
	Difficulty       string `json:"difficulty"`
	Persona          string `json:"persona,omitempty"`
	FEN              string `json:"fen"`
	Variant          string `json:"variant"`
}

type MoveRequest struct {
	GameID       string `json:"gameId"`
	From         string `json:"from"`
	To           string `json:"to"`
	Promo        string `json:"promo"`
	Drop         string `json:"drop,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type RematchRequest struct {
	GameID           string `json:"gameId"`
	SessionToken     string `json:"sessionToken,omitempty"`
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	DelaySeconds     int    `json:"delaySeconds"`
	DelayType        string `json:"delayType"`
	Side             string `json:"side"`
	Difficulty       string `json:"difficulty"`
	Persona          string `json:"persona,omitempty"`
	FEN              string `json:"fen"`
	Variant          string `json:"variant"`
}

type MoveJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
	SAN  string `json:"san"`
	Drop string `json:"drop,omitempty"`
}

// PocketState is the Crazyhouse reserve visible to the client.
type PocketState struct {
	White []string `json:"white"`
	Black []string `json:"black"`
}

type ClockState struct {
	White     int64  `json:"white"`
	Black     int64  `json:"black"`
	Active    string `json:"active"`
	ServerNow int64  `json:"serverNow"`
	Unlimited bool   `json:"unlimited"`
	Running   bool   `json:"running"`
}

type EvaluationJSON struct {
	Centipawns int       `json:"centipawns,omitempty"` // White's perspective, positive favours White
	Mate       int       `json:"mate,omitempty"`       // >0 White mates in N, <0 Black mates in N, 0 none
	Depth      int       `json:"depth,omitempty"`      // search depth, 0 when only a static score is available
	Pending    bool      `json:"pending"`              // a deeper search is still running
	BestMove   *MoveJSON `json:"bestMove,omitempty"`
}

type EvalResponse struct {
	OK         bool           `json:"ok"`
	Evaluation EvaluationJSON `json:"evaluation"`
	FEN        string         `json:"fen"`
	Deep       bool           `json:"deep"`
}

type MaterialJSON struct {
	Advantage     int      `json:"advantage"` // White minus Black, in pawns
	CapturedWhite []string `json:"capturedWhite"`
	CapturedBlack []string `json:"capturedBlack"`
}

type GameState struct {
	GameID       string         `json:"gameId,omitempty"`
	FEN          string         `json:"fen"`
	Variant      string         `json:"variant,omitempty"`
	WhiteChecks  int            `json:"whiteChecks,omitempty"`
	BlackChecks  int            `json:"blackChecks,omitempty"`
	Board        [64]int8       `json:"board"`
	Turn         string         `json:"turn"`
	Status       string         `json:"status"`
	ResultReason string         `json:"resultReason"`
	LastMove     *MoveJSON      `json:"lastMove"`
	Moves        []string       `json:"moves"`
	PGN          string         `json:"pgn"`
	Clocks       ClockState     `json:"clocks"`
	Evaluation   EvaluationJSON `json:"evaluation"`
	Material     MaterialJSON   `json:"material"`
	EcoCode      string         `json:"ecoCode,omitempty"`
	OpeningName  string         `json:"openingName,omitempty"`
	PlayerColor  string         `json:"playerColor,omitempty"`
	Difficulty   string         `json:"difficulty,omitempty"`
	TimeControl  string         `json:"timeControl,omitempty"`
	Persona      string         `json:"persona,omitempty"`
	PersonaName  string         `json:"personaName,omitempty"`
	InCheck      bool           `json:"inCheck"`
	LegalMoves   []MoveJSON     `json:"legalMoves,omitempty"`
	Pockets      *PocketState   `json:"pockets,omitempty"`
	BerserkWhite bool           `json:"berserkWhite,omitempty"`
	BerserkBlack bool           `json:"berserkBlack,omitempty"`
	Series       *SeriesState   `json:"series,omitempty"`
}

// RoomEventForViewer narrows a shared state event to one subscriber's view.
// Malformed state envelopes fail closed instead of forwarding an authoritative
// payload whose viewer fields could not be verified.
func RoomEventForViewer(raw []byte, viewerID string, spectator bool) []byte {
	var shared roomBroadcast
	if err := json.Unmarshal(raw, &shared); err != nil || shared.Host == nil {
		return []byte(`{}`)
	}
	view := publicRoomState(shared.Host)
	if !spectator {
		if shared.GuestID != "" && viewerID == shared.GuestID && shared.Guest != nil {
			view = shared.Guest
		} else if shared.HostID != "" && viewerID == shared.HostID {
			view = shared.Host
		}
	}
	if view != nil {
		view.Note = shared.Note
	}
	out, err := json.Marshal(view)
	if err != nil {
		return nil
	}
	return out
}

// publicRoomState removes per-player private fields from a spectator view.
func publicRoomState(st *RoomState) *RoomState {
	if st == nil {
		return nil
	}
	view := *st
	view.YourColor = ""
	view.YourSeat = "spectator"
	view.Role = "spectator"
	view.DrawOfferedBy = ""
	view.PremoveQueue = nil
	if st.Game != nil {
		game := *st.Game
		game.LegalMoves = nil
		game.Evaluation = EvaluationJSON{}
		game.PlayerColor = ""
		view.Game = &game
	}
	return &view
}

type SeriesState struct {
	BestOf    int `json:"bestOf"`
	Target    int `json:"targetWins"`
	WhiteWins int `json:"whiteWins"`
	BlackWins int `json:"blackWins"`
	Draws     int `json:"draws"`
	Game      int `json:"game"`
}

type RoomRequest struct {
	RoomID           string `json:"roomId"`
	ClientID         string `json:"clientId"`
	Side             string `json:"side"`
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	DelaySeconds     int    `json:"delaySeconds"`
	DelayType        string `json:"delayType"`
	IsPublic         bool   `json:"isPublic"`
	Variant          string `json:"variant"`
	From             string `json:"from"`
	To               string `json:"to"`
	Promo            string `json:"promo"`
	Drop             string `json:"drop,omitempty"`
	// Ply is the optional idempotency token for /api/room/move
	// (MINIPRO-5): the number of plies already played when the move was
	// composed, i.e. the expected MoveCount before this move. nil means
	// the legacy client sent no ply and the move is validated only by
	// turn + legality. A present ply below the server's current count
	// is a stale/duplicate delivery and above it is from the future;
	// both are rejected without touching the board.
	Ply          *int            `json:"ply,omitempty"`
	Action       string          `json:"action"`
	SessionToken string          `json:"sessionToken,omitempty"`
	Type         string          `json:"type"`
	Data         json.RawMessage `json:"data"`
	BestOf       int             `json:"bestOf"`
	TournamentID string          `json:"tournamentId"`
	Berserk      bool            `json:"berserk"`
}

type RoomResponse struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error,omitempty"`
	RoomID    string     `json:"roomId,omitempty"`
	ClientID  string     `json:"clientId,omitempty"`
	SeatToken string     `json:"seatToken,omitempty"`
	InviteURL string     `json:"inviteUrl,omitempty"`
	MoveCount int        `json:"moveCount,omitempty"`
	Applied   bool       `json:"applied,omitempty"`
	State     *RoomState `json:"state,omitempty"`
}

type LobbyRoom struct {
	ID               string `json:"id"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	Status           string `json:"status"`
	MoveCount        int    `json:"moveCount"`
	SpectatorCount   int    `json:"spectatorCount"`
	Variant          string `json:"variant,omitempty"`
}

type LobbyResponse struct {
	OK    bool        `json:"ok"`
	Rooms []LobbyRoom `json:"rooms"`
}

// DifficultyRequest is the PATCH /api/game/{id}/difficulty contract. Exactly
// one of difficulty (string token) or level (1..10) is required.
type DifficultyRequest struct {
	Difficulty   string `json:"difficulty,omitempty"`
	Level        int    `json:"level,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}

// DifficultyResponse confirms the applied engine configuration and returns a
// fresh game state so the UI can synchronise without a page reload.
type DifficultyResponse struct {
	OK           bool       `json:"ok"`
	GameID       string     `json:"gameId"`
	Difficulty   string     `json:"difficulty"`
	Persona      string     `json:"persona,omitempty"`
	PersonaName  string     `json:"personaName,omitempty"`
	Name         string     `json:"name"`
	Depth        int        `json:"depth"`
	TimeBudgetMS int64      `json:"timeBudgetMs"`
	TargetElo    int        `json:"targetElo,omitempty"`
	Error        string     `json:"error,omitempty"`
	State        *GameState `json:"state,omitempty"`
}

type SpectateResponse struct {
	OK          bool       `json:"ok"`
	RoomID      string     `json:"roomId"`
	SpectatorID string     `json:"spectatorId"`
	State       *RoomState `json:"state,omitempty"`
}

type PuzzleRandomResponse struct {
	OK     bool       `json:"ok"`
	Error  string     `json:"error,omitempty"`
	Puzzle *ai.Puzzle `json:"puzzle,omitempty"`
}

type PuzzleMoveRequest struct {
	ID    string `json:"id"`
	FEN   string `json:"fen"`
	From  string `json:"from"`
	To    string `json:"to"`
	Promo string `json:"promo"`
}

type PuzzleMoveResponse struct {
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Correct  bool      `json:"correct"`
	Solved   bool      `json:"solved"`
	NextFEN  string    `json:"nextFen,omitempty"`
	AutoMove *MoveJSON `json:"autoMove,omitempty"`
	AutoFEN  string    `json:"autoFen,omitempty"`
	HintFrom string    `json:"hintFrom,omitempty"`
}

type ArenaRequest struct {
	Name             string `json:"name"`
	Code             string `json:"code"`
	DurationMinutes  int    `json:"durationMinutes"`
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	Variant          string `json:"variant"`
	MaxPlayers       int    `json:"maxPlayers"`
	IsPublic         bool   `json:"isPublic"`
	PlayerID         string `json:"playerId"`
	PlayerName       string `json:"playerName"`
	Format           string `json:"format"`
	Password         string `json:"password"`
	AllowBerserk     bool   `json:"allowBerserk"`
	// HostID is retained only for wire compatibility; it is never trusted.
	HostID string `json:"hostId,omitempty"`
	// SessionToken authenticates the creator; HostIdentity is server-populated.
	SessionToken string `json:"sessionToken,omitempty"`
	HostIdentity string `json:"-"`
}

type TournamentSettingsRequest struct {
	Name         string `json:"name"`
	Format       string `json:"format"`
	Password     string `json:"password"`
	AllowBerserk *bool  `json:"allowBerserk"`
	MaxPlayers   int    `json:"maxPlayers"`
	DurationMin  int    `json:"durationMinutes"`
	BaseSeconds  int    `json:"baseSeconds"`
	IncSeconds   int    `json:"incSeconds"`
	Variant      string `json:"variant"`
	// HostID is never an authority; hostKey or a validated session is.
	HostID       string `json:"hostId,omitempty"`
	HostKey      string `json:"hostKey,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
	HostIdentity string `json:"-"`
	PlayerID     string `json:"playerId"`
	Action       string `json:"action"`
	Target       string `json:"target"`
}

type ArenaPlayerJSON struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Score        int    `json:"score"`
	Streak       int    `json:"streak"`
	Status       string `json:"status"`
	GamesPlayed  int    `json:"gamesPlayed"`
	OnFire       bool   `json:"onFire,omitempty"`
	PointsPerWin int    `json:"pointsPerWin,omitempty"`
	Berserk      bool   `json:"berserk,omitempty"`
}

type ArenaPairingJSON struct {
	ID           string `json:"id"`
	White        string `json:"white"`
	Black        string `json:"black"`
	RoomID       string `json:"roomId"`
	Result       string `json:"result,omitempty"`
	Finished     bool   `json:"finished"`
	BerserkWhite bool   `json:"berserkWhite,omitempty"`
	BerserkBlack bool   `json:"berserkBlack,omitempty"`
}

type ArenaStateJSON struct {
	ID              string                       `json:"id"`
	Code            string                       `json:"code"`
	Name            string                       `json:"name"`
	DurationMin     int                          `json:"durationMinutes"`
	EndsAt          int64                        `json:"endsAt"`
	Variant         string                       `json:"variant"`
	Status          string                       `json:"status"`
	Players         []ArenaPlayerJSON            `json:"players"`
	Pairings        []ArenaPairingJSON           `json:"pairings"`
	Leaderboard     []ArenaPlayerJSON            `json:"leaderboard"`
	InviteURL       string                       `json:"inviteUrl,omitempty"`
	Format          string                       `json:"format,omitempty"`
	SonnebornBerger map[string]float64           `json:"sonnebornBerger,omitempty"`
	Buchholz        map[string]int               `json:"buchholz,omitempty"`
	Crosstable      map[string]map[string]string `json:"crosstable,omitempty"`
	Forfeits        []ArenaForfeit               `json:"forfeits,omitempty"`
	AllowBerserk    bool                         `json:"allowBerserk,omitempty"`
	HasPassword     bool                         `json:"hasPassword,omitempty"`
	// HostID and the host key are deliberately absent from public state.
	HostID      string `json:"-"`
	BaseSeconds int    `json:"baseSeconds,omitempty"`
	IncSeconds  int    `json:"incSeconds,omitempty"`
}

type ArenaResponse struct {
	OK          bool             `json:"ok"`
	Error       string           `json:"error,omitempty"`
	ID          string           `json:"id,omitempty"`
	Code        string           `json:"code,omitempty"`
	HostKey     string           `json:"hostKey,omitempty"`
	PlayerToken string           `json:"playerToken,omitempty"`
	State       *ArenaStateJSON  `json:"state,omitempty"`
	Arenas      []ArenaStateJSON `json:"arenas,omitempty"`
}

type ClaimRequest struct {
	GameID       string `json:"gameId"`
	Reason       string `json:"reason"`
	ClientID     string `json:"clientId,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type ArenaSeatRequest struct {
	ArenaID      string `json:"arenaId"`
	RoomID       string `json:"roomId"`
	PlayerID     string `json:"playerId"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type ArenaSeatResponse struct {
	OK        bool   `json:"ok"`
	Error     string `json:"error,omitempty"`
	RoomID    string `json:"roomId,omitempty"`
	ClientID  string `json:"clientId,omitempty"`
	SeatToken string `json:"seatToken,omitempty"`
	Color     string `json:"color,omitempty"`
}

type ChatRequest struct {
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	Text         string `json:"text"`
	Emoji        string `json:"emoji"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type ChatBroadcast struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
	ID    string `json:"id,omitempty"`
	From  string `json:"from,omitempty"`
	Role  string `json:"role,omitempty"`
	Text  string `json:"text,omitempty"`
	Emoji string `json:"emoji,omitempty"`
	At    int64  `json:"at,omitempty"`
}

type GiftTimeRequest struct {
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type ValidateFENRequest struct {
	FEN string `json:"fen"`
}

type ValidateFENResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Variant string `json:"variant,omitempty"`
}

type StartFromFENRequest struct {
	FEN              string `json:"fen"`
	Variant          string `json:"variant"`
	Side             string `json:"side"`
	Difficulty       string `json:"difficulty"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	DelaySeconds     int    `json:"delaySeconds"`
	DelayType        string `json:"delayType"`
	IsPublic         bool   `json:"isPublic"`
	CreateRoom       bool   `json:"createRoom"`
}

type StartFromFENResponse struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error,omitempty"`
	GameID    string     `json:"gameId,omitempty"`
	RoomID    string     `json:"roomId,omitempty"`
	ClientID  string     `json:"clientId,omitempty"`
	SeatToken string     `json:"seatToken,omitempty"`
	State     *GameState `json:"state,omitempty"`
	Room      *RoomState `json:"room,omitempty"`
}

type AnalyzeRequest struct {
	PGN      string   `json:"pgn"`
	FEN      string   `json:"fen"`
	Moves    []string `json:"moves"`
	Variant  string   `json:"variant"`
	BudgetMS int      `json:"budgetMs"`
}

type AnalyzePly struct {
	Ply            int    `json:"ply"`
	Move           string `json:"move"`
	SAN            string `json:"san"`
	Color          string `json:"color"`
	FEN            string `json:"fen"`
	PrevFEN        string `json:"prevFen,omitempty"`
	Centipawns     int    `json:"centipawns"`
	Mate           int    `json:"mate"`
	BestMoveUCI    string `json:"bestMoveUci,omitempty"`
	BestMoveSAN    string `json:"bestMoveSan,omitempty"`
	BestAltUCI     string `json:"bestAltUci,omitempty"`
	BestAltSAN     string `json:"bestAltSan,omitempty"`
	Classification string `json:"classification,omitempty"`
	Loss           int    `json:"loss"`
	Phase          string `json:"phase,omitempty"`
}

// AnalysisPhaseSummary is one phase of a reviewed game. Accuracy values are
// estimates derived from a bounded-depth engine search, not objective skill.
type AnalysisPhaseSummary struct {
	Phase                 string  `json:"phase"`
	Plies                 int     `json:"plies"`
	WhiteAccuracyEstimate float64 `json:"whiteAccuracyEstimate"`
	BlackAccuracyEstimate float64 `json:"blackAccuracyEstimate"`
	Blunders              int     `json:"blunders"`
}

// AnalysisKeyMoment is a ply worth revisiting after the game.
type AnalysisKeyMoment struct {
	Ply            int    `json:"ply"`
	SAN            string `json:"san"`
	Color          string `json:"color"`
	Classification string `json:"classification"`
	Loss           int    `json:"loss"`
	Note           string `json:"note"`
}

type AnalyzeResponse struct {
	OK            bool         `json:"ok"`
	Error         string       `json:"error,omitempty"`
	Variant       string       `json:"variant,omitempty"`
	Plies         []AnalyzePly `json:"plies"`
	WhiteAccuracy float64      `json:"whiteAccuracy"`
	BlackAccuracy float64      `json:"blackAccuracy"`
	Result        string       `json:"result,omitempty"`
	ResultReason  string       `json:"resultReason,omitempty"`
	Truncated     bool         `json:"truncated,omitempty"`

	// Post-game intelligence. All accuracy figures are explicitly estimates.
	Phases             []AnalysisPhaseSummary `json:"phases,omitempty"`
	MissedWins         []AnalysisKeyMoment    `json:"missedWins,omitempty"`
	Blunders           []AnalysisKeyMoment    `json:"blunders,omitempty"`
	KeyMoments         []AnalysisKeyMoment    `json:"keyMoments,omitempty"`
	AccuracyIsEstimate bool                   `json:"accuracyIsEstimate"`
	AccuracyNote       string                 `json:"accuracyNote,omitempty"`
	ReviewMistakesURL  string                 `json:"reviewMistakesUrl,omitempty"`
}

// Mistake is one replayable inaccuracy from a game analysis. FEN is the
// position before the mistake and NextFEN is the position after it.
type Mistake struct {
	Ply            int    `json:"ply"`
	SAN            string `json:"san"`
	Color          string `json:"color"`
	FEN            string `json:"fen"`
	NextFEN        string `json:"nextFen"`
	PlayedUCI      string `json:"playedUci"`
	BestMoveUCI    string `json:"bestMoveUci,omitempty"`
	BestMoveSAN    string `json:"bestMoveSan,omitempty"`
	Classification string `json:"classification"`
	Loss           int    `json:"loss"`
}

type MistakesResponse struct {
	OK       bool      `json:"ok"`
	Error    string    `json:"error,omitempty"`
	Variant  string    `json:"variant,omitempty"`
	Mistakes []Mistake `json:"mistakes"`
}

// EndgameDrillDTO deliberately omits the solution so a drill list can be
// served publicly without revealing the answer.
type EndgameDrillDTO struct {
	ID        string              `json:"id"`
	Variant   string              `json:"variant"`
	Theme     string              `json:"theme"`
	FEN       string              `json:"fen"`
	Goal      string              `json:"goal"`
	Hint      string              `json:"hint"`
	Rating    int                 `json:"rating"`
	Tablebase *ai.TablebaseResult `json:"tablebase,omitempty"`
}

type EndgameDrillsResponse struct {
	OK     bool              `json:"ok"`
	Error  string            `json:"error,omitempty"`
	Drills []EndgameDrillDTO `json:"drills"`
}

type EndgameVerifyRequest struct {
	ID    string   `json:"id"`
	Moves []string `json:"moves"`
}

type EndgameVerifyResponse struct {
	OK       bool   `json:"ok"`
	Error    string `json:"error,omitempty"`
	Solved   bool   `json:"solved"`
	Message  string `json:"message,omitempty"`
	Solution string `json:"solution,omitempty"`
}

type AnalyzePositionRequest struct {
	FEN      string `json:"fen"`
	Variant  string `json:"variant"`
	MultiPV  int    `json:"multiPv"`
	BudgetMS int    `json:"budgetMs,omitempty"`
}

type AnalyzePositionResponse struct {
	OK        bool                `json:"ok"`
	Error     string              `json:"error,omitempty"`
	EvalCp    int                 `json:"evalCp"`
	MateIn    int                 `json:"mateIn"`
	Depth     int                 `json:"depth"`
	Lines     []ai.CandidateLine  `json:"lines"`
	Tablebase *ai.TablebaseResult `json:"tablebase,omitempty"`
	Book      *BookInfoDTO        `json:"book,omitempty"`
}

type AnalysisMoveRequest struct {
	FEN     string   `json:"fen"`
	From    string   `json:"from"`
	To      string   `json:"to"`
	Promo   string   `json:"promo"`
	SAN     string   `json:"san,omitempty"`
	Moves   []string `json:"moves,omitempty"`
	Variant string   `json:"variant,omitempty"`
}

type AnalysisMoveResponse struct {
	OK           bool         `json:"ok"`
	Error        string       `json:"error,omitempty"`
	FEN          string       `json:"fen"`
	SAN          string       `json:"san,omitempty"`
	UCI          string       `json:"uci,omitempty"`
	LegalMoves   []MoveJSON   `json:"legalMoves"`
	Variant      string       `json:"variant,omitempty"`
	Turn         string       `json:"turn"`
	Status       string       `json:"status"`
	Result       string       `json:"result"`
	ResultReason string       `json:"resultReason,omitempty"`
	InCheck      bool         `json:"inCheck"`
	EcoCode      string       `json:"ecoCode,omitempty"`
	OpeningName  string       `json:"openingName,omitempty"`
	Book         *BookInfoDTO `json:"book,omitempty"`
}

type ConfigResponse struct {
	TransportMode     string   `json:"transportMode"`
	AblyKeyConfigured bool     `json:"ablyKeyConfigured"`
	Registered        bool     `json:"registered"`
	Threads           int      `json:"threads"`
	BookSource        string   `json:"bookSource,omitempty"`
	BookEntries       int      `json:"bookEntries,omitempty"`
	OwnBook           bool     `json:"ownBook"`
	Variants          []string `json:"variants,omitempty"`
	TVEnabled         bool     `json:"tvEnabled"`
}

type APIError struct {
	OK    bool   `json:"ok"`
	Error string `json:"error,omitempty"`
}

type SuccessResponse struct {
	OK bool `json:"ok"`
}

// PublicUser never carries a password hash or email hash.
type PublicUser struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	CreatedAt string `json:"createdAt,omitempty"`
}

type AuthRequest struct {
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Email    string `json:"email,omitempty"`
	Token    string `json:"token,omitempty"`
}

type AuthResponse struct {
	OK    bool        `json:"ok"`
	Error string      `json:"error,omitempty"`
	User  *PublicUser `json:"user,omitempty"`
	Token string      `json:"token,omitempty"`
}

type MeResponse struct {
	OK            bool        `json:"ok"`
	Authenticated bool        `json:"authenticated"`
	User          *PublicUser `json:"user,omitempty"`
}

type RatingDTO struct {
	Variant    string  `json:"variant"`
	Rating     int     `json:"rating"`
	Deviation  int     `json:"deviation"`
	Volatility float64 `json:"volatility"`
}

type RatingsResponse struct {
	OK       bool        `json:"ok"`
	Error    string      `json:"error,omitempty"`
	UserID   string      `json:"userId,omitempty"`
	Username string      `json:"username,omitempty"`
	Ratings  []RatingDTO `json:"ratings"`
}

type MatchmakingRequest struct {
	ClientID    string `json:"clientId"`
	Token       string `json:"token"`
	Variant     string `json:"variant"`
	TimeControl string `json:"timeControl"`
}

type MatchDetails struct {
	PlayerID    string  `json:"playerId"`
	OpponentID  string  `json:"opponentId"`
	Variant     string  `json:"variant"`
	TimeControl string  `json:"timeControl"`
	RatingGap   float64 `json:"ratingGap"`
	WaitSeconds float64 `json:"waitSeconds"`
}

type MatchmakingResponse struct {
	OK     bool          `json:"ok"`
	Error  string        `json:"error,omitempty"`
	Queued bool          `json:"queued,omitempty"`
	Match  *MatchDetails `json:"match,omitempty"`
}

type GameResponse struct {
	OK    bool       `json:"ok"`
	Error string     `json:"error,omitempty"`
	ID    string     `json:"gameId,omitempty"`
	State *GameState `json:"state,omitempty"`
}

func colorName(c chess.Color) string {
	if c == chess.White {
		return "w"
	}
	return "b"
}

// RushStartRequest is the wire request for the authoritative Rush/Survival contract. Note that the requests
// deliberately contain no trusted score or strike fields; any client fields
// with those names are ignored by the handlers.
type RushStartRequest struct {
	Mode         string `json:"mode"`
	DurationSec  int    `json:"durationSec"`
	ClientID     string `json:"clientId,omitempty"`
	SessionToken string `json:"sessionToken,omitempty"`
}

type RushEventRequest struct {
	SessionID    string `json:"sessionId"`
	SessionToken string `json:"sessionToken,omitempty"`
	EventID      string `json:"eventId"`
	PuzzleID     string `json:"puzzleId"`
	Outcome      string `json:"outcome"`
	FEN          string `json:"fen,omitempty"`
	From         string `json:"from,omitempty"`
	To           string `json:"to,omitempty"`
	Promo        string `json:"promo,omitempty"`
	// Untrusted fields retained for backwards compatibility with clients
	// that still send them; they are never read by the server.
	ClientScore   int   `json:"score,omitempty"`
	ClientStrikes int   `json:"strikes,omitempty"`
	ClientTime    int64 `json:"timestamp,omitempty"`
}

type RushFinishRequest struct {
	SessionID     string `json:"sessionId"`
	SessionToken  string `json:"sessionToken,omitempty"`
	ClientScore   int    `json:"score,omitempty"`
	ClientStrikes int    `json:"strikes,omitempty"`
	ClientTime    int64  `json:"timestamp,omitempty"`
}

type RushResponse struct {
	OK           bool                 `json:"ok"`
	Error        string               `json:"error,omitempty"`
	SessionID    string               `json:"sessionId,omitempty"`
	Mode         string               `json:"mode,omitempty"`
	DurationSec  int                  `json:"durationSec,omitempty"`
	StartedAt    string               `json:"startedAt,omitempty"`
	EndedAt      string               `json:"endedAt,omitempty"`
	Status       string               `json:"status,omitempty"`
	Score        int                  `json:"score"`
	Strikes      int                  `json:"strikes"`
	Best         int                  `json:"best,omitempty"`
	RemainingSec int                  `json:"remainingSec,omitempty"`
	Session      *storage.RushSession `json:"session,omitempty"`
}
