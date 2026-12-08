package custom

import (
	"fmt"
	"strings"
)

// SAN renders a legal custom move with explicit disambiguation, promotion and
// check/mate suffix. It never consults the legacy 0x88 notation helpers.
func SAN(p *Position, rules *Rules, m Move) string {
	if m.From == NoSquare || !m.From.Valid(p.Board.Width, p.Board.Height) ||
		!m.To.Valid(p.Board.Width, p.Board.Height) {
		return ""
	}
	pc := p.Board.Squares[m.From]
	if pc == 0 {
		return ""
	}
	var b strings.Builder
	if m.Flags.Has(FlagCastleK) {
		b.WriteString("O-O")
	} else if m.Flags.Has(FlagCastleQ) {
		b.WriteString("O-O-O")
	} else {
		kind := pc.Type()
		if kind != Pawn {
			b.WriteString(CodeForKind(kind))
			// Disambiguate against another identical piece that can reach the
			// same destination legally.
			sameFile, sameRank := false, false
			for _, other := range GenerateLegalMoves(p, rules) {
				if other.To != m.To || other.From == m.From {
					continue
				}
				op := p.Board.Squares[other.From]
				if op == 0 || op.Type() != kind || op.Color() != pc.Color() {
					continue
				}
				of, or := other.From.File(p.Board.Width), other.From.Rank(p.Board.Width)
				ff, fr := m.From.File(p.Board.Width), m.From.Rank(p.Board.Width)
				if of == ff {
					sameFile = true
				}
				if or == fr {
					sameRank = true
				}
			}
			ff, fr := m.From.File(p.Board.Width), m.From.Rank(p.Board.Width)
			switch {
			case !sameFile:
				b.WriteByte(byte('a' + ff))
			case !sameRank:
				b.WriteByte(byte('1' + fr))
			default:
				b.WriteByte(byte('a' + ff))
				b.WriteByte(byte('1' + fr))
			}
		} else if m.IsCapture() {
			b.WriteByte(byte('a' + m.From.File(p.Board.Width)))
		}
		if m.IsCapture() {
			b.WriteByte('x')
		}
		b.WriteString(SquareName(m.To, p.Board.Width))
		if m.Flags.Has(FlagPromotion) && m.Promo != Empty {
			b.WriteByte('=')
			b.WriteString(CodeForKind(m.Promo))
		}
	}
	// Check/mate suffix is evaluated on a clone; the caller's position is
	// never mutated by notation.
	trial := p.Clone()
	MakeMove(&trial, m, rules)
	them := trial.STM
	ksq := trial.KingSq[them.Index()]
	if ksq != NoSquare && ksq.Valid(trial.Board.Width, trial.Board.Height) &&
		IsAttacked(&trial, ksq, them.Opponent(), rules) {
		if len(GenerateLegalMoves(&trial, rules)) == 0 {
			b.WriteByte('#')
		} else {
			b.WriteByte('+')
		}
	}
	return b.String()
}

// ExportPGN produces a minimal, replayable PGN with a stable custom marker.
func ExportPGN(spec *VariantSpec, moves []string, result string) (string, error) {
	canonical, err := CanonicalJSON(spec)
	if err != nil {
		return "", err
	}
	if result == "" {
		result = "*"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "[Event \"go-satranc custom\"]\n[Variant \"custom-v1\"]\n[CustomVariant \"%s\"]\n[SetUp \"1\"]\n[FEN \"%s\"]\n[Result \"%s\"]\n\n",
		escapePGN(canonical), escapePGN(spec.StartFEN), result)
	for i, san := range moves {
		if i%2 == 0 {
			fmt.Fprintf(&b, "%d. ", i/2+1)
		}
		b.WriteString(san)
		b.WriteByte(' ')
	}
	b.WriteString(result)
	b.WriteByte('\n')
	return b.String(), nil
}

func escapePGN(s string) string {
	s = strings.ReplaceAll(s, "\\", "\\\\")
	s = strings.ReplaceAll(s, "\"", "\\\"")
	return s
}
