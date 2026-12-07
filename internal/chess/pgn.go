package chess

import (
	"fmt"
	"regexp"
	"strings"
)

// PGNGame is the parsed main line of a PGN.
// PGNAnnotation is the additive annotation payload retained alongside the
// main line. Keys in PGNGame.Annotations are ply numbers as decimal strings.
type PGNAnnotation struct {
	Comment    string   `json:"comment,omitempty"`
	NAGs       []string `json:"nags,omitempty"`
	Highlights []string `json:"highlights,omitempty"`
}

type PGNGame struct {
	Tags        map[string]string
	Moves       []Move
	SANs        []string
	Annotations map[string]PGNAnnotation `json:"annotations,omitempty"`
	Variant     string                   `json:"variant,omitempty"`
	StartFEN    string                   `json:"startFen,omitempty"`
}

var (
	cslTagRE  = regexp.MustCompile(`\[%csl ([^\]]+)\]`)
	pgnTagRE  = regexp.MustCompile(`\[([A-Za-z0-9_]+)\s+"((?:\\.|[^"\\])*)"\]`)
	pgnNAGRE  = regexp.MustCompile(`^\$\d+$`)
	pgnMoveNo = regexp.MustCompile(`^\d+\.(\.\.)?$`)
	pgnSuffix = regexp.MustCompile(`^[!?]+$`)
)

// isPGNAnnotation reports tokens that carry no move (NAGs and !? suffixes).
func isPGNAnnotation(tok string) bool {
	return pgnNAGRE.MatchString(tok) || pgnSuffix.MatchString(tok)
}

func stripPGNAnnotations(s string) string {
	var b strings.Builder
	comment := false
	variation := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if comment {
			if ch == '}' {
				comment = false
			}
			continue
		}
		if variation > 0 {
			switch ch {
			case '(':
				variation++
			case ')':
				variation--
			}
			continue
		}
		switch ch {
		case '{':
			comment = true
		case '(':
			variation = 1
		case ';':
			for i < len(s) && s[i] != '\n' {
				i++
			}
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

func normalizeSAN(s string) string {
	s = strings.TrimSpace(s)
	// Strip trailing suffixes only after the destination square: a Crazyhouse
	// drop is "N@f3+" where the piece letter sits directly after the @.
	for len(s) > 0 {
		last := s[len(s)-1]
		if last == '!' || last == '?' || last == '#' || last == '+' {
			s = s[:len(s)-1]
			continue
		}
		break
	}
	s = strings.ReplaceAll(s, "0-0-0", "O-O-O")
	s = strings.ReplaceAll(s, "0-0", "O-O")
	return s
}

func findSANMove(p *Position, san string) (Move, bool) {
	want := normalizeSAN(san)
	for _, m := range GenerateLegalMoves(p) {
		if normalizeSAN(MoveToSAN(p, m)) == want {
			return m, true
		}
	}
	return Move{}, false
}

// pgnStartPosition constructs the standard initial position for variants whose
// setup is completely described by their Variant tag. Chess960 additionally
// needs a FEN because its back rank cannot be inferred from the variant name.
func canonicalPGNVariant(variant string) string {
	switch strings.ToLower(strings.TrimSpace(variant)) {
	case "", string(VariantStandard):
		return string(VariantStandard)
	case string(VariantAtomic):
		return string(VariantAtomic)
	case string(VariantCrazyhouse), "crazy-house", "crazy_house":
		return string(VariantCrazyhouse)
	case string(VariantThreeCheck), "three-check", "three_check":
		return string(VariantThreeCheck)
	case string(VariantKOTH), "kingofthehill", "king-of-the-hill", "king of the hill":
		return string(VariantKOTH)
	case string(VariantChess960), "fischerandom", "fischer-random", "fischer random":
		return string(VariantChess960)
	}
	if isAntichessAlias(variant) {
		return string(VariantAntichess)
	}
	return ""
}

// pgnVariantMarker returns the FEN suffix that selects a variant whose
// relaxed terminal rules cannot be inferred from a six-field FEN.
func pgnVariantMarker(variant string) string {
	switch canonicalPGNVariant(variant) {
	case string(VariantAntichess):
		return "+antichess"
	case string(VariantAtomic):
		return "+atomic"
	case string(VariantKOTH):
		return "+koth"
	case string(VariantCrazyhouse):
		return "+crazyhouse"
	}
	return ""
}

func pgnStartPosition(variant string) (Position, error) {
	switch canonicalPGNVariant(variant) {
	case string(VariantStandard):
		return NewGame(), nil
	case string(VariantAtomic):
		return NewAtomicGame(), nil
	case string(VariantCrazyhouse):
		return NewCrazyhouseGame(), nil
	case string(VariantThreeCheck):
		return NewThreeCheckGame(), nil
	case string(VariantKOTH):
		return NewKOTHGame(), nil
	case string(VariantAntichess):
		return NewAntichessGame(), nil
	case string(VariantChess960):
		return Position{}, fmt.Errorf("Chess960 PGN requires a starting FEN")
	default:
		return Position{}, fmt.Errorf("unsupported PGN variant %q", variant)
	}
}

func unescapePGNTag(value string) string {
	var out strings.Builder
	escaped := false
	for _, r := range value {
		if escaped {
			out.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' {
			escaped = true
			continue
		}
		out.WriteRune(r)
	}
	if escaped {
		out.WriteByte('\\')
	}
	return out.String()
}

// ParsePGN parses tags and main-line SAN moves. Variations and comments are
// tolerated but skipped; the returned SANs reflect the replayed main line.
func ParsePGN(pgn string) (PGNGame, error) {
	game := PGNGame{Tags: make(map[string]string), Moves: []Move{}, SANs: []string{}, Annotations: retainPGNAnnotations(pgn)}
	for _, match := range pgnTagRE.FindAllStringSubmatch(pgn, -1) {
		value := unescapePGNTag(match[2])
		game.Tags[match[1]] = value
	}
	game.Variant = game.Tags["Variant"]
	game.StartFEN = game.Tags["FEN"]
	body := pgnTagRE.ReplaceAllString(pgn, " ")
	body = stripPGNAnnotations(body)

	start := NewGame()
	if fen := strings.TrimSpace(game.Tags["FEN"]); fen != "" {
		parsed, err := FromFEN(fen)
		if err != nil {
			// A variant tag may describe a position that is illegal under the
			// orthodox side-not-to-move check (Antichess/Atomic). Retry once
			// with the marker so the variant's relaxed rules apply.
			if marker := pgnVariantMarker(game.Variant); marker != "" && len(strings.Fields(fen)) == 6 {
				if retried, retryErr := FromFEN(fen + " " + marker); retryErr == nil {
					parsed, err = retried, nil
				}
			}
		}
		if err != nil {
			return game, fmt.Errorf("invalid PGN FEN: %w", err)
		}
		// Older exporters sometimes omit the variant marker from the FEN and
		// rely on the Variant tag alone. Apply it when the FEN itself is
		// orthodox, without overriding an explicit marker.
		if tagVariant := canonicalPGNVariant(game.Variant); tagVariant != string(VariantStandard) &&
			(parsed.Variant == "" || parsed.Variant == string(VariantStandard)) {
			parsed.Variant = tagVariant
			switch tagVariant {
			case string(VariantAntichess):
				parsed.Castling = 0
				parsed.RookFrom = [2][2]Square{}
			case string(VariantChess960):
				parsed.DeriveChess960Rooks()
			}
			parsed.Hash = parsed.ComputeHash()
		}
		start = parsed
	} else {
		var err error
		start, err = pgnStartPosition(game.Variant)
		if err != nil {
			return game, err
		}
	}
	pos := start.Clone()
	for _, tok := range strings.Fields(body) {
		if strings.HasPrefix(tok, "%") || tok == "*" || tok == "1-0" || tok == "0-1" || tok == "1/2-1/2" || isPGNAnnotation(tok) {
			continue
		}
		if pgnMoveNo.MatchString(tok) {
			continue
		}
		if len(tok) > 0 && tok[0] >= '0' && tok[0] <= '9' && strings.Contains(tok, ".") {
			// Both "1.e4" and the compact "1...e5" form are valid.
			rest := strings.TrimLeft(tok[strings.Index(tok, ".")+1:], ".")
			if rest == "" {
				continue
			}
			tok = rest
		}
		mv, ok := findSANMove(&pos, tok)
		if !ok {
			return game, fmt.Errorf("illegal PGN move %q at ply %d", tok, len(game.Moves)+1)
		}
		san := MoveToSAN(&pos, mv)
		game.Moves = append(game.Moves, mv)
		game.SANs = append(game.SANs, san)
		MakeMove(&pos, mv)
	}
	return game, nil
}

// retainPGNAnnotations collects comments, NAGs and csl/cal tags by ply from
// the original movetext before the main line is stripped for replay.
func retainPGNAnnotations(pgn string) map[string]PGNAnnotation {
	out := map[string]PGNAnnotation{}
	body := pgnTagRE.ReplaceAllString(pgn, " ")
	ply := 0
	inComment := false
	variation := 0
	var comment strings.Builder
	flush := func() {
		text := strings.TrimSpace(comment.String())
		comment.Reset()
		if ply < 1 || text == "" {
			return
		}
		key := fmt.Sprint(ply)
		entry := out[key]
		for _, match := range cslTagRE.FindAllStringSubmatch(text, -1) {
			entry.Highlights = append(entry.Highlights, strings.Split(match[1], ",")...)
		}
		clean := cslTagRE.ReplaceAllString(text, "")
		for _, field := range strings.Fields(clean) {
			if pgnNAGRE.MatchString(field) {
				entry.NAGs = append(entry.NAGs, field)
			} else {
				if entry.Comment != "" {
					entry.Comment += " "
				}
				entry.Comment += field
			}
		}
		out[key] = entry
	}
	for i := 0; i < len(body); i++ {
		ch := body[i]
		if inComment {
			if ch == '}' {
				flush()
				inComment = false
			} else {
				comment.WriteByte(ch)
			}
			continue
		}
		if variation > 0 {
			if ch == '(' {
				variation++
			} else if ch == ')' {
				variation--
			}
			continue
		}
		switch {
		case ch == '{':
			inComment = true
		case ch == '(':
			variation = 1
		case ch == '$':
			j := i
			for j < len(body) && body[j] != ' ' && body[j] != '}' && body[j] != '(' {
				j++
			}
			if ply >= 1 {
				key := fmt.Sprint(ply)
				entry := out[key]
				entry.NAGs = append(entry.NAGs, body[i:j])
				out[key] = entry
			}
			i = j - 1
		case ch == ' ' || ch == '\n':
			continue
		default:
			j := i
			for j < len(body) && body[j] != ' ' && body[j] != '{' && body[j] != '}' && body[j] != '(' && body[j] != ')' {
				j++
			}
			tok := body[i:j]
			if !pgnMoveNo.MatchString(tok) && tok != "*" && tok != "1-0" && tok != "0-1" && tok != "1/2-1/2" && !pgnSuffix.MatchString(tok) {
				ply++
			}
			i = j - 1
		}
	}
	return out
}
