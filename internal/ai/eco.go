package ai

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math/rand"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// EcoEntry is one curated opening variation. Counts belong to this local
// reference corpus, never to a user or a private game record.
type EcoEntry struct {
	Code   string   `json:"code"`
	Name   string   `json:"name"`
	Moves  []string `json:"moves"`
	Weight int      `json:"weight"`
	Games  int      `json:"games"`
	White  int      `json:"white"`
	Draw   int      `json:"draw"`
	Black  int      `json:"black"`
}

type ecoDataset struct {
	Version int        `json:"version"`
	Source  string     `json:"source"`
	Entries []EcoEntry `json:"entries"`
}

//go:embed eco_data.json
var embeddedEcoDataset []byte

// ValidateEcoDataset checks coverage, deterministic ordering, legal UCI lines,
// unique codes and coherent public reference counts. Transposition aliases are
// resolved deterministically when the canonical index is built.
func ValidateEcoDataset(entries []EcoEntry) error {
	if len(entries) != 500 {
		return fmt.Errorf("ECO dataset has %d entries, want 500", len(entries))
	}
	seenCodes := make(map[string]bool)
	for i, line := range entries {
		wantCode := fmt.Sprintf("%c%02d", 'A'+i/100, i%100)
		if line.Code != wantCode {
			return fmt.Errorf("ECO entry %d has code %q, want %q in sorted A00-E99 order", i, line.Code, wantCode)
		}
		if seenCodes[line.Code] || line.Name == "" || line.Weight <= 0 || len(line.Moves) == 0 {
			return fmt.Errorf("invalid or duplicate ECO entry %s", line.Code)
		}
		seenCodes[line.Code] = true
		if line.Games <= 0 || line.White < 0 || line.Draw < 0 || line.Black < 0 || line.White+line.Draw+line.Black != line.Games {
			return fmt.Errorf("invalid reference counts for %s", line.Code)
		}
		p := chess.NewGame()
		for _, uci := range line.Moves {
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				return fmt.Errorf("%s (%s): illegal move %s in %s", line.Code, line.Name, uci, p.FEN())
			}
			chess.MakeMove(&p, mv)
		}
	}
	return nil
}

func loadEmbeddedEcoLines() []EcoEntry {
	var dataset ecoDataset
	if err := json.Unmarshal(embeddedEcoDataset, &dataset); err != nil {
		panic(fmt.Sprintf("embedded ECO dataset: %v", err))
	}
	if dataset.Version != 1 || dataset.Source == "" {
		panic("embedded ECO dataset has an unsupported schema")
	}
	if err := ValidateEcoDataset(dataset.Entries); err != nil {
		panic(fmt.Sprintf("embedded ECO dataset: %v", err))
	}
	return append([]EcoEntry(nil), dataset.Entries...)
}

// EcoLines is the validated go:embed A00-E99 reference dataset.
var EcoLines = loadEmbeddedEcoLines()

// EcoOpening is the compact metadata attached to game snapshots.
type EcoOpening struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type ecoMove struct {
	move                      chess.Move
	weight                    int
	games, white, draw, black int
	nextOpening               EcoOpening
	remaining                 int
}

type ecoNode struct {
	opening EcoOpening
	entry   EcoEntry
	moves   []ecoMove
}

var (
	ecoMu    sync.RWMutex
	ecoIndex = make(map[string]ecoNode)
	ecoRand  = rand.New(rand.NewSource(time.Now().UnixNano()))
	ecoOnce  sync.Once
)

// CanonicalOpeningKey hashes normalized board, side-to-move, live castling
// rights, legally capturable en-passant state and variant-specific state. Move
// counters are deliberately excluded so transpositions converge.
func CanonicalOpeningKey(fen string) string {
	p, err := chess.FromFEN(fen)
	if err != nil {
		return ""
	}
	variant := chess.NormalizeVariant(p.Variant)
	return variant + ":" + strconv.FormatUint(p.ComputeHash(), 16)
}

func openingKey(fen string) string { return CanonicalOpeningKey(fen) }

func buildEcoIndex() {
	finals := make(map[string]EcoEntry)
	for _, line := range EcoLines {
		p := chess.NewGame()
		for i, uci := range line.Moves {
			key := openingKey(p.FEN())
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				panic(fmt.Sprintf("validated ECO line %s became illegal", line.Code))
			}
			node := ecoIndex[key]
			merged := false
			for j := range node.moves {
				if node.moves[j].move == mv {
					node.moves[j].weight += line.Weight
					node.moves[j].games += line.Games
					node.moves[j].white += line.White
					node.moves[j].draw += line.Draw
					node.moves[j].black += line.Black
					if len(line.Moves)-i < node.moves[j].remaining ||
						(len(line.Moves)-i == node.moves[j].remaining && line.Code < node.moves[j].nextOpening.Code) {
						node.moves[j].remaining = len(line.Moves) - i
						node.moves[j].nextOpening = EcoOpening{Code: line.Code, Name: line.Name}
					}
					merged = true
					break
				}
			}
			if !merged {
				node.moves = append(node.moves, ecoMove{move: mv, weight: line.Weight,
					games: line.Games, white: line.White, draw: line.Draw, black: line.Black,
					nextOpening: EcoOpening{Code: line.Code, Name: line.Name}, remaining: len(line.Moves) - i})
			}
			ecoIndex[key] = node
			chess.MakeMove(&p, mv)
			if i == len(line.Moves)-1 {
				postKey := openingKey(p.FEN())
				current, exists := finals[postKey]
				if !exists || len(line.Moves) > len(current.Moves) ||
					(len(line.Moves) == len(current.Moves) && line.Code < current.Code) {
					finals[postKey] = line
				}
			}
		}
	}
	for key, line := range finals {
		node := ecoIndex[key]
		node.opening = EcoOpening{Code: line.Code, Name: line.Name}
		node.entry = line
		ecoIndex[key] = node
	}
	for key, node := range ecoIndex {
		sort.Slice(node.moves, func(i, j int) bool {
			if node.moves[i].move.From != node.moves[j].move.From {
				return node.moves[i].move.From < node.moves[j].move.From
			}
			if node.moves[i].move.To != node.moves[j].move.To {
				return node.moves[i].move.To < node.moves[j].move.To
			}
			return node.moves[i].move.Promo < node.moves[j].move.Promo
		})
		ecoIndex[key] = node
	}
}

func ensureEco() { ecoOnce.Do(buildEcoIndex) }

// OpeningReference is one immutable public lookup result. SourceKey identifies
// the normalized position, not any move-order string or stored game.
type OpeningReference struct {
	Opening   EcoOpening
	Found     bool
	SourceKey string
	Entry     EcoEntry
	Moves     []EcoMoveInfo
}

func ecoStandardPosition(pos *chess.Position) bool {
	return pos != nil && (pos.Variant == "" || pos.Variant == string(chess.VariantStandard))
}

func OpeningLookup(fen string) OpeningReference {
	pos, err := chess.FromFEN(fen)
	if err != nil || !ecoStandardPosition(&pos) {
		return OpeningReference{Moves: []EcoMoveInfo{}}
	}
	ensureEco()
	key := openingKey(fen)
	ecoMu.RLock()
	node, ok := ecoIndex[key]
	ecoMu.RUnlock()
	if !ok {
		return OpeningReference{SourceKey: key, Moves: []EcoMoveInfo{}}
	}
	return OpeningReference{Opening: node.opening, Found: node.opening.Code != "", SourceKey: key,
		Entry: node.entry, Moves: openingMovesFromNode(pos, node)}
}

// LookupOpening returns the deepest curated terminal variation whose canonical
// position matches the input, including matches reached by transposition.
func LookupOpening(fen string) (EcoOpening, bool) {
	ref := OpeningLookup(fen)
	return ref.Opening, ref.Found
}

// OpeningMove returns a weighted main-line reply and its opening metadata.
func OpeningMove(pos chess.Position, ply int) (chess.Move, EcoOpening, bool) {
	if !ecoStandardPosition(&pos) || ply > 10 {
		return chess.Move{}, EcoOpening{}, false
	}
	ensureEco()
	ecoMu.RLock()
	node, ok := ecoIndex[openingKey(pos.FEN())]
	ecoMu.RUnlock()
	if !ok || len(node.moves) == 0 {
		return chess.Move{}, node.opening, false
	}
	total := 0
	for _, candidate := range node.moves {
		total += candidate.weight
	}
	ecoMu.Lock()
	pick := ecoRand.Intn(total)
	ecoMu.Unlock()
	for _, candidate := range node.moves {
		pick -= candidate.weight
		if pick < 0 {
			return candidate.move, node.opening, true
		}
	}
	return node.moves[len(node.moves)-1].move, node.opening, true
}

type EcoMoveInfo struct {
	UCI       string `json:"uci"`
	SAN       string `json:"san"`
	Code      string `json:"code,omitempty"`
	Name      string `json:"name,omitempty"`
	Weight    int    `json:"weight"`
	SourceKey string `json:"sourceKey"`
	Games     int    `json:"games"`
	White     int    `json:"white"`
	Draw      int    `json:"draw"`
	Black     int    `json:"black"`
}

func openingMovesFromNode(pos chess.Position, node ecoNode) []EcoMoveInfo {
	out := make([]EcoMoveInfo, 0, len(node.moves))
	for _, candidate := range node.moves {
		uci := chess.SquareName(candidate.move.From) + chess.SquareName(candidate.move.To)
		if candidate.move.Promo != chess.Empty {
			uci += strings.ToLower(piecePromoLetter(candidate.move.Promo))
		}
		post := pos.Clone()
		chess.MakeMove(&post, candidate.move)
		postKey := openingKey(post.FEN())
		ecoMu.RLock()
		postNode := ecoIndex[postKey]
		ecoMu.RUnlock()
		opening := postNode.opening
		if opening.Code == "" {
			opening = candidate.nextOpening
		}
		out = append(out, EcoMoveInfo{UCI: uci, SAN: chess.MoveToSAN(&pos, candidate.move),
			Code: opening.Code, Name: opening.Name, Weight: candidate.weight, SourceKey: postKey,
			Games: candidate.games, White: candidate.white, Draw: candidate.draw, Black: candidate.black})
	}
	return out
}

// OpeningMoves returns legal curated continuations in deterministic order.
func OpeningMoves(fen string) []EcoMoveInfo {
	ref := OpeningLookup(fen)
	if ref.Moves == nil {
		return []EcoMoveInfo{}
	}
	return ref.Moves
}

func piecePromoLetter(p chess.Piece) string {
	switch p {
	case chess.Queen:
		return "q"
	case chess.Rook:
		return "r"
	case chess.Bishop:
		return "b"
	case chess.Knight:
		return "n"
	}
	return ""
}

// EcoSize exposes dataset size for diagnostics/tests.
func EcoSize() int { return len(EcoLines) }
