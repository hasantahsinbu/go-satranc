// Package coach builds a deterministic, rules-only Turkish match report. It
// never calls an LLM, network service or unbounded search: every sentence is
// traceable to a feature extracted from the position stream.
package coach

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
)

const Version = "tr-1"

// Feature is one observable, traceable fact.
type Feature struct {
	Ply      int    `json:"ply"`
	Kind     string `json:"kind"`
	Side     string `json:"side"`
	Square   string `json:"square,omitempty"`
	Value    int    `json:"value,omitempty"`
	Text     string `json:"text"`
	Evidence string `json:"evidence,omitempty"`
}

// MoveNote is one classified move with Turkish commentary.
type MoveNote struct {
	Ply            int       `json:"ply"`
	SAN            string    `json:"san"`
	Color          string    `json:"color"`
	Classification string    `json:"classification"`
	LossCp         int       `json:"lossCp"`
	BeforeCp       int       `json:"beforeCp"`
	AfterCp        int       `json:"afterCp"`
	BestMove       string    `json:"bestMove,omitempty"`
	FEN            string    `json:"fen,omitempty"`
	Text           string    `json:"text"`
	Features       []Feature `json:"features,omitempty"`
}

// Report is the public, byte-deterministic coach response.
type Report struct {
	Version       string     `json:"version"`
	GameID        string     `json:"gameId,omitempty"`
	White         string     `json:"white"`
	Black         string     `json:"black"`
	WhiteElo      int        `json:"whiteElo"`
	BlackElo      int        `json:"blackElo"`
	Result        string     `json:"result"`
	Variant       string     `json:"variant"`
	OpeningECO    string     `json:"openingEco"`
	OpeningName   string     `json:"openingName"`
	WhiteAccuracy float64    `json:"whiteAccuracy"`
	BlackAccuracy float64    `json:"blackAccuracy"`
	Summary       []string   `json:"summary"`
	Features      []Feature  `json:"features"`
	KeyMoments    []MoveNote `json:"keyMoments"`
	Truncated     bool       `json:"truncated"`
	ContentHash   string     `json:"contentHash"`
	GeneratedAt   time.Time  `json:"generatedAt"`
}

// Request is the bounded input to a report. Positions and SANs are supplied by
// the server after authorization; PGN parsing also uses this form.
type Request struct {
	GameID   string
	White    string
	Black    string
	WhiteElo int
	BlackElo int
	Result   string
	Variant  string
	ECO      string
	Opening  string
	StartFEN string
	Moves    []chess.Move
	SANs     []string
	Locales  []string
}

const MaxPlies = 400

// Build computes a report. The same Request (and coach version) produces the
// same ContentHash and identical JSON apart from GeneratedAt.
func Build(req Request) Report {
	rep := Report{Version: Version, GameID: req.GameID, White: req.White, Black: req.Black,
		WhiteElo: req.WhiteElo, BlackElo: req.BlackElo, Result: req.Result, Variant: req.Variant,
		OpeningECO: req.ECO, OpeningName: req.Opening, Summary: []string{}, Features: []Feature{},
		KeyMoments: []MoveNote{}}
	pos := startPosition(req.StartFEN)
	if len(req.Moves) > MaxPlies {
		req.Moves = req.Moves[:MaxPlies]
		rep.Truncated = true
	}
	if len(req.SANs) > len(req.Moves) {
		req.SANs = req.SANs[:len(req.Moves)]
	}
	hash := sha256.New()
	_, _ = hash.Write([]byte(req.StartFEN))
	whitePenalty, blackPenalty, whiteMoves, blackMoves := 0, 0, 0, 0
	var plyFeatures []Feature
	for i, mv := range req.Moves {
		ply := i + 1
		color := pos.STM
		before := staticEval(&pos)
		legal := chess.GenerateLegalMoves(&pos)
		chosen := findMove(legal, mv)
		if chosen.From == 0 && chosen.To == 0 && chosen.Promo == 0 {
			// Corrupt move stream: stop rather than invent analysis.
			rep.Truncated = true
			break
		}
		san := ""
		if i < len(req.SANs) {
			san = req.SANs[i]
		} else {
			san = chess.MoveToSAN(&pos, chosen)
		}
		_, _ = hash.Write([]byte(san))
		afterPos := pos.Clone()
		chess.MakeMove(&afterPos, chosen)
		plyFeatures = extractFeatures(ply, color, &afterPos)
		rep.Features = append(rep.Features, plyFeatures...)
		after := staticEval(&afterPos)
		loss := 0
		if color == chess.White {
			loss = before - after
			if loss < 0 {
				loss = 0
			}
			if loss > 0 {
				whitePenalty += loss
			}
			whiteMoves++
		} else {
			loss = after - before
			if loss < 0 {
				loss = 0
			}
			if loss > 0 {
				blackPenalty += loss
			}
			blackMoves++
		}
		class := classify(loss)
		if class == "inaccuracy" || class == "mistake" || class == "blunder" {
			note := MoveNote{Ply: ply, SAN: san, Color: sideName(color), Classification: class,
				LossCp: loss, BeforeCp: signedEval(before, color), AfterCp: signedEval(after, color),
				FEN: afterPos.FEN(), Text: classifyText(ply, san, class, loss)}
			if len(plyFeatures) > 0 {
				note.Features = pickFeatures(plyFeatures, 2)
			}
			rep.KeyMoments = append(rep.KeyMoments, note)
		}
		pos = afterPos
	}
	rep.WhiteAccuracy = accuracy(whitePenalty, whiteMoves)
	rep.BlackAccuracy = accuracy(blackPenalty, blackMoves)
	rep.Summary = summary(req, whitePenalty, blackPenalty, len(rep.KeyMoments))
	if len(rep.Features) == 0 {
		rep.Summary = append(rep.Summary, "Konumda raporlanacak belirgin bir yapısal özellik yok.")
	}
	rep.ContentHash = hex.EncodeToString(hash.Sum(nil))[:16]
	return rep
}

func startPosition(fen string) chess.Position {
	if strings.TrimSpace(fen) != "" {
		if p, err := chess.FromFEN(fen); err == nil {
			return p
		}
	}
	return chess.NewGame()
}

func findMove(legal []chess.Move, want chess.Move) chess.Move {
	for _, m := range legal {
		if m.From == want.From && m.To == want.To && m.Promo == want.Promo &&
			m.Flags.Has(chess.FlagDrop) == want.Flags.Has(chess.FlagDrop) {
			return m
		}
	}
	return chess.Move{}
}

func sideName(c chess.Color) string {
	if c == chess.White {
		return "white"
	}
	return "black"
}

func accuracy(penalty, moves int) float64 {
	if moves == 0 {
		return 0
	}
	value := 100 - float64(penalty)/float64(moves)*0.35
	if value < 0 {
		value = 0
	}
	if value > 100 {
		value = 100
	}
	return float64(int(value*10+0.5)) / 10
}

func classify(loss int) string {
	switch {
	case loss >= 250:
		return "blunder"
	case loss >= 100:
		return "mistake"
	case loss >= 40:
		return "inaccuracy"
	case loss <= 5:
		return "best"
	default:
		return "good"
	}
}

func classifyText(ply int, san, class string, loss int) string {
	label := map[string]string{"inaccuracy": "bir yanlışlık", "mistake": "bir hata", "blunder": "büyük bir hata"}[class]
	return fmt.Sprintf("%d. hamlede %s %s; konum yaklaşık %d santipiyon zayıfladı.", ply, san, label, loss)
}

func signedEval(e int, side chess.Color) int {
	if side == chess.Black {
		return -e
	}
	return e
}

func summary(req Request, wp, bp, moments int) []string {
	out := []string{}
	variant := chess.NormalizeVariant(req.Variant)
	if variant != "" && variant != string(chess.VariantStandard) {
		out = append(out, fmt.Sprintf("Varyant: %s; değerlendirme yalnızca bu konum akışındaki yapısal ipuçlarını kullanır.", variant))
	}
	if req.White != "" || req.Black != "" {
		out = append(out, fmt.Sprintf("%s - %s, sonuç %s.", fallback(req.White, "Beyaz"), fallback(req.Black, "Siyah"), fallback(req.Result, "*")))
	}
	if moments == 0 {
		out = append(out, "Oyun boyunca büyük bir taktik hata kaydedilmedi.")
	} else {
		out = append(out, fmt.Sprintf("%d kritik an işaretlendi; bunlar hamle kaybı ve yapısal özelliklerle açıklanıyor.", moments))
	}
	if wp > bp {
		out = append(out, "Beyazın konum kaybı siyahtan daha yüksek.")
	} else if bp > wp {
		out = append(out, "Siyahın konum kaybı beyazdan daha yüksek.")
	} else {
		out = append(out, "İki tarafın konum kaybı dengeli.")
	}
	return out
}

func fallback(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}

func pickFeatures(features []Feature, n int) []Feature {
	if len(features) <= n {
		return append([]Feature(nil), features...)
	}
	out := append([]Feature(nil), features...)
	sort.SliceStable(out, func(i, j int) bool { return featurePriority(out[i].Kind) > featurePriority(out[j].Kind) })
	return out[:n]
}

func featurePriority(kind string) int {
	switch kind {
	case "outpost":
		return 9
	case "passedPawn":
		return 8
	case "kingSafety":
		return 7
	case "openFile":
		return 6
	case "weakColor":
		return 5
	case "trapped":
		return 4
	case "development":
		return 3
	default:
		return 1
	}
}

// ExtractFeatures is exported for focused tests.
func ExtractFeatures(ply int, side chess.Color, p *chess.Position) []Feature {
	return extractFeatures(ply, side, p)
}

func extractFeatures(ply int, side chess.Color, p *chess.Position) []Feature {
	out := []Feature{}
	filesPawns := [2][8]int{}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if chess.PieceType(pc) != chess.Pawn || pc == 0 {
			continue
		}
		ci := 0
		if pc < 0 {
			ci = 1
		}
		filesPawns[ci][int(sq)&7]++
	}
	// Open and half-open files with heavy pieces.
	for file := 0; file < 8; file++ {
		whitePawn, blackPawn := filesPawns[0][file] > 0, filesPawns[1][file] > 0
		if whitePawn || blackPawn {
			continue
		}
		for sq := chess.Square(0); sq < 128; sq++ {
			if sq&0x88 != 0 || int(sq)&7 != file {
				continue
			}
			pc := p.Board[sq]
			t := chess.PieceType(pc)
			if pc == 0 || (t != chess.Rook && t != chess.Queen) {
				continue
			}
			col := "white"
			if pc < 0 {
				col = "black"
			}
			out = append(out, Feature{Ply: ply, Kind: "openFile", Side: col, Square: chess.SquareName(sq), Value: 1,
				Text:     fmt.Sprintf("%s karesindeki %s açık dosyada; hiçbir piyon bu dosyayı kapatmıyor.", chess.SquareName(sq), pieceNameTR(t)),
				Evidence: "file=" + string(rune('a'+file))})
			break
		}
	}
	// Passed pawns, doubled/isolated.
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if chess.PieceType(pc) != chess.Pawn || pc == 0 {
			continue
		}
		col := chess.White
		if pc < 0 {
			col = chess.Black
		}
		file, rank := int(sq)&7, int(sq)>>4
		ci := 0
		if col == chess.Black {
			ci = 1
		}
		if filesPawns[ci][file] > 1 {
			out = append(out, Feature{Ply: ply, Kind: "doubledPawn", Side: sideName(col), Square: chess.SquareName(sq),
				Text: fmt.Sprintf("%s sütununda ikili piyon var.", string(rune('a'+file)))})
		}
		isolated := true
		for f := file - 1; f <= file+1; f += 2 {
			if f >= 0 && f < 8 && filesPawns[ci][f] > 0 {
				isolated = false
			}
		}
		if isolated {
			out = append(out, Feature{Ply: ply, Kind: "isolatedPawn", Side: sideName(col), Square: chess.SquareName(sq),
				Text: fmt.Sprintf("%s piyonu izole; komşu sütunlarda koruyucu piyon yok.", chess.SquareName(sq))})
		}
		passed := true
		dir := 1
		if col == chess.Black {
			dir = -1
		}
		for f := file - 1; f <= file+1 && passed; f++ {
			if f < 0 || f >= 8 {
				continue
			}
			for r := rank + dir; r >= 0 && r < 8; r += dir {
				if p.Board[chess.Square(r*16+f)] == -pc {
					passed = false
					break
				}
			}
		}
		if passed {
			out = append(out, Feature{Ply: ply, Kind: "passedPawn", Side: sideName(col), Square: chess.SquareName(sq),
				Text: fmt.Sprintf("%s karesindeki piyon geçer; önünde durdurucu rakip piyon yok.", chess.SquareName(sq))})
		}
	}
	// Outposts and trapped pieces via mobility.
	legal := chess.GenerateLegalMoves(p)
	mobility := map[chess.Square]int{}
	for _, m := range legal {
		if !m.Flags.Has(chess.FlagDrop) {
			mobility[m.From]++
		}
	}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		t := chess.PieceType(pc)
		if pc == 0 || (t != chess.Knight && t != chess.Bishop) {
			continue
		}
		col := chess.White
		if pc < 0 {
			col = chess.Black
		}
		rank := int(sq) >> 4
		if col == chess.Black {
			rank = 7 - rank
		}
		if rank >= 3 && rank <= 5 {
			out = append(out, Feature{Ply: ply, Kind: "outpost", Side: sideName(col), Square: chess.SquareName(sq),
				Text: fmt.Sprintf("%d. hamlede %s karesindeki %s ileri karakolda; merkez kontrolünü artırıyor.", ply, chess.SquareName(sq), pieceNameTR(t))})
		}
		if mobility[sq] <= 1 {
			out = append(out, Feature{Ply: ply, Kind: "trapped", Side: sideName(col), Square: chess.SquareName(sq), Value: mobility[sq],
				Text: fmt.Sprintf("%s karesindeki %s sıkışmış; yalnızca %d yasal hamlesi var.", chess.SquareName(sq), pieceNameTR(t), mobility[sq])})
		}
	}
	// King safety: pawn shield on the king's three files.
	for _, col := range []chess.Color{chess.White, chess.Black} {
		ksq := p.KingSq[(1-int(col))/2]
		if ksq == chess.NoSquare || ksq&0x88 != 0 {
			continue
		}
		file, rank := int(ksq)&7, int(ksq)>>4
		shield := 0
		for f := file - 1; f <= file+1; f++ {
			if f < 0 || f >= 8 {
				continue
			}
			r := rank + int(col)
			want := chess.WP
			if col == chess.Black {
				want = chess.BP
			}
			if r >= 0 && r < 8 && p.Board[chess.Square(r*16+f)] == want {
				shield++
			}
		}
		if shield < 2 {
			out = append(out, Feature{Ply: ply, Kind: "kingSafety", Side: sideName(col), Square: chess.SquareName(ksq), Value: shield,
				Text: fmt.Sprintf("%s şahının piyon kalkanı zayıf; yalnızca %d koruyucu piyon var.", sideName(col), shield)})
		}
	}
	// Development lead: minor pieces off home squares early.
	if ply <= 20 {
		dev := 0
		for _, col := range []chess.Color{chess.White, chess.Black} {
			home := 0
			if col == chess.Black {
				home = 7
			}
			for sq := chess.Square(0); sq < 128; sq++ {
				if sq&0x88 != 0 {
					continue
				}
				pc := p.Board[sq]
				t := chess.PieceType(pc)
				if pc == 0 || (t != chess.Knight && t != chess.Bishop) || (pc > 0) != (col == chess.White) {
					continue
				}
				if int(sq)>>4 != home {
					dev++
				}
			}
			if dev > 0 {
				side := "white"
				if col == chess.Black {
					side = "black"
				}
				out = append(out, Feature{Ply: ply, Kind: "development", Side: side, Value: dev,
					Text: fmt.Sprintf("%s %d hafif taşını başlangıç sırasından çıkarmış; gelişim önde.", side, dev)})
			}
		}
	}
	return out
}

func pieceNameTR(t chess.Piece) string {
	switch t {
	case chess.Knight:
		return "at"
	case chess.Bishop:
		return "fil"
	case chess.Rook:
		return "kale"
	case chess.Queen:
		return "vezir"
	case chess.Pawn:
		return "piyon"
	case chess.King:
		return "şah"
	}
	return "taş"
}

func staticEval(p *chess.Position) int {
	score := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == 0 {
			continue
		}
		t := chess.PieceType(pc)
		v := 0
		switch t {
		case chess.Pawn:
			v = 100
		case chess.Knight:
			v = 320
		case chess.Bishop:
			v = 330
		case chess.Rook:
			v = 500
		case chess.Queen:
			v = 900
		}
		if pc < 0 {
			v = -v
		}
		score += v
		// Small central bonus for both colours.
		file, rank := int(sq)&7, int(sq)>>4
		if file >= 3 && file <= 4 && rank >= 3 && rank <= 4 {
			if pc > 0 {
				score += 8
			} else {
				score -= 8
			}
		}
	}
	if p.IsCrazyhouse() {
		for _, t := range []chess.Piece{chess.Pawn, chess.Knight, chess.Bishop, chess.Rook, chess.Queen} {
			v := 0
			switch t {
			case chess.Pawn:
				v = 100
			case chess.Knight:
				v = 320
			case chess.Bishop:
				v = 330
			case chess.Rook:
				v = 500
			case chess.Queen:
				v = 900
			}
			score += v * int(p.Pockets[0][t])
			score -= v * int(p.Pockets[1][t])
		}
	}
	if p.IsAntichess() {
		// In losing chess, giving away material is progress rather than a
		// deficit, so invert the orthodox material score while retaining the
		// same feature stream.
		score = -score
	}
	if p.IsThreeCheck() {
		score += 35 * (p.WhiteChecks - p.BlackChecks)
	}
	return score
}

// MarshalReport is the canonical JSON form used for cache keys and tests.
func MarshalReport(r Report) ([]byte, error) {
	r.GeneratedAt = time.Time{}
	return json.Marshal(r)
}
