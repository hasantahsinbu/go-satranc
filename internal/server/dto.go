package server

import (
	"encoding/json"

	"go-satranc/internal/chess"
)

type NewGameRequest struct {
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	Side             string `json:"side"`
	Difficulty       string `json:"difficulty"`
	FEN              string `json:"fen"`
}

type MoveRequest struct {
	GameID string `json:"gameId"`
	From   string `json:"from"`
	To     string `json:"to"`
	Promo  string `json:"promo"`
}

type RematchRequest struct {
	GameID           string `json:"gameId"`
	TimeControl      string `json:"timeControl"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	Side             string `json:"side"`
	Difficulty       string `json:"difficulty"`
	FEN              string `json:"fen"`
}

type MoveJSON struct {
	From string `json:"from"`
	To   string `json:"to"`
	SAN  string `json:"san"`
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
	Centipawns int       `json:"centipawns"` // White's perspective, positive favours White
	Mate       int       `json:"mate"`       // >0 White mates in N, <0 Black mates in N, 0 none
	Depth      int       `json:"depth"`      // search depth, 0 when only a static score is available
	Pending    bool      `json:"pending"`    // a deeper search is still running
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
	FEN          string         `json:"fen"`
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
	PlayerColor  string         `json:"playerColor"`
	InCheck      bool           `json:"inCheck"`
	LegalMoves   []MoveJSON     `json:"legalMoves"`
}

type RoomRequest struct {
	RoomID           string          `json:"roomId"`
	ClientID         string          `json:"clientId"`
	Side             string          `json:"side"`
	TimeControl      string          `json:"timeControl"`
	BaseSeconds      int             `json:"baseSeconds"`
	IncrementSeconds int             `json:"incrementSeconds"`
	IsPublic         bool            `json:"isPublic"`
	From             string          `json:"from"`
	To               string          `json:"to"`
	Promo            string          `json:"promo"`
	Action           string          `json:"action"`
	Type             string          `json:"type"`
	Data             json.RawMessage `json:"data"`
}

type RoomResponse struct {
	OK        bool       `json:"ok"`
	Error     string     `json:"error,omitempty"`
	RoomID    string     `json:"roomId,omitempty"`
	ClientID  string     `json:"clientId,omitempty"`
	SeatToken string     `json:"seatToken,omitempty"`
	InviteURL string     `json:"inviteUrl,omitempty"`
	MoveCount int        `json:"moveCount,omitempty"`
	State     *RoomState `json:"state,omitempty"`
}

type LobbyRoom struct {
	ID               string `json:"id"`
	BaseSeconds      int    `json:"baseSeconds"`
	IncrementSeconds int    `json:"incrementSeconds"`
	Status           string `json:"status"`
	MoveCount        int    `json:"moveCount"`
	SpectatorCount   int    `json:"spectatorCount"`
}

type LobbyResponse struct {
	OK    bool        `json:"ok"`
	Rooms []LobbyRoom `json:"rooms"`
}

type SpectateResponse struct {
	OK          bool       `json:"ok"`
	RoomID      string     `json:"roomId"`
	SpectatorID string     `json:"spectatorId"`
	State       *RoomState `json:"state,omitempty"`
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

type ConfigResponse struct {
	TransportMode     string `json:"transportMode"`
	AblyKeyConfigured bool   `json:"ablyKeyConfigured"`
}

type APIError struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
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
