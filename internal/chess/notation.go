package chess

import (
	"fmt"
	"strconv"
	"strings"
)

// MoveToSAN produces Standard Algebraic Notation for m in position p. It does
// not mutate p.
func MoveToSAN(p *Position, m Move) string {
	if m.Flags.Has(FlagDrop) {
		san := PieceLetter(m.Promo) + "@" + squareName(m.To)
		if !p.IsAntichess() {
			tmp := p.Clone()
			MakeMove(&tmp, m)
			if InCheck(&tmp) {
				if tmp.NoLegalMoves() {
					san += "#"
				} else {
					san += "+"
				}
			}
		}
		return san
	}
	piece := p.Board[m.From]
	t := pieceType(piece)
	isCapture := m.Flags.Has(FlagCapture) || m.Flags.Has(FlagEnPassant)

	var san string
	if t == King && (m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ)) {
		if m.Flags.Has(FlagCastleK) {
			san = "O-O"
		} else {
			san = "O-O-O"
		}
	} else {
		if t == Pawn && isCapture {
			san += string(rune('a' + fileOf(m.From)))
		}
		san += pieceLetter(t)

		if t != Pawn {
			conflict := false
			fileConflict, rankConflict := false, false
			for _, alt := range GenerateLegalMoves(p) {
				if alt.IsDrop() || alt.From == m.From || alt.To != m.To {
					continue
				}
				if pieceType(p.Board[alt.From]) != t {
					continue
				}
				conflict = true
				if fileOf(alt.From) == fileOf(m.From) {
					fileConflict = true
				}
				if rankOf(alt.From) == rankOf(m.From) {
					rankConflict = true
				}
			}
			if conflict {
				if !fileConflict {
					san += string(rune('a' + fileOf(m.From)))
				} else if !rankConflict {
					san += string(rune('1' + rankOf(m.From)))
				} else {
					san += squareName(m.From)
				}
			}
		}

		if isCapture {
			san += "x"
		}
		san += squareName(m.To)
		if m.Flags.Has(FlagPromotion) {
			san += "=" + pieceLetter(m.Promo)
		}
	}

	if !p.IsAntichess() {
		tmp := p.Clone()
		MakeMove(&tmp, m)
		if InCheck(&tmp) {
			if tmp.NoLegalMoves() {
				san += "#"
			} else {
				san += "+"
			}
		}
	}
	return san
}

// PGNInfo holds the metadata needed to export a PGN movetext.
type PGNInfo struct {
	Event       string
	Site        string
	Date        string
	Round       string
	White       string
	Black       string
	Result      string
	Moves       []string
	StartMove   int
	StartBlack  bool
	Variant     string // non-empty for any non-standard variant
	FEN         string // starting FEN (Shredder-FEN for chess960)
	ECO         string // opening code
	Opening     string
	Termination string
	TimeControl string
	// Annotations are additive, keyed by ply. Export writes them back into
	// the movetext so the saved PGN keeps comments, NAGs and highlights.
	Annotations map[string]PGNAnnotation `json:"annotations,omitempty"`
}

// pgnDropPiece extracts the dropped piece type from a Crazyhouse SAN token.
func pgnDropPiece(san string) (Piece, bool) {
	s := normalizeSAN(san)
	if len(s) < 3 || s[1] != '@' {
		return Empty, false
	}
	t := PieceFromLetter(s[:1])
	if t == Empty || t == King {
		return Empty, false
	}
	return t, true
}

// inferPGNStartFEN reconstructs the initial FEN for a library-only export.
// The server always supplies the authoritative FEN, but a bare ExportPGN call
// must still produce a replayable file: variant state (pockets, no castling,
// Chess960 placement) cannot be inferred from the Variant tag alone.
func inferPGNStartFEN(variant string, moves []string, startBlack bool, startMove int) string {
	canonical := canonicalPGNVariant(variant)
	if canonical == "" {
		return ""
	}
	if canonical == string(VariantStandard) && !startBlack {
		return ""
	}
	var p Position
	switch canonical {
	case string(VariantAtomic):
		p = NewAtomicGame()
	case string(VariantCrazyhouse):
		p = NewCrazyhouseGame()
	case string(VariantThreeCheck):
		p = NewThreeCheckGame()
	case string(VariantKOTH):
		p = NewKOTHGame()
	case string(VariantAntichess):
		p = NewAntichessGame()
	case string(VariantChess960):
		// SP 518 is the orthodox arrangement and the only sensible default
		// when no explicit FEN was supplied.
		p = Chess960StartPosition(518)
	default:
		p = NewGame()
	}
	if canonical == string(VariantCrazyhouse) {
		// A bare export that starts with (or contains) drops must seed those
		// pocket pieces; otherwise the movetext cannot be replayed. The server
		// path never relies on this fallback because it passes the real FEN.
		for i, san := range moves {
			t, ok := pgnDropPiece(san)
			if !ok {
				continue
			}
			white := (i%2 == 0) != startBlack
			color := Black
			if white {
				color = White
			}
			p.AddPocket(color, t, 1)
		}
	}
	if startBlack {
		p.STM = Black
	}
	if startMove > 0 {
		p.Fullmove = startMove
	}
	p.Hash = p.ComputeHash()
	return p.FEN()
}

// ExportPGN renders a seven-tag PGN with wrapped movetext. For non-standard
// variants it infers and records the starting position even when the caller
// did not supply FEN, so Crazyhouse pockets and variant markers survive.
func ExportPGN(info PGNInfo) string {
	var b strings.Builder
	write := func(k, v string) {
		v = strings.NewReplacer("\r", " ", "\n", " ", "\\", "\\\\", "\"", "\\\"").Replace(v)
		fmt.Fprintf(&b, "[%s \"%s\"]\n", k, v)
	}
	event := info.Event
	if event == "" {
		event = "Casual Game"
	}
	site := info.Site
	if site == "" {
		site = "localhost:8080"
	}
	date := info.Date
	if date == "" {
		date = "????.??.??"
	}
	round := info.Round
	if round == "" {
		round = "1"
	}
	write("Event", event)
	write("Site", site)
	write("Date", date)
	write("Round", round)
	write("White", info.White)
	write("Black", info.Black)
	write("Result", info.Result)
	if info.ECO != "" {
		write("ECO", info.ECO)
	}
	if info.Opening != "" {
		write("Opening", info.Opening)
	}
	if info.Variant != "" && info.Variant != string(VariantStandard) {
		write("Variant", info.Variant)
	}
	fen := info.FEN
	if strings.TrimSpace(fen) == "" {
		fen = inferPGNStartFEN(info.Variant, info.Moves, info.StartBlack, info.StartMove)
	}
	if fen != "" {
		write("SetUp", "1")
		write("FEN", fen)
	}
	if info.TimeControl != "" {
		write("TimeControl", info.TimeControl)
	}
	if info.Termination != "" {
		write("Termination", info.Termination)
	}
	b.WriteByte('\n')

	start := info.StartMove
	if start < 1 {
		start = 1
	}
	for i, san := range info.Moves {
		if info.StartBlack {
			if i%2 == 0 {
				if i == 0 {
					fmt.Fprintf(&b, "%d... %s", start, san)
				} else {
					b.WriteString(san)
				}
			} else {
				fmt.Fprintf(&b, "%d. %s", start+(i+1)/2, san)
			}
		} else if i%2 == 0 {
			fmt.Fprintf(&b, "%d. %s", start+i/2, san)
		} else {
			b.WriteString(san)
		}
		if ann, ok := info.Annotations[strconv.Itoa(i+1)]; ok {
			if ann.Comment != "" {
				fmt.Fprintf(&b, "{%s} ", ann.Comment)
			}
			for _, nag := range ann.NAGs {
				fmt.Fprintf(&b, "%s ", nag)
			}
			if len(ann.Highlights) > 0 {
				fmt.Fprintf(&b, "[%%csl %s] ", strings.Join(ann.Highlights, ","))
			}
		}
		if (i+1)%10 == 0 {
			b.WriteByte('\n')
		} else {
			b.WriteByte(' ')
		}
	}
	result := info.Result
	switch result {
	case "1-0", "0-1", "1/2-1/2", "*":
	default:
		result = "*"
	}
	b.WriteString(result)
	b.WriteString("\n")
	return b.String()
}

// ResultString converts a Result into PGN result notation.
func ResultString(r Result) string {
	if !r.Over {
		return "*"
	}
	switch r.Winner {
	case White:
		return "1-0"
	case Black:
		return "0-1"
	default:
		return "1/2-1/2"
	}
}
