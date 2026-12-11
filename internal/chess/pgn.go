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
	cslTagRE       = regexp.MustCompile(`\[%csl ([^\]]+)\]`)
	pgnTagRE       = regexp.MustCompile(`\[([A-Za-z0-9_]+)\s+"((?:\\.|[^"\\])*)"\]`)
	pgnTagLineRE   = regexp.MustCompile(`^\[[A-Za-z0-9_]+\s+"((?:\\.|[^"\\])*)"\]\s*$`)
	pgnNAGRE       = regexp.MustCompile(`^\$\d+$`)
	pgnMoveNo      = regexp.MustCompile(`^\d+\.(\.\.)?$`)
	pgnSuffix      = regexp.MustCompile(`^[!?]+$`)
	pgnResultToken = map[string]bool{"1-0": true, "0-1": true, "1/2-1/2": true, "*": true}
)

// maxPGNInputSize bounds a single ParsePGN call (MINIPRO-2): hostile or
// accidental multi-megabyte inputs are rejected with an error instead of
// being copied through several whole-string rewrites. ParsePGNAll applies
// the larger maxPGNDatabaseSize to the whole file and this limit per game.
const maxPGNInputSize = 10 << 20 // 10 MiB

const maxPGNDatabaseSize = 64 << 20 // 64 MiB

// splitPGNGames splits a PGN database into per-game texts at line
// boundaries: a new game starts at a tag line following movetext, or at a
// movetext line following a line that carried a result token. Games are
// conventionally one tag block plus movetext; a second tagless game on the
// same line after a result is not split here (ParsePGN still returns the
// first game for such input because it stops at the result token).
func splitPGNGames(pgn string) []string {
	pgn = strings.TrimPrefix(pgn, "\ufeff")
	if strings.TrimSpace(pgn) == "" {
		return nil
	}
	var games []string
	var cur []string
	curHasMoves := false
	curHasResult := false
	flush := func() {
		if len(cur) > 0 {
			games = append(games, strings.Join(cur, "\n"))
		}
		cur = nil
		curHasMoves = false
		curHasResult = false
	}
	for _, line := range strings.Split(pgn, "\n") {
		trimmed := strings.TrimSpace(line)
		isTag := trimmed != "" && pgnTagLineRE.MatchString(trimmed)
		switch {
		case isTag && curHasMoves:
			flush()
		case !isTag && trimmed != "" && curHasResult:
			flush()
		}
		if !isTag && trimmed != "" {
			curHasMoves = true
			for _, tok := range strings.Fields(stripPGNAnnotations(line)) {
				if pgnResultToken[tok] {
					curHasResult = true
				}
			}
		}
		cur = append(cur, line)
	}
	flush()
	return games
}

// pgnPlyLocation converts a 1-based ply against a start position into its
// (move number, side to move) for error messages.
func pgnPlyLocation(start Position, ply int) (int, string) {
	full := start.Fullmove
	if full < 1 {
		full = 1
	}
	if start.STM == Black {
		if ply%2 == 1 {
			return full + (ply-1)/2, "black"
		}
		return full + ply/2, "white"
	}
	if ply%2 == 1 {
		return full + (ply-1)/2, "white"
	}
	return full + (ply-1)/2, "black"
}

// isPGNAnnotation reports tokens that carry no move (NAGs and !? suffixes).
func isPGNAnnotation(tok string) bool {
	return pgnNAGRE.MatchString(tok) || pgnSuffix.MatchString(tok)
}

// stripPGNAnnotations removes {comments}, ;line comments and (variations)
// from movetext. Comment state takes precedence over variation depth so a
// paren inside a comment cannot end a variation early (MINIPRO-2), and a
// line comment ends at the newline, which is kept as a token separator.
func stripPGNAnnotations(s string) string {
	var b strings.Builder
	comment := false
	lineComment := false
	variation := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if comment {
			if ch == '}' {
				comment = false
			}
			continue
		}
		if lineComment {
			if ch == '\n' {
				lineComment = false
				b.WriteByte('\n')
			}
			continue
		}
		if variation > 0 {
			switch ch {
			case '{':
				comment = true
			case ';':
				lineComment = true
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
		case ';':
			lineComment = true
		case '(':
			variation = 1
		default:
			b.WriteByte(ch)
		}
	}
	return b.String()
}

// sanDashReplacer normalizes en/em dashes to '-' in SAN tokens. It used to
// be rebuilt on every normalizeSAN call — a fresh replacer trie per
// candidate move during PGN parsing (MINIPRO-9 memprofile: NewReplacer +
// trieNode.add dominated allocations). strings.Replacer is safe for
// concurrent use after construction.
var sanDashReplacer = strings.NewReplacer("–", "-", "—", "-")

// normalizeSAN maps an accepted SAN spelling to the canonical spelling
// MoveToSAN produces. Tolerance policy (MINIPRO-2, see ParseSAN): trailing
// ! ? + # and "e.p." annotations are ignored (a wrong +/# is tolerated, not
// verified), 0-0 and o-o spellings and en/em dashes are castling, a
// promotion may omit '=' and use a lower-case piece ("e8q"), and letter
// case of squares and of the N/R/Q/K piece letters is ignored. The case of
// B/b is significant (bishop versus the b-file pawn), and disambiguation
// must be the canonical minimal form MoveToSAN generates: ambiguous and
// redundantly disambiguated inputs do not match any generated SAN and are
// rejected by findSANMove.
func normalizeSAN(s string) string {
	s = strings.TrimSpace(strings.TrimPrefix(s, "\ufeff"))
annotations:
	for {
		s = strings.TrimSpace(s)
		if s == "" {
			break
		}
		last := s[len(s)-1]
		if last == '!' || last == '?' || last == '#' || last == '+' {
			s = s[:len(s)-1]
			continue
		}
		lower := strings.ToLower(s)
		switch {
		case strings.HasSuffix(lower, "e.p."):
			s = s[:len(s)-4]
		case strings.HasSuffix(lower, "e.p"):
			s = s[:len(s)-3]
		case strings.HasSuffix(lower, " ep"):
			s = s[:len(s)-3]
		default:
			break annotations
		}
	}
	s = sanDashReplacer.Replace(s)
	s = strings.ReplaceAll(s, "0-0-0", "O-O-O")
	s = strings.ReplaceAll(s, "0-0", "O-O")
	s = strings.ReplaceAll(s, "o-o-o", "O-O-O")
	s = strings.ReplaceAll(s, "o-o", "O-O")
	if s == "O-O" || s == "O-O-O" {
		return s
	}
	// Promotion without '=': a pawn move ends <file>[18][QRBN] where no
	// other SAN form ends in a piece letter after a rank-1/8 digit.
	if len(s) >= 3 && !strings.Contains(s, "=") {
		last := s[len(s)-1]
		second := s[len(s)-2]
		third := s[len(s)-3]
		isPromoLetter := last == 'Q' || last == 'R' || last == 'B' || last == 'N' ||
			last == 'q' || last == 'r' || last == 'b' || last == 'n'
		isFile := (third >= 'a' && third <= 'h') || (third >= 'A' && third <= 'H')
		if isPromoLetter && (second == '1' || second == '8') && isFile {
			s = s[:len(s)-1] + "=" + strings.ToUpper(s[len(s)-1:])
		}
	}
	// Letter-case normalization (see policy above).
	var b strings.Builder
	runes := []rune(s)
	for i, r := range runes {
		switch {
		case i == 0 && (r == 'n' || r == 'r' || r == 'q' || r == 'k'):
			r = r - 'a' + 'A'
		case i == 0 && r >= 'A' && r <= 'H' && r != 'B':
			r = r - 'A' + 'a'
		case i > 0 && runes[i-1] == '=' && r >= 'a' && r <= 'z':
			r = r - 'a' + 'A'
		case i > 0 && r >= 'A' && r <= 'H':
			r = r - 'A' + 'a'
		case r == 'X':
			r = 'x'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// isEPAnnotationToken reports a standalone "e.p." spelling that annotates
// the preceding en-passant capture in PGN movetext.
func isEPAnnotationToken(tok string) bool {
	switch strings.ToLower(strings.TrimSpace(tok)) {
	case "e.p.", "e.p", "ep":
		return true
	}
	return false
}

func findSANMove(p *Position, san string) (Move, bool) {
	want := normalizeSAN(san)
	legal := GenerateLegalMoves(p)
	for _, m := range legal {
		// MoveToSAN output is already in canonical form (that is what
		// normalizeSAN maps user input to), so for generated candidates
		// only the trailing check/mate suffix needs stripping — the full
		// normalizeSAN pass per candidate was pure allocation churn
		// (MINIPRO-9). The legal list is generated once and shared with
		// the disambiguation scan inside moveToSAN.
		candidate := moveToSAN(p, m, legal)
		for len(candidate) > 0 {
			last := candidate[len(candidate)-1]
			if last != '+' && last != '#' {
				break
			}
			candidate = candidate[:len(candidate)-1]
		}
		// One normalizeSAN quirk applies to canonical output: its
		// A–H lowercasing pass turns a promotion-to-bishop "=B" into
		// "=b" (the B exemption only covers the first rune). Mirror it
		// so "d8=B" still resolves exactly as before (MINIPRO-2
		// round-trip regression caught this).
		if strings.HasSuffix(candidate, "=B") {
			candidate = candidate[:len(candidate)-1] + "b"
		}
		if candidate == want {
			return m, true
		}
	}
	return Move{}, false
}

// ParseSAN resolves a SAN token against the legal moves of p. It accepts
// the tolerant spellings documented on normalizeSAN (0-0, e8Q, exd6 e.p.,
// Nf3!?, wrong or extra +/#, case variants except the significant B/b)
// and rejects ambiguous tokens, redundantly disambiguated tokens,
// canonically different disambiguation forms, and illegal moves. It never
// mutates p.
func ParseSAN(p *Position, san string) (Move, error) {
	if p == nil {
		return Move{}, fmt.Errorf("ParseSAN on nil position")
	}
	if m, ok := findSANMove(p, san); ok {
		return m, nil
	}
	return Move{}, fmt.Errorf("illegal SAN %q", san)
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
// If the input holds more than one game, only the first game is parsed
// (use ParsePGNAll for a whole database); parsing stops at the first
// result token. A leading UTF-8 BOM is tolerated.
func ParsePGN(pgn string) (PGNGame, error) {
	game := PGNGame{Tags: make(map[string]string), Moves: []Move{}, SANs: []string{}}
	if len(pgn) > maxPGNInputSize {
		return game, fmt.Errorf("PGN input too large: %d bytes exceeds %d byte limit", len(pgn), maxPGNInputSize)
	}
	pgn = strings.TrimPrefix(pgn, "\ufeff")
	if games := splitPGNGames(pgn); len(games) > 0 {
		pgn = games[0]
	}
	game.Annotations = retainPGNAnnotations(pgn)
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
		if pgnResultToken[tok] {
			break // first game ends at its result token
		}
		if strings.HasPrefix(tok, "%") || isPGNAnnotation(tok) || isEPAnnotationToken(tok) {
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
			ply := len(game.Moves) + 1
			moveNo, side := pgnPlyLocation(start, ply)
			return game, fmt.Errorf("illegal PGN move %q at ply %d (move %d, %s to move)", tok, ply, moveNo, side)
		}
		san := MoveToSAN(&pos, mv)
		game.Moves = append(game.Moves, mv)
		game.SANs = append(game.SANs, san)
		MakeMove(&pos, mv)
	}
	return game, nil
}

// ParsePGNAll parses every game in a PGN database text (see splitPGNGames
// for the splitting rules). The whole input is bounded by
// maxPGNDatabaseSize and each game by maxPGNInputSize; a malformed game
// aborts the whole parse with the game number in the error.
func ParsePGNAll(pgn string) ([]PGNGame, error) {
	if len(pgn) > maxPGNDatabaseSize {
		return nil, fmt.Errorf("PGN input too large: %d bytes exceeds %d byte limit", len(pgn), maxPGNDatabaseSize)
	}
	chunks := splitPGNGames(pgn)
	games := make([]PGNGame, 0, len(chunks))
	for i, chunk := range chunks {
		g, err := ParsePGN(chunk)
		if err != nil {
			return nil, fmt.Errorf("game %d: %w", i+1, err)
		}
		games = append(games, g)
	}
	return games, nil
}

// retainPGNAnnotations collects comments, NAGs and csl/cal tags by ply from
// the original movetext before the main line is stripped for replay.
func retainPGNAnnotations(pgn string) map[string]PGNAnnotation {
	out := map[string]PGNAnnotation{}
	body := pgnTagRE.ReplaceAllString(pgn, " ")
	ply := 0
	inComment := false
	commentDiscard := false // comment inside a variation: consume, never retain
	lineComment := false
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
	isDelim := func(ch byte) bool {
		switch ch {
		case ' ', '\t', '\r', '\n', '{', '}', '(', ')', '$', ';':
			return true
		}
		return false
	}
	for i := 0; i < len(body); {
		ch := body[i]
		if inComment {
			if ch == '}' {
				if !commentDiscard {
					flush()
				} else {
					comment.Reset()
				}
				inComment = false
				commentDiscard = false
			} else if !commentDiscard {
				comment.WriteByte(ch)
			}
			i++
			continue
		}
		if lineComment {
			if ch == '\n' {
				lineComment = false
			}
			i++
			continue
		}
		if variation > 0 {
			switch ch {
			case '{':
				inComment = true
				commentDiscard = true
				comment.Reset()
			case ';':
				lineComment = true
			case '(':
				variation++
			case ')':
				variation--
			}
			i++
			continue
		}
		switch ch {
		case '{':
			inComment = true
			commentDiscard = false
			comment.Reset()
			i++
		case ';':
			lineComment = true
			i++
		case '(':
			variation = 1
			i++
		case ')', '}':
			// Stray closer at top level: skip it. The previous scanner
			// produced a zero-length token here and spun forever
			// (MINIPRO-2 regression; hostile PGN must never hang).
			i++
		case '$':
			j := i + 1 // '$' itself is a delimiter; start past it
			for j < len(body) && !isDelim(body[j]) {
				j++
			}
			if ply >= 1 && j > i {
				key := fmt.Sprint(ply)
				entry := out[key]
				entry.NAGs = append(entry.NAGs, body[i:j])
				out[key] = entry
			}
			i = j
		case ' ', '\t', '\r', '\n':
			i++
		default:
			j := i
			for j < len(body) && !isDelim(body[j]) {
				j++
			}
			if j == i { // defensive progress guarantee
				i++
				continue
			}
			tok := body[i:j]
			if !pgnMoveNo.MatchString(tok) && !pgnResultToken[tok] && !pgnSuffix.MatchString(tok) && !isEPAnnotationToken(tok) {
				ply++
			}
			i = j
		}
	}
	if inComment && !commentDiscard {
		flush()
	}
	return out
}
