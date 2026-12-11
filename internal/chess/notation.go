package chess

import (
	"fmt"
	"strconv"
	"strings"
)

// MoveToSAN produces Standard Algebraic Notation for m in position p. It does
// not mutate p.
func MoveToSAN(p *Position, m Move) string {
	return moveToSAN(p, m, nil)
}

// pieceLetterByte is pieceLetter as a byte (0 for pawns/unknown), for
// stack-buffer SAN assembly (MINIPRO-9).
func pieceLetterByte(t Piece) byte {
	switch t {
	case Knight:
		return 'N'
	case Bishop:
		return 'B'
	case Rook:
		return 'R'
	case Queen:
		return 'Q'
	case King:
		return 'K'
	}
	return 0
}

func appendSquareBytes(b []byte, s Square) []byte {
	return append(b, byte('a'+fileOf(s)), byte('1'+rankOf(s)))
}

// sanCheckSuffix returns '+', '#' or 0 for move m applied to p. It works on
// a plain struct copy of p (MINIPRO-9): the previous Clone() recomputed the
// full Zobrist hash, which the check test never reads, so a direct copy is
// enough and p itself stays untouched.
func sanCheckSuffix(p *Position, m Move) byte {
	if p.IsAntichess() {
		return 0
	}
	tmp := *p
	MakeMove(&tmp, m)
	if !InCheck(&tmp) {
		return 0
	}
	if tmp.NoLegalMoves() {
		return '#'
	}
	return '+'
}

// moveToSAN is MoveToSAN with an optional precomputed legal-move list for
// the disambiguation scan. PGN/SAN parsing (findSANMove) generates that list
// once and reuses it for every candidate instead of regenerating it inside
// each MoveToSAN call (MINIPRO-9). Output is byte-identical either way.
func moveToSAN(p *Position, m Move, legal []Move) string {
	var stack [24]byte
	b := stack[:0]
	if m.Flags.Has(FlagDrop) {
		lb := pieceLetterByte(m.Promo)
		if m.Promo == Pawn {
			lb = 'P'
		}
		b = append(b, lb, '@')
		b = appendSquareBytes(b, m.To)
	} else {
		piece := p.Board[m.From]
		t := pieceType(piece)
		isCapture := m.Flags.Has(FlagCapture) || m.Flags.Has(FlagEnPassant)
		if t == King && (m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ)) {
			if m.Flags.Has(FlagCastleK) {
				b = append(b, "O-O"...)
			} else {
				b = append(b, "O-O-O"...)
			}
		} else {
			if t == Pawn && isCapture {
				b = append(b, byte('a'+fileOf(m.From)))
			}
			if lb := pieceLetterByte(t); lb != 0 {
				b = append(b, lb)
			}
			if t != Pawn {
				if legal == nil {
					legal = GenerateLegalMoves(p)
				}
				conflict := false
				fileConflict, rankConflict := false, false
				for _, alt := range legal {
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
					switch {
					case !fileConflict:
						b = append(b, byte('a'+fileOf(m.From)))
					case !rankConflict:
						b = append(b, byte('1'+rankOf(m.From)))
					default:
						b = appendSquareBytes(b, m.From)
					}
				}
			}
			if isCapture {
				b = append(b, 'x')
			}
			b = appendSquareBytes(b, m.To)
			if m.Flags.Has(FlagPromotion) {
				b = append(b, '=')
				if lb := pieceLetterByte(m.Promo); lb != 0 {
					b = append(b, lb)
				}
			}
		}
	}
	if suffix := sanCheckSuffix(p, m); suffix != 0 {
		b = append(b, suffix)
	}
	return string(b)
}

// MoveToUCI renders m in UCI long-algebraic form ("e2e4", "e7e8q", "N@f3").
// Chess960 castling is rendered with the king's destination square
// ("e1g1"); ParseUCIMove additionally accepts the king-to-rook spelling
// ("e1h1") when the position is Chess960.
func MoveToUCI(m Move) string {
	if m.IsDrop() {
		return PieceLetter(m.Promo) + "@" + squareName(m.To)
	}
	s := squareName(m.From) + squareName(m.To)
	if m.Flags.Has(FlagPromotion) {
		switch m.Promo {
		case Queen, Rook, Bishop, Knight, King:
			s += strings.ToLower(pieceLetter(m.Promo))
		}
	}
	return s
}

// ParseUCIMove resolves a UCI token against the legal moves of p.
//
// Tolerance policy (MINIPRO-2): surrounding whitespace and upper case
// ("E7E8Q") are accepted. Promotion requires the fifth character; a bare
// drop without a pocket piece, a king drop, the "0000" null move and any
// token that is not a legal move are rejected. In a Chess960 position both
// the king-destination and the king-to-rook castling spellings are
// accepted; in a standard position only the king-destination spelling is.
func ParseUCIMove(p *Position, uci string) (Move, bool) {
	if p == nil {
		return Move{}, false
	}
	token := strings.ToLower(strings.TrimSpace(strings.TrimPrefix(uci, "\ufeff")))
	legal := GenerateLegalMoves(p)
	if at := strings.IndexByte(token, '@'); at >= 0 {
		if len(token) != 4 || at != 1 {
			return Move{}, false
		}
		piece := PieceFromLetter(token[:1])
		to := ParseSquare(token[2:])
		if piece == Empty || piece == King || !to.Valid() {
			return Move{}, false
		}
		for _, m := range legal {
			if m.IsDrop() && m.To == to && m.Promo == piece {
				return m, true
			}
		}
		return Move{}, false
	}
	if len(token) != 4 && len(token) != 5 {
		return Move{}, false
	}
	from := ParseSquare(token[:2])
	to := ParseSquare(token[2:4])
	if !from.Valid() || !to.Valid() {
		return Move{}, false
	}
	var promo Piece
	if len(token) == 5 {
		switch token[4] {
		case 'q':
			promo = Queen
		case 'r':
			promo = Rook
		case 'b':
			promo = Bishop
		case 'n':
			promo = Knight
		case 'k':
			promo = King
		default:
			return Move{}, false
		}
	}
	for _, m := range legal {
		if m.From == from && m.To == to && m.Promo == promo {
			return m, true
		}
	}
	// Chess960: king "captures" its own rook. The castling move in the
	// legal list already names the king's destination, so match the rook
	// square recorded for that side (RookFrom), falling back to any own
	// rook on the correct side of the king when RookFrom is unset.
	if p.IsChess960() && len(token) == 4 {
		moving := p.Board[from]
		if moving == Empty || pieceType(moving) != King || pieceColor(moving) != p.STM {
			return Move{}, false
		}
		target := p.Board[to]
		if target == Empty || pieceType(target) != Rook || pieceColor(target) != p.STM {
			return Move{}, false
		}
		ci := colorIndex(p.STM)
		var found Move
		matches := 0
		for _, m := range legal {
			if m.From != from {
				continue
			}
			side := -1
			if m.Flags.Has(FlagCastleK) {
				side = 0
			} else if m.Flags.Has(FlagCastleQ) {
				side = 1
			}
			if side < 0 {
				continue
			}
			rookSq := p.RookFrom[ci][side]
			if rookSq.valid() {
				if rookSq == to {
					found, matches = m, matches+1
				}
				continue
			}
			kingside := side == 0
			if (kingside && fileOf(to) > fileOf(from)) || (!kingside && fileOf(to) < fileOf(from)) {
				found, matches = m, matches+1
			}
		}
		if matches == 1 {
			return found, true
		}
	}
	return Move{}, false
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
	// Movetext is wrapped at 80 columns (MINIPRO-2): tokens are written
	// through a line writer that breaks before a token that would exceed
	// the limit. A single token longer than 80 columns stays on its own
	// line; breaking inside a token would corrupt the notation.
	writeToken := func(lineLen *int, tok string) {
		if *lineLen > 0 {
			if *lineLen+1+len(tok) > 80 {
				b.WriteByte('\n')
				*lineLen = 0
			} else {
				b.WriteByte(' ')
				*lineLen++
			}
		}
		b.WriteString(tok)
		*lineLen += len(tok)
	}
	lineLen := 0
	for i, san := range info.Moves {
		if info.StartBlack {
			if i%2 == 0 {
				if i == 0 {
					writeToken(&lineLen, strconv.Itoa(start)+"...")
				}
			} else {
				writeToken(&lineLen, strconv.Itoa(start+(i+1)/2)+".")
			}
		} else if i%2 == 0 {
			writeToken(&lineLen, strconv.Itoa(start+i/2)+".")
		}
		writeToken(&lineLen, san)
		if ann, ok := info.Annotations[strconv.Itoa(i+1)]; ok {
			// Comment and [%csl ...] highlights share one {...} comment
			// (the portable PGN spelling; a bare [%csl] outside a comment
			// is not re-readable). Braces inside the comment text are
			// dropped so they cannot terminate the comment early.
			comment := strings.NewReplacer("{", "", "}", "").Replace(ann.Comment)
			if len(ann.Highlights) > 0 {
				if comment != "" {
					comment += " "
				}
				comment += "[%csl " + strings.Join(ann.Highlights, ",") + "]"
			}
			if words := strings.Fields(comment); len(words) > 0 {
				words[0] = "{" + words[0]
				words[len(words)-1] += "}"
				for _, w := range words {
					writeToken(&lineLen, w)
				}
			}
			for _, nag := range ann.NAGs {
				writeToken(&lineLen, nag)
			}
		}
	}
	result := info.Result
	switch result {
	case "1-0", "0-1", "1/2-1/2", "*":
	default:
		result = "*"
	}
	writeToken(&lineLen, result)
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
