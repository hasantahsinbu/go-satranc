package server

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
	"go-satranc/internal/storage"
)

// V30-26: versioned HMAC-signed expiring challenge links. The link carries
// only public game preferences. It never carries a session token, seat token,
// password or private room id, so sharing it cannot grant access to an
// existing private room or to another user's identity.
const challengeVersion = 1

var (
	ErrChallengeVersion   = errors.New("unsupported challenge version")
	ErrChallengeSignature = errors.New("challenge signature mismatch")
	ErrChallengeExpired   = errors.New("challenge expired")
	ErrChallengeReplay    = errors.New("challenge already used")
	ErrChallengeFields    = errors.New("challenge contains forbidden fields")
)

var challengeKey = func() []byte {
	key := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, key); err != nil {
		// A known fallback HMAC key would make every challenge link
		// forgeable; refuse to start instead (MINIPRO-8).
		panic("server: crypto/rand failure for challenge key: " + err.Error())
	}
	return key
}()

type ChallengePayload struct {
	Version      int    `json:"v"`
	Variant      string `json:"variant"`
	TimeControl  string `json:"timeControl"`
	BaseSeconds  int    `json:"baseSeconds,omitempty"`
	IncrementSec int    `json:"incrementSeconds,omitempty"`
	Color        string `json:"color,omitempty"`
	ExpiresAt    int64  `json:"exp"`
	Nonce        string `json:"nonce"`
}

// ChallengeEncode signs a payload with the process key. A deployment that
// needs links to survive restarts can derive challengeKey from its own secret;
// no secret is ever placed in the URL.
func ChallengeEncode(p ChallengePayload, key []byte) (string, error) {
	if p.Version == 0 {
		p.Version = challengeVersion
	}
	if p.Version != challengeVersion {
		return "", ErrChallengeVersion
	}
	if p.ExpiresAt == 0 {
		p.ExpiresAt = time.Now().Add(24 * time.Hour).Unix()
	}
	if p.Nonce == "" {
		buf := make([]byte, 8)
		if _, err := rand.Read(buf); err != nil {
			return "", err
		}
		p.Nonce = hex.EncodeToString(buf)
	}
	data, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	return base64.RawURLEncoding.EncodeToString(data) + "." + hex.EncodeToString(mac.Sum(nil)), nil
}

var (
	challengeReplayMu sync.Mutex
	challengeUsed     = make(map[string]time.Time)
)

// decodeChallengePayload verifies version, HMAC, fields and expiry without
// consuming the challenge. Replay marking is a separate atomic boundary.
func decodeChallengePayload(code string, key []byte, now time.Time) (ChallengePayload, error) {
	var out ChallengePayload
	parts := strings.Split(code, ".")
	if len(parts) != 2 || len(code) > 4096 {
		return out, ErrChallengeFields
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || len(data) == 0 {
		return out, ErrChallengeFields
	}
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(data)
	if !hmac.Equal([]byte(parts[1]), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		return out, ErrChallengeSignature
	}
	var raw map[string]json.RawMessage
	if json.Unmarshal(data, &raw) != nil {
		return out, ErrChallengeFields
	}
	for _, forbidden := range []string{"token", "seatToken", "sessionToken", "password", "roomId", "clientId"} {
		if _, ok := raw[forbidden]; ok {
			return out, ErrChallengeFields
		}
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return out, ErrChallengeFields
	}
	if out.Version != challengeVersion {
		return out, ErrChallengeVersion
	}
	if now.Unix() > out.ExpiresAt {
		return out, ErrChallengeExpired
	}
	return out, nil
}

func markChallengeMemory(code string, expiresAt time.Time, now time.Time) error {
	challengeReplayMu.Lock()
	defer challengeReplayMu.Unlock()
	for used, expiry := range challengeUsed {
		if !now.Before(expiry) {
			delete(challengeUsed, used)
		}
	}
	if _, used := challengeUsed[code]; used {
		return ErrChallengeReplay
	}
	if len(challengeUsed) >= 1024 {
		// Evict only the earliest-expiring entry; never reset all replay state.
		oldestCode, oldest := "", time.Time{}
		for used, expiry := range challengeUsed {
			if oldest.IsZero() || expiry.Before(oldest) {
				oldestCode, oldest = used, expiry
			}
		}
		if oldestCode != "" {
			delete(challengeUsed, oldestCode)
		}
	}
	challengeUsed[code] = expiresAt
	return nil
}

// ChallengeDecode verifies a challenge and consumes it through the bounded
// in-memory replay cache used by standalone callers and tests.
func ChallengeDecode(code string, key []byte, now time.Time) (ChallengePayload, error) {
	out, err := decodeChallengePayload(code, key, now)
	if err != nil {
		return out, err
	}
	if err := markChallengeMemory(code, time.Unix(out.ExpiresAt, 0), now); err != nil {
		return out, err
	}
	return out, nil
}

// ChallengeDecodeWithStore consumes a challenge through durable replay state
// when available, preserving single-use semantics across process restarts.
func ChallengeDecodeWithStore(code string, key []byte, now time.Time, store storage.Store) (ChallengePayload, error) {
	out, err := decodeChallengePayload(code, key, now)
	if err != nil {
		return out, err
	}
	if replay, ok := store.(interface {
		MarkChallengeUsed(code string, expiresAt, now time.Time) (bool, error)
	}); ok {
		used, err := replay.MarkChallengeUsed(code, time.Unix(out.ExpiresAt, 0), now)
		if err != nil {
			return out, err
		}
		if used {
			return out, ErrChallengeReplay
		}
		return out, nil
	}
	if err := markChallengeMemory(code, time.Unix(out.ExpiresAt, 0), now); err != nil {
		return out, err
	}
	return out, nil
}

type challengeRequest struct {
	Code         string `json:"code"`
	RoomID       string `json:"roomId"`
	ClientID     string `json:"clientId"`
	SessionToken string `json:"sessionToken"`
	Type         string `json:"type"`
	Variant      string `json:"variant"`
	TimeControl  string `json:"timeControl"`
	Color        string `json:"color,omitempty"`
	DurationMin  int    `json:"durationMinutes,omitempty"`
}

type challengeResponse struct {
	OK          bool   `json:"ok"`
	Error       string `json:"error,omitempty"`
	Code        string `json:"code,omitempty"`
	RoomID      string `json:"roomId,omitempty"`
	ClientID    string `json:"clientId,omitempty"`
	SeatToken   string `json:"seatToken,omitempty"`
	Variant     string `json:"variant,omitempty"`
	TimeControl string `json:"timeControl,omitempty"`
	Color       string `json:"color,omitempty"`
	ExpiresAt   string `json:"expiresAt,omitempty"`
}

func handleChallengeCreate(w http.ResponseWriter, r *http.Request) {
	var req challengeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, challengeResponse{Error: "invalid JSON"})
		return
	}
	if req.Type == "state" {
		writeJSON(w, http.StatusBadRequest, challengeResponse{Error: "invalid challenge type"})
		return
	}
	variant := chessVariantOrStandard(req.Variant)
	base, inc := presetSecondsOrDefaults(req.TimeControl)
	payload := ChallengePayload{
		Version: challengeVersion, Variant: variant, TimeControl: req.TimeControl,
		BaseSeconds: base, IncrementSec: inc, Color: req.Color,
		ExpiresAt: time.Now().Add(24 * time.Hour).Unix(),
	}
	code, err := ChallengeEncode(payload, challengeKey)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, challengeResponse{Error: err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, challengeResponse{
		OK: true, Code: code, Variant: variant, TimeControl: req.TimeControl,
		Color: req.Color, ExpiresAt: time.Unix(payload.ExpiresAt, 0).UTC().Format(time.RFC3339),
	})
}

func presetSecondsOrDefaults(name string) (int, int) {
	if base, inc, ok := presetSeconds(name); ok {
		return base, inc
	}
	return 600, 0
}

func chessVariantOrStandard(v string) string {
	variant := chess.NormalizeVariant(v)
	if variant == "" {
		return "standard"
	}
	return variant
}

// handleChallengeAccept binds a signed link to the authenticated room/seat
// flow. A link alone never grants host rights or private-room access.
func handleChallengeAccept(w http.ResponseWriter, r *http.Request, mgr *Manager) {
	var req challengeRequest
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, challengeResponse{Error: "invalid JSON"})
		return
	}
	if req.Type == "state" {
		writeJSON(w, http.StatusBadRequest, challengeResponse{Error: "invalid challenge type"})
		return
	}
	payload, err := ChallengeDecodeWithStore(req.Code, challengeKey, time.Now(), mgr.Store())
	if err != nil {
		writeJSON(w, http.StatusForbidden, challengeResponse{Error: err.Error()})
		return
	}
	room, ok := mgr.Rooms().Get(req.RoomID)
	if !ok {
		writeJSON(w, http.StatusNotFound, challengeResponse{Error: "room not found"})
		return
	}
	// The signed preferences must match the room the caller is joining.
	if chessVariantOrStandard(payload.Variant) != chessVariantOrStandard(room.Settings.Variant) {
		writeJSON(w, http.StatusForbidden, challengeResponse{Error: fmt.Sprintf("wrong-room challenge: variant mismatch")})
		return
	}
	token := req.SessionToken
	if token == "" {
		if cookie, err := r.Cookie(sessionCookieName); err == nil {
			token = cookie.Value
		}
	}
	authenticated := IdentityFromToken(mgr.Sessions(), token) != ""
	seatCredential := requireRoomCredential(mgr, req.RoomID, req.ClientID, req.ClientID) == nil
	if !room.IsPublic {
		// A signed link is public by design. It must never open a private
		// room: only a server-issued seat credential already belongs there.
		if !seatCredential {
			writeJSON(w, http.StatusForbidden, challengeResponse{Error: "private room"})
			return
		}
	} else if !authenticated && !seatCredential {
		writeJSON(w, http.StatusForbidden, challengeResponse{Error: "Bu işlem için giriş yapılmalı"})
		return
	}
	seat, err := mgr.Rooms().Join(req.RoomID, req.ClientID)
	if err != nil {
		roomError(w, err)
		return
	}
	st, _ := mgr.Rooms().Snapshot(req.RoomID, seat.ID)
	_ = st
	Audit(seat.ID, "challenge.accepted", map[string]any{"roomId": req.RoomID, "variant": payload.Variant})
	writeJSON(w, http.StatusOK, challengeResponse{
		OK: true, RoomID: req.RoomID, ClientID: seat.ID, SeatToken: seat.Token,
		Variant: payload.Variant, TimeControl: payload.TimeControl, Color: payload.Color,
	})
}
