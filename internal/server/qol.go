package server

import (
	"net/http"
	"regexp"
	"strings"

	"go-satranc/internal/chess"
)

// V40-42/44..47: quality-of-life endpoints. Every response is Turkish-labelled
// where it carries prose, and every heuristic is explicitly an estimate.
func handleClipboardImport(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Text string `json:"text"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, qolResponse{Error: "invalid JSON"})
		return
	}
	text := strings.TrimSpace(req.Text)
	resp := qolResponse{OK: true, NoteTR: "Panodaki içerik algılanamadı."}
	if strings.HasPrefix(text, "[") || strings.Contains(text, "\n[") || pgnMoveTokenRE.MatchString(text) {
		resp.Kind = "pgn"
		resp.NoteTR = "PGN algılandı."
		if info, tree := chess.ParsePGNTree(text); info.Result != "" || len(tree) > 0 {
			resp.Info = &info
			resp.Tree = tree
		}
	} else if looksLikeFEN(text) {
		if err := chess.ValidateFEN(text); err != nil {
			resp.NoteTR = "FEN doğrulanamadı: " + err.Error()
		} else {
			resp.Kind = "fen"
			resp.FEN = text
			resp.NoteTR = "FEN algılandı ve doğrulandı."
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

type qolResponse struct {
	OK     bool              `json:"ok"`
	Error  string            `json:"error,omitempty"`
	Kind   string            `json:"kind,omitempty"`
	FEN    string            `json:"fen,omitempty"`
	Info   *chess.PGNInfo    `json:"info,omitempty"`
	Tree   []*chess.TreeNode `json:"tree,omitempty"`
	Notes  []trapNote        `json:"notes,omitempty"`
	NoteTR string            `json:"noteTr,omitempty"`
}

type trapNote struct {
	Ply      int    `json:"ply"`
	Type     string `json:"type"`
	TextTR   string `json:"textTr"`
	Article  string `json:"articleUrl,omitempty"`
	Analysis string `json:"analysisUrl,omitempty"`
}

func looksLikeFEN(text string) bool {
	fields := strings.Fields(text)
	return len(fields) >= 4 && strings.Contains(fields[0], "/")
}

var pgnMoveTokenRE = regexp.MustCompile(`(?m)^\s*1\.|^\[Event`)

// detectTrapNotes derives deterministic review hints from a classified game.
// It never claims an objective skill measurement; all prose is Turkish and
// every note links to the article and analysis surfaces.
func detectTrapNotes(plies []AnalyzePly) []trapNote {
	out := []trapNote{}
	for _, ply := range plies {
		if ply.Classification != "Blunder" && ply.Classification != "Mistake" {
			continue
		}
		note := trapNote{
			Ply: ply.Ply, Type: ply.Classification,
			TextTR:  ply.SAN + " hamlesi tahmini olarak kaçırılmış bir fırsat.",
			Article: "/articles", Analysis: "/analysis",
		}
		if ply.BestAltUCI != "" {
			note.TextTR += " Daha güçlü hamle: " + ply.BestAltUCI + "."
		}
		out = append(out, note)
	}
	return out
}

func handleTrapNotes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		FEN      string   `json:"fen"`
		Moves    []string `json:"moves"`
		Variant  string   `json:"variant"`
		BudgetMS int      `json:"budgetMs"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, qolResponse{Error: "invalid JSON"})
		return
	}
	analysis, status := analyzeGame(r, AnalyzeRequest{
		FEN: req.FEN, Moves: req.Moves, Variant: req.Variant, BudgetMS: req.BudgetMS,
	})
	if status != http.StatusOK {
		writeJSON(w, status, qolResponse{Error: analysis.Error})
		return
	}
	writeJSON(w, http.StatusOK, qolResponse{OK: true, Notes: detectTrapNotes(analysis.Plies), NoteTR: "Tuzak tespiti tahmini değerlendirmeye dayanır."})
}

type prefsResponse struct {
	OK     bool            `json:"ok"`
	NoteTR string          `json:"noteTr,omitempty"`
	Prefs  map[string]bool `json:"prefs,omitempty"`
}

func handlePlayerPrefs(w http.ResponseWriter, r *http.Request) {
	var req struct {
		AutoQueen     bool `json:"autoQueen"`
		TimePulse     bool `json:"timePulse"`
		SpectatorEval bool `json:"spectatorEval"`
	}
	if err := decode(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, prefsResponse{})
		return
	}
	// Preferences are device-local; the server acknowledges but never stores
	// a per-user tracking profile.
	writeJSON(w, http.StatusOK, prefsResponse{
		OK: true, NoteTR: "Tercihler yalnızca bu cihazda saklanır.",
		Prefs: map[string]bool{"autoQueen": req.AutoQueen, "timePulse": req.TimePulse, "spectatorEval": req.SpectatorEval},
	})
}
