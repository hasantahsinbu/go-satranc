package custom

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// VariantSpec is the canonical, data-only description of a custom variant.
// Movement is declarative; no code or script is ever accepted.
type VariantSpec struct {
	SchemaVersion  int            `json:"schemaVersion"`
	Name           string         `json:"name"`
	Board          BoardSpec      `json:"board"`
	Pieces         []PieceSpec    `json:"pieces"`
	StartFEN       string         `json:"startFEN"`
	WinConditions  []WinCondition `json:"winConditions"`
	DrawConditions []DrawCond     `json:"drawConditions"`
	Castling       CastlingSpec   `json:"castling"`
	Promotion      PromotionSpec  `json:"promotion"`
	Drop           bool           `json:"drop"`
}

type BoardSpec struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

type MoveDescriptor struct {
	Kind     string   `json:"kind"`
	Dirs     []string `json:"dirs,omitempty"`
	Offsets  [][2]int `json:"offsets,omitempty"`
	MaxSteps int      `json:"maxSteps,omitempty"`
}

type PieceSpec struct {
	Code     string           `json:"code"`
	Name     string           `json:"name"`
	Movement []MoveDescriptor `json:"movement"`
	Value    int              `json:"value"`
}

type WinCondition struct {
	Type    string   `json:"type"`
	Count   int      `json:"count,omitempty"`
	Squares []string `json:"squares,omitempty"`
}

type DrawCond struct {
	Type  string `json:"type"`
	Limit int    `json:"limit,omitempty"`
}

type CastlingSpec struct {
	Enabled bool `json:"enabled"`
}

type PromotionSpec struct {
	Enabled bool     `json:"enabled"`
	Ranks   []int    `json:"ranks"`
	Pieces  []string `json:"pieces"`
}

const (
	maxShareEncoded = 24 * 1024
	maxShareDecoded = 16 * 1024
)

var allowedWins = map[string]bool{
	"checkmate": true, "kingOfTheHill": true, "threeCheck": true,
	"materialLoss": true, "bareKing": true,
}

var allowedDraws = map[string]bool{
	"stalemate": true, "insufficientMaterial": true, "fiftyMove": true,
	"threefoldRepetition": true, "moveLimit": true,
}

// ValidateSpec strictly validates a variant and returns its runtime rules.
// Unknown fields, duplicate descriptors and anything unsafe are errors.
func ValidateSpec(spec *VariantSpec) (*Rules, error) {
	if spec == nil {
		return nil, errors.New("empty variant")
	}
	if spec.SchemaVersion != 1 {
		return nil, fmt.Errorf("unsupported schemaVersion %d", spec.SchemaVersion)
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(spec.Name)); n < 1 || n > 80 {
		return nil, errors.New("name must be 1..80 characters")
	}
	w, h := spec.Board.Width, spec.Board.Height
	if w < 6 || w > 10 || h < 6 || h > 10 || w*h > 100 {
		return nil, fmt.Errorf("board must be 6..10 x 6..10 with at most 100 squares, got %dx%d", w, h)
	}
	rules := &Rules{Width: w, Height: h, Pieces: make(map[string]PieceDef),
		StartFEN: spec.StartFEN, Castling: spec.Castling.Enabled, Drop: spec.Drop}
	if spec.Drop {
		return nil, errors.New("drop variants are not supported in v1")
	}
	seenCodes := map[string]bool{}
	for _, ps := range spec.Pieces {
		code := strings.ToUpper(strings.TrimSpace(ps.Code))
		if len(code) != 1 || code[0] < 'A' || code[0] > 'Z' {
			return nil, fmt.Errorf("piece code %q must be one ASCII letter", ps.Code)
		}
		if IsStandardCode(code) {
			return nil, fmt.Errorf("standard piece %q may not be redefined", code)
		}
		if !IsFairyCode(code) {
			return nil, fmt.Errorf("unknown fairy code %q", code)
		}
		if seenCodes[code] {
			return nil, fmt.Errorf("duplicate piece code %q", code)
		}
		seenCodes[code] = true
		if strings.TrimSpace(ps.Name) == "" || utf8.RuneCountInString(ps.Name) > 40 {
			return nil, fmt.Errorf("piece %q name must be 1..40 characters", code)
		}
		if ps.Value < 0 || ps.Value > 5000 {
			return nil, fmt.Errorf("piece %q value out of range", code)
		}
		def := PieceDef{Code: code, Name: ps.Name, Value: ps.Value}
		if len(ps.Movement) == 0 {
			def.Movement = CanonicalPiece(KindForCodeMust(code)).Movement
		} else {
			seenDesc := map[string]bool{}
			for _, md := range ps.Movement {
				if md.MaxSteps < 0 || md.MaxSteps > 10 {
					return nil, fmt.Errorf("piece %q maxSteps out of range", code)
				}
				switch md.Kind {
				case "leaper":
					if len(md.Offsets) == 0 || len(md.Offsets) > 32 {
						return nil, fmt.Errorf("piece %q leaper needs 1..32 offsets", code)
					}
					for _, off := range md.Offsets {
						if off[0] == 0 && off[1] == 0 {
							return nil, fmt.Errorf("piece %q has zero leaper offset", code)
						}
						if off[0] < -9 || off[0] > 9 || off[1] < -9 || off[1] > 9 {
							return nil, fmt.Errorf("piece %q leaper offset out of range", code)
						}
						def.Movement.Leapers = append(def.Movement.Leapers, Offset{DF: off[0], DR: off[1]})
					}
				case "rider":
					if len(md.Dirs) == 0 {
						md.Dirs = []string{"all"}
					}
					for _, dir := range md.Dirs {
						if dir != "ortho" && dir != "diag" && dir != "all" {
							return nil, fmt.Errorf("piece %q has invalid rider direction %q", code, dir)
						}
						key := "r:" + dir
						if seenDesc[key] {
							return nil, fmt.Errorf("piece %q has duplicate rider descriptor", code)
						}
						seenDesc[key] = true
						def.Movement.Riders = append(def.Movement.Riders, dir)
					}
				case "nightrider":
					if seenDesc["nightrider"] {
						return nil, fmt.Errorf("piece %q has duplicate nightrider descriptor", code)
					}
					seenDesc["nightrider"] = true
					def.Movement.Nightrider = true
				case "hopper":
					return nil, errors.New("hopper is not implemented in v1")
				default:
					return nil, fmt.Errorf("piece %q has unknown movement kind %q", code, md.Kind)
				}
			}
		}
		rules.Pieces[code] = def
	}
	if spec.StartFEN == "" || len(spec.StartFEN) > 200 {
		return nil, errors.New("startFEN is required and must be at most 200 bytes")
	}
	start, err := FromFEN(spec.StartFEN, w, h)
	if err != nil {
		return nil, fmt.Errorf("startFEN: %w", err)
	}
	if !startIsLegalForRules(&start, rules) {
		return nil, errors.New("side not to move is in check under the declared fairy rules")
	}
	if len(spec.WinConditions) == 0 {
		return nil, errors.New("at least one win condition is required")
	}
	seenWin := map[string]bool{}
	for _, cond := range spec.WinConditions {
		if !allowedWins[cond.Type] {
			return nil, fmt.Errorf("unknown win condition %q", cond.Type)
		}
		if seenWin[cond.Type] {
			return nil, fmt.Errorf("duplicate win condition %q", cond.Type)
		}
		seenWin[cond.Type] = true
		switch cond.Type {
		case "kingOfTheHill":
			if len(cond.Squares) == 0 || len(cond.Squares) > 16 {
				return nil, errors.New("kingOfTheHill needs 1..16 squares")
			}
			for _, name := range cond.Squares {
				if _, ok := ParseSquare(name, w, h); !ok {
					return nil, fmt.Errorf("invalid kingOfTheHill square %q", name)
				}
			}
		case "threeCheck":
			if cond.Count < 1 || cond.Count > 10 {
				return nil, errors.New("threeCheck count must be 1..10")
			}
		}
		rules.WinConditions = append(rules.WinConditions, cond.Type)
		rules.WinSpecs = append(rules.WinSpecs, cond)
	}
	seenDraw := map[string]bool{}
	for _, cond := range spec.DrawConditions {
		if !allowedDraws[cond.Type] {
			return nil, fmt.Errorf("unknown draw condition %q", cond.Type)
		}
		if seenDraw[cond.Type] {
			return nil, fmt.Errorf("duplicate draw condition %q", cond.Type)
		}
		seenDraw[cond.Type] = true
		if cond.Type == "moveLimit" && (cond.Limit < 1 || cond.Limit > 10000) {
			return nil, errors.New("moveLimit requires 1..10000")
		}
		rules.DrawConditions = append(rules.DrawConditions, cond.Type)
		rules.DrawSpecs = append(rules.DrawSpecs, cond)
	}
	if spec.Promotion.Enabled {
		if len(spec.Promotion.Ranks) == 0 || len(spec.Promotion.Ranks) > 2 {
			return nil, errors.New("promotion needs 1..2 ranks")
		}
		seenRanks := map[int]bool{}
		for _, rank := range spec.Promotion.Ranks {
			if rank < 1 || rank > h {
				return nil, fmt.Errorf("promotion rank %d out of range", rank)
			}
			zero := rank - 1
			if seenRanks[zero] {
				return nil, fmt.Errorf("duplicate promotion rank %d", rank)
			}
			seenRanks[zero] = true
			rules.PromotionRanks = append(rules.PromotionRanks, zero)
		}
		if len(spec.Promotion.Pieces) == 0 || len(spec.Promotion.Pieces) > 8 {
			return nil, errors.New("promotion needs 1..8 pieces")
		}
		seenPromo := map[Kind]bool{}
		for _, code := range spec.Promotion.Pieces {
			k, ok := KindForCode(strings.ToUpper(code))
			if !ok || k == Pawn || k == King || k == Empty {
				return nil, fmt.Errorf("invalid promotion piece %q", code)
			}
			if seenPromo[k] {
				return nil, fmt.Errorf("duplicate promotion piece %q", code)
			}
			seenPromo[k] = true
			rules.Promotion = append(rules.Promotion, k)
		}
	}
	return rules, nil
}

func startIsLegalForRules(p *Position, rules *Rules) bool {
	// Re-parse with the fairy rules so a custom rider cannot attack the side
	// that just moved; FromFEN's structural pass used canonical geometry only.
	them := p.STM.Opponent()
	ksq := p.KingSq[them.Index()]
	return !IsAttacked(p, ksq, p.STM, rules)
}

// KindForCodeMust is used only after a code has passed IsFairyCode.
func KindForCodeMust(code string) Kind {
	k, _ := KindForCode(code)
	return k
}

// CanonicalJSON validates and returns the canonical JSON representation.
func CanonicalJSON(spec *VariantSpec) (string, error) {
	if _, err := ValidateSpec(spec); err != nil {
		return "", err
	}
	norm := *spec
	norm.Name = strings.TrimSpace(norm.Name)
	norm.Pieces = append([]PieceSpec(nil), spec.Pieces...)
	for i := range norm.Pieces {
		norm.Pieces[i].Code = strings.ToUpper(strings.TrimSpace(norm.Pieces[i].Code))
		norm.Pieces[i].Name = strings.TrimSpace(norm.Pieces[i].Name)
		for j := range norm.Pieces[i].Movement {
			md := &norm.Pieces[i].Movement[j]
			if md.Kind == "rider" {
				sort.Strings(md.Dirs)
			}
			if md.Kind == "leaper" {
				sort.Slice(md.Offsets, func(a, b int) bool {
					if md.Offsets[a][0] == md.Offsets[b][0] {
						return md.Offsets[a][1] < md.Offsets[b][1]
					}
					return md.Offsets[a][0] < md.Offsets[b][0]
				})
			}
		}
		if len(norm.Pieces[i].Movement) == 0 {
			norm.Pieces[i].Movement = nil
		}
	}
	sort.Slice(norm.Pieces, func(i, j int) bool { return norm.Pieces[i].Code < norm.Pieces[j].Code })
	data, err := json.Marshal(norm)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// ShareCode returns the versioned, checksummed URL-safe share code.
func ShareCode(canonical string) string {
	sum := sha256.Sum256([]byte("v1|" + canonical))
	check := hex.EncodeToString(sum[:])[:12]
	return "v1." + base64.RawURLEncoding.EncodeToString([]byte(canonical)) + "." + check
}

// DecodeShareCode decodes and re-validates a share code. It rejects bad
// versions, checksums, base64, oversized output and trailing bytes.
func DecodeShareCode(code string) (*VariantSpec, string, error) {
	code = strings.TrimSpace(code)
	if len(code) > maxShareEncoded {
		return nil, "", errors.New("share code too long")
	}
	parts := strings.Split(code, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return nil, "", errors.New("invalid share code version or shape")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(raw) == 0 || len(raw) > maxShareDecoded {
		return nil, "", errors.New("invalid share code payload")
	}
	sum := sha256.Sum256([]byte("v1|" + string(raw)))
	if hex.EncodeToString(sum[:])[:12] != parts[2] {
		return nil, "", errors.New("share code checksum mismatch")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var spec VariantSpec
	if err := dec.Decode(&spec); err != nil {
		return nil, "", fmt.Errorf("share code JSON: %w", err)
	}
	if dec.More() {
		return nil, "", errors.New("share code has trailing data")
	}
	canonical, err := CanonicalJSON(&spec)
	if err != nil {
		return nil, "", err
	}
	return &spec, canonical, nil
}

// ParseSpec strictly decodes a JSON variant payload.
func ParseSpec(raw []byte) (*VariantSpec, string, error) {
	if len(raw) == 0 || len(raw) > maxShareDecoded {
		return nil, "", errors.New("variant JSON is empty or too large")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var spec VariantSpec
	if err := dec.Decode(&spec); err != nil {
		return nil, "", err
	}
	if dec.More() {
		return nil, "", errors.New("trailing JSON")
	}
	canonical, err := CanonicalJSON(&spec)
	if err != nil {
		return nil, "", err
	}
	return &spec, canonical, nil
}

// RulesFromSpec is a small convenience wrapper.
func RulesFromSpec(spec *VariantSpec) (*Rules, error) { return ValidateSpec(spec) }
