package server

import (
	"math"
	"net/http"
	"strings"

	"go-satranc/internal/ai"
	"go-satranc/internal/chess"
)

type OpeningRates struct {
	White float64 `json:"white"`
	Draw  float64 `json:"draw"`
	Black float64 `json:"black"`
}

type OpeningLookupContinuation struct {
	UCI       string       `json:"uci"`
	SAN       string       `json:"san"`
	SourceKey string       `json:"sourceKey"`
	Games     int          `json:"games"`
	White     int          `json:"white"`
	Draw      int          `json:"draw"`
	Black     int          `json:"black"`
	Rates     OpeningRates `json:"rates"`
	ECOCode   string       `json:"ecoCode,omitempty"`
	Name      string       `json:"name,omitempty"`
}

type OpeningsLookupResponse struct {
	OK            bool                        `json:"ok"`
	Status        string                      `json:"status,omitempty"`
	Error         string                      `json:"error,omitempty"`
	FEN           string                      `json:"fen,omitempty"`
	SourceKey     string                      `json:"sourceKey,omitempty"`
	Found         bool                        `json:"found"`
	ECOCode       string                      `json:"ecoCode,omitempty"`
	Name          string                      `json:"name,omitempty"`
	Variation     string                      `json:"variation,omitempty"`
	Games         int                         `json:"games"`
	White         int                         `json:"white"`
	Draw          int                         `json:"draw"`
	Black         int                         `json:"black"`
	Rates         OpeningRates                `json:"rates"`
	Continuations []OpeningLookupContinuation `json:"continuations"`
	Book          *BookInfoDTO                `json:"book,omitempty"`
}

func openingRates(games, white, draw, black int) OpeningRates {
	if games <= 0 {
		return OpeningRates{}
	}
	round := func(value int) float64 { return math.Round(float64(value)*10000/float64(games)) / 100 }
	return OpeningRates{White: round(white), Draw: round(draw), Black: round(black)}
}

// handleOpeningsLookup serves only the immutable go:embed reference corpus.
// It intentionally has no Manager/store parameter, so no private game or user
// record can influence or leak through this public endpoint.
func handleOpeningsLookup(w http.ResponseWriter, r *http.Request) {
	fen := strings.TrimSpace(r.URL.Query().Get("fen"))
	if fen == "" {
		pos := chess.NewGame()
		fen = pos.FEN()
	}
	if len(fen) > 256 {
		writeJSON(w, http.StatusBadRequest, OpeningsLookupResponse{Status: "invalid_position", Error: "FEN is too long"})
		return
	}
	if err := chess.ValidateFEN(fen); err != nil {
		writeJSON(w, http.StatusBadRequest, OpeningsLookupResponse{Status: "invalid_position", Error: "invalid FEN"})
		return
	}
	pos, err := chess.FromFEN(fen)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, OpeningsLookupResponse{Status: "invalid_position", Error: "invalid FEN"})
		return
	}
	if pos.Variant != "" && pos.Variant != string(chess.VariantStandard) {
		writeJSON(w, http.StatusUnprocessableEntity, OpeningsLookupResponse{
			Status: "unsupported_variant", Error: "ECO reference supports standard chess only",
			Book: &BookInfoDTO{Source: "none", Found: false, Reason: "polyglot book supports standard chess only"},
		})
		return
	}
	ref := ai.OpeningLookup(fen)
	response := OpeningsLookupResponse{
		OK: true, Status: "ok", FEN: fen, SourceKey: ref.SourceKey, Found: ref.Found,
		ECOCode: ref.Opening.Code, Name: ref.Opening.Name, Variation: ref.Opening.Name,
		Continuations: make([]OpeningLookupContinuation, 0, len(ref.Moves)),
	}
	if ref.Found {
		response.Games, response.White, response.Draw, response.Black = ref.Entry.Games, ref.Entry.White, ref.Entry.Draw, ref.Entry.Black
		response.Rates = openingRates(response.Games, response.White, response.Draw, response.Black)
	}
	for _, move := range ref.Moves {
		response.Continuations = append(response.Continuations, OpeningLookupContinuation{
			UCI: move.UCI, SAN: move.SAN, SourceKey: move.SourceKey, Games: move.Games,
			White: move.White, Draw: move.Draw, Black: move.Black,
			Rates: openingRates(move.Games, move.White, move.Draw, move.Black), ECOCode: move.Code, Name: move.Name,
		})
	}
	response.Book = bookInfoFor(&pos)
	writeJSON(w, http.StatusOK, response)
}
