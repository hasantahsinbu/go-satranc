package ai

import (
	"fmt"
	"strings"
	"time"

	"go-satranc/internal/chess"
)

// OpeningDrill is a short rehearsal of one opening's first ten plies (five
// moves for each side) paired with a concise Turkish strategic plan. It
// deliberately stops at move five: the goal is to understand the core idea,
// not to memorise a deep theoretical tree.
type OpeningDrill struct {
	ID       string   `json:"id"`
	ECO      string   `json:"eco"`
	Name     string   `json:"name"`
	Side     string   `json:"side"` // white or black
	Moves    []string `json:"-"`    // UCI, at most 10 plies
	SAN      []string `json:"-"`
	AnaFikir string   `json:"anaFikir"`
	Target   string   `json:"target"` // Turkish one-line target
	StartFEN string   `json:"startFen"`
	States   []string `json:"-"`
	Seconds  int      `json:"seconds"`
}

func makeOpeningDrill(id, eco, name, side, idea, target string, moves ...string) OpeningDrill {
	d := OpeningDrill{ID: id, ECO: eco, Name: name, Side: side, Moves: moves,
		AnaFikir: idea, Target: target, Seconds: 30, States: []string{}}
	p := chess.NewGame()
	d.States = append(d.States, p.FEN())
	d.StartFEN = p.FEN()
	for _, uci := range moves {
		mv, ok := findUCIMove(&p, uci)
		if !ok {
			panic(fmt.Sprintf("opening drill %s: illegal move %s", id, uci))
		}
		d.SAN = append(d.SAN, chess.MoveToSAN(&p, mv))
		chess.MakeMove(&p, mv)
		d.States = append(d.States, p.FEN())
	}
	if len(d.Moves) == 0 || len(d.Moves) > 10 || len(d.Moves)%2 != 0 {
		panic("opening drill " + id + " must have 2, 4, 6, 8 or 10 plies")
	}
	return d
}

// OpeningDrills is the deterministic first-five-moves curriculum. Every line
// is validated at package initialisation; a typo fails fast instead of serving
// an illegal drill.
var OpeningDrills = []OpeningDrill{
	makeOpeningDrill("it-open", "C50", "İtalyan Açılışı", "white",
		"Önce e4 ve Nf3 ile merkezi kontrol et, sonra Bc4 ile f7'yi hedefle. d3 ve O-O ile kralı güvene al; merkezdeki baskıyı koru.",
		"f7 zayıflığına baskı + güvenli kral", "e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "f8c5", "c2c3", "g8f6", "d2d3", "d7d6"),
	makeOpeningDrill("ruy-lopez", "C60", "İspanyol (Ruy Lopez)", "white",
		"Bb5 ile atı c6'ya bağlayıp e5 piyonuna dolaylı baskı kur. Ba3 ve c3 ile merkezi hazırla; atı hemen almak yerine baskıyı sürdür.",
		"e5 piyonuna dolaylı baskı", "e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "a7a6", "b5a4", "g8f6", "e1g1", "f8e7"),
	makeOpeningDrill("sicilian-najdorf", "B90", "Sicilya · Najdorf", "black",
		"e5'i asla bırakma; ...d6 ve ...a6 ile kanadı hazırla. Beyazın d4 hamlesine karşı ...cxd4 ve ...e5 ile merkezde denge kur.",
		"e5 kalesi + a6 hazırlığı", "e2e4", "c7c5", "g1f3", "d7d6", "d2d4", "c5d4", "f3d4", "g8f6", "b1c3", "a7a6"),
	makeOpeningDrill("qgd", "D37", "Kraliçe Gambiti", "white",
		"d4 ve c4 ile merkezi tut; e3 ve Bd3 ile hafif taşları geliştir. cxd5 sonrası izole piyon yerine aktif taş oyununa odaklan.",
		"merkez kontrolü + aktif gelişim", "d2d4", "d7d5", "c2c4", "e7e6", "b1c3", "g8f6", "c4d5", "e6d5", "c1g5", "f8e7"),
	makeOpeningDrill("london", "D02", "Londra Sistemi", "white",
		"Bf4 ve e3 ile kurşun geçirmez bir yapı kur; Nbd2 ve Bd3 ile e4 kırılmasını hazırla. Sistemi ezberlemek yerine taş uyumunu gör.",
		"güvenli yapı + e4 kırılması", "d2d4", "d7d5", "c1f4", "g8f6", "e2e3", "c7c5", "c2c3", "b8c6", "b1d2", "c5d4"),
	makeOpeningDrill("caro-kann", "B12", "Caro-Kann", "black",
		"e6 ve d5 ile sağlam merkez kur; ...c5 ile piyon yapısını dinamikleştir. Hafif taşları geliştirip beyazın merkezini sonra vur.",
		"sağlam d5 + ...c5 kırılması", "e2e4", "c7c6", "d2d4", "d7d5", "b1c3", "d5e4", "c3e4", "c8f5", "e4g3", "f5g6"),
	makeOpeningDrill("french", "C02", "Fransız Savunması", "black",
		"e6 ile merkezi zorla; ...c5 ile beyazın d4 piyonuna saldır. Erken ...f6 oynamaktan kaçın, hafif taşları geliştir.",
		"d4'e ...c5 baskısı", "e2e4", "e7e6", "d2d4", "d7d5", "e4e5", "c7c5", "c2c3", "b8c6", "g1f3", "d8b6"),
	makeOpeningDrill("kings-indian", "E60", "Kral Hint Savunması", "black",
		"Önce ...d6 ve ...Nbd7 ile bekleyip ...e5 kırılmasını hazırla. Merkezi hemen kapatma; taşlarla baskı kur, sonra piyonla vur.",
		"e5 kırılmasına hazırlık", "d2d4", "g8f6", "c2c4", "g7g6", "b1c3", "f8g7", "e2e4", "d7d6", "g1f3", "e7e5"),
	makeOpeningDrill("english", "A10", "İngiliz Açılışı", "white",
		"c4 ile kanattan merkezi kontrol et; g3 ve Bg2 ile uzun köşeye yerleş. Nc3 ve d3 ile e4 kırılmasını hazırla.",
		"kanat baskısı + e4 kırılması", "c2c4", "e7e5", "b1c3", "g8f6", "g2g3", "d7d5", "c4d5", "f6d5", "f1g2", "f8e7"),
	makeOpeningDrill("scotch", "C45", "İskoç Açılışı", "white",
		"Erken d4 ile merkezi aç; Nxd4 sonrası Bc4 ve O-O ile hızlı gelişim sağla. Taktik fırsatları kaçırma.",
		"hızlı gelişim + merkez", "e2e4", "e7e5", "g1f3", "b8c6", "d2d4", "e5d4", "f3d4", "f8c5", "c1e3", "d8f6"),
	makeOpeningDrill("pirc", "B07", "Pirc Savunması", "black",
		"Beyazın geniş merkezine ...c5 ve ...e5 ile vur; ...Bg7 ile uzun köşeyi kullan. Piyonları değil taş aktivitesini öne çıkar.",
		"merkeze ...c5/...e5 darbesi", "e2e4", "d7d6", "d2d4", "g8f6", "b1c3", "g7g6", "g1f3", "f8g7", "f1e2", "c7c5"),
	makeOpeningDrill("alekhine", "B02", "Alekhine Savunması", "black",
		"Atla erken ...Nf6 oynayıp beyazı kovalat; ...d6 ve ...c5 ile merkeze saldır. Atı geri çekmekten korkma, tempo kazan.",
		"atla tempo + ...c5 baskısı", "e2e4", "g8f6", "e4e5", "f6d5", "d2d4", "d7d6", "g1f3", "c7c5", "c2c4", "d5b6"),
}

// OpeningDrillByID resolves a drill deterministically.
func OpeningDrillByID(id string) (OpeningDrill, bool) {
	for _, d := range OpeningDrills {
		if d.ID == id {
			return d, true
		}
	}
	return OpeningDrill{}, false
}

// OpeningDrillsForSide filters the bank and caps the result.
func OpeningDrillsForSide(side string, limit int) []OpeningDrill {
	side = strings.ToLower(strings.TrimSpace(side))
	out := make([]OpeningDrill, 0, len(OpeningDrills))
	for _, d := range OpeningDrills {
		if side != "" && side != "both" && d.Side != side {
			continue
		}
		out = append(out, d)
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out
}

// OpeningDrillValidation is the server response for one rehearsal attempt.
type OpeningDrillValidation struct {
	OK            bool     `json:"ok"`
	CorrectPrefix int      `json:"correctPrefix"`
	Completed     bool     `json:"completed"`
	NextExpected  string   `json:"nextExpected,omitempty"`
	ExpectedSAN   string   `json:"expectedSan,omitempty"`
	ElapsedMs     int64    `json:"elapsedMs"`
	Stars         int      `json:"stars"`
	Message       string   `json:"message,omitempty"`
	MissedUCI     string   `json:"missedUci,omitempty"`
	ExpectedMoves []string `json:"-"`
}

// VerifyOpeningDrill replays the supplied UCI prefix and grades it against the
// first ten plies. A wrong move stops the prefix at the first mismatch; it is
// never silently skipped.
func VerifyOpeningDrill(id string, moves []string, elapsed time.Duration) OpeningDrillValidation {
	d, ok := OpeningDrillByID(id)
	if !ok {
		return OpeningDrillValidation{OK: false, Message: "bilinmeyen açılış dersi"}
	}
	if len(moves) > len(d.Moves) {
		moves = moves[:len(d.Moves)]
	}
	prefix := 0
	missed := ""
	for i, mv := range moves {
		if i >= len(d.Moves) || !strings.EqualFold(strings.TrimSpace(mv), d.Moves[i]) {
			missed = mv
			break
		}
		prefix++
	}
	out := OpeningDrillValidation{OK: true, CorrectPrefix: prefix, Completed: prefix == len(d.Moves),
		ElapsedMs: elapsed.Milliseconds(), ExpectedMoves: append([]string(nil), d.Moves...)}
	if prefix < len(d.Moves) {
		out.NextExpected = d.Moves[prefix]
		out.ExpectedSAN = d.SAN[prefix]
	}
	if missed != "" {
		out.MissedUCI = missed
		out.Message = "Hamle sırası beklenenden farklı; " + out.ExpectedSAN + " oynanmalıydı."
	}
	limit := 30 * time.Second
	if d.Seconds > 0 {
		limit = time.Duration(d.Seconds) * time.Second
	}
	switch {
	case out.Completed && elapsed <= limit:
		out.Stars = 3
	case out.Completed:
		out.Stars = 2
	case prefix >= len(d.Moves)/2:
		out.Stars = 1
	default:
		out.Stars = 0
	}
	if out.Completed {
		out.Message = "İlk 5 hamle tamamlandı: " + d.Name
	}
	return out
}
