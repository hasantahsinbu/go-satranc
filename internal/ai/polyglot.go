package ai

import (
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"go-satranc/internal/chess"
)

//go:embed book_default.bin
var embeddedPolyglotBytes []byte

// PolyglotEntry is one 16-byte Polyglot book record.
type PolyglotEntry struct {
	Key    uint64
	Move   uint16
	Weight uint16
	Learn  uint32
}

const polyglotEntrySize = 16

// PolyglotBook is an immutable, sorted Polyglot book. All lookups use a binary
// search over the key range, so concurrent searches only ever read slices.
type PolyglotBook struct {
	entries []PolyglotEntry
	source  string
	path    string
}

// Len reports the number of entries in the book.
func (b *PolyglotBook) Len() int {
	if b == nil {
		return 0
	}
	return len(b.entries)
}

// Entries returns a copy of the raw entries (used by tests and diagnostics).
func (b *PolyglotBook) Entries() []PolyglotEntry {
	if b == nil {
		return nil
	}
	out := make([]PolyglotEntry, len(b.entries))
	copy(out, b.entries)
	return out
}

// LoadPolyglot reads a Polyglot .bin file. The file size must be a multiple of
// 16 bytes and contain at least one entry; anything else is rejected so a
// corrupt external book cannot silently disable opening theory.
func LoadPolyglot(path string) (*PolyglotBook, error) {
	data, err := os.ReadFile(path) // #nosec G703 -- path is operator-configured (env/CLI), never request input
	if err != nil {
		return nil, err
	}
	return parsePolyglot(data, "external", path)
}

func parsePolyglot(data []byte, source, path string) (*PolyglotBook, error) {
	if len(data) == 0 {
		return nil, errors.New("polyglot book is empty")
	}
	if len(data)%polyglotEntrySize != 0 {
		return nil, fmt.Errorf("polyglot book size %d is not a multiple of %d", len(data), polyglotEntrySize)
	}
	entries := make([]PolyglotEntry, 0, len(data)/polyglotEntrySize)
	for off := 0; off+polyglotEntrySize <= len(data); off += polyglotEntrySize {
		chunk := data[off : off+polyglotEntrySize]
		entries = append(entries, PolyglotEntry{
			Key:    binary.BigEndian.Uint64(chunk[0:8]),
			Move:   binary.BigEndian.Uint16(chunk[8:10]),
			Weight: binary.BigEndian.Uint16(chunk[10:12]),
			Learn:  binary.BigEndian.Uint32(chunk[12:16]),
		})
	}
	sort.SliceStable(entries, func(i, j int) bool {
		if entries[i].Key != entries[j].Key {
			return entries[i].Key < entries[j].Key
		}
		return entries[i].Move < entries[j].Move
	})
	return &PolyglotBook{entries: entries, source: source, path: path}, nil
}

// find returns the entries for key. The returned slice aliases the immutable
// book storage and must not be modified.
func (b *PolyglotBook) find(key uint64) []PolyglotEntry {
	if b == nil || len(b.entries) == 0 {
		return nil
	}
	lo := sort.Search(len(b.entries), func(i int) bool { return b.entries[i].Key >= key })
	if lo >= len(b.entries) || b.entries[lo].Key != key {
		return nil
	}
	hi := lo
	for hi < len(b.entries) && b.entries[hi].Key == key {
		hi++
	}
	return b.entries[lo:hi]
}

var (
	bookConfigMu    sync.RWMutex
	activeBook      *PolyglotBook
	activeBookEnv   string
	bookFeatureOn   = true
	embeddedOnce    sync.Once
	embeddedParsed  *PolyglotBook
	embeddedErr     error
	bookLoadFailure error
)

func embeddedBook() *PolyglotBook {
	embeddedOnce.Do(func() {
		embeddedParsed, embeddedErr = parsePolyglot(embeddedPolyglotBytes, "embedded", "")
	})
	return embeddedParsed
}

func init() {
	activeBook = embeddedBook()
	if activeBook == nil {
		bookLoadFailure = embeddedErr
	}
	if path := os.Getenv("GO_SATRANC_BOOK"); path != "" {
		if err := SetOpeningBook(path); err != nil {
			// Diagnostics only ever go to stderr, never stdout (UCI purity).
			fmt.Fprintf(os.Stderr, "go-satranc: opening book %q: %v; using embedded book\n", path, err)
		}
	}
}

// SetOpeningBook installs an external Polyglot file. An empty path restores
// the embedded default. On failure the embedded book remains active and the
// error is returned so callers can report it without crashing.
func SetOpeningBook(path string) error {
	if path == "" {
		bookConfigMu.Lock()
		activeBook = embeddedBook()
		activeBookEnv = ""
		if activeBook == nil {
			bookLoadFailure = embeddedErr
		} else {
			bookLoadFailure = nil
		}
		bookConfigMu.Unlock()
		return embeddedErr
	}
	book, err := LoadPolyglot(path)
	if err != nil {
		bookConfigMu.Lock()
		activeBook = embeddedBook()
		activeBookEnv = ""
		bookLoadFailure = err
		bookConfigMu.Unlock()
		return err
	}
	bookConfigMu.Lock()
	activeBook = book
	activeBookEnv = path
	bookLoadFailure = nil
	bookConfigMu.Unlock()
	return nil
}

// SetBookEnabled enables or disables every opening-book source process-wide.
func SetBookEnabled(enabled bool) {
	bookConfigMu.Lock()
	bookFeatureOn = enabled
	bookConfigMu.Unlock()
}

// BookEnabled reports the process-wide opening-book switch.
func BookEnabled() bool {
	bookConfigMu.RLock()
	defer bookConfigMu.RUnlock()
	return bookFeatureOn
}

// BookInfo is the documented snapshot returned by OpeningBookInfo.
type BookInfo struct {
	Source  string `json:"source"`
	Path    string `json:"path,omitempty"`
	Entries int    `json:"entries"`
	Enabled bool   `json:"enabled"`
	Found   bool   `json:"found"`
}

// OpeningBookInfo reports the active book source, entry count and switch. Path
// is reduced to a basename so configuration dumps never leak directory names.
func OpeningBookInfo() BookInfo {
	bookConfigMu.RLock()
	defer bookConfigMu.RUnlock()
	info := BookInfo{Source: "none", Enabled: bookFeatureOn}
	if activeBook != nil {
		info.Source = activeBook.source
		info.Entries = len(activeBook.entries)
		info.Found = len(activeBook.entries) > 0
	}
	if activeBookEnv != "" {
		info.Path = filepath.Base(activeBookEnv)
	}
	if info.Source == "" {
		info.Source = "none"
	}
	return info
}

func activePolyglot() *PolyglotBook {
	bookConfigMu.RLock()
	defer bookConfigMu.RUnlock()
	return activeBook
}

// PolyglotHash computes the canonical Polyglot Zobrist key for a standard
// chess position. It returns ok=false for variants with different semantics or
// for positions where the engine's extra state cannot be represented.
func PolyglotHash(p chess.Position) (uint64, bool) {
	if p.Variant != "" && p.Variant != string(chess.VariantStandard) {
		return 0, false
	}
	if p.IsChess960() || p.IsCrazyhouse() {
		return 0, false
	}
	for c := 0; c < 2; c++ {
		for t := 0; t < 6; t++ {
			if p.Pockets[c][t] != 0 {
				return 0, false
			}
		}
	}
	if p.WhiteChecks != 0 || p.BlackChecks != 0 {
		return 0, false
	}
	for _, promoted := range p.Promoted {
		if promoted {
			return 0, false
		}
	}
	var h uint64
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty {
			continue
		}
		pt := int(chess.PieceType(pc))
		if pt < 1 || pt > 6 {
			continue
		}
		color := 0 // black first in the canonical table
		if pc > 0 {
			color = 1
		}
		file := int(sq) & 7
		rank := int(sq) >> 4
		h ^= polyglotRandom[64*((pt-1)*2+color)+rank*8+file]
	}
	if p.Castling&chess.CastleWK != 0 {
		h ^= polyglotRandom[768]
	}
	if p.Castling&chess.CastleWQ != 0 {
		h ^= polyglotRandom[769]
	}
	if p.Castling&chess.CastleBK != 0 {
		h ^= polyglotRandom[770]
	}
	if p.Castling&chess.CastleBQ != 0 {
		h ^= polyglotRandom[771]
	}
	if p.STM == chess.White {
		h ^= polyglotRandom[780]
	}
	if p.EP.Valid() && polyglotLegalEnPassant(&p) {
		h ^= polyglotRandom[772+(int(p.EP)&7)]
	}
	return h, true
}

// polyglotLegalEnPassant reports whether a fully legal en-passant capture
// exists. Polyglot books hash the EP file only when the capture is actually
// available; pins and occupied targets are therefore respected.
func polyglotLegalEnPassant(p *chess.Position) bool {
	for _, m := range chess.GenerateLegalMoves(p) {
		if m.Flags.Has(chess.FlagEnPassant) {
			return true
		}
	}
	return false
}

var polyglotPromoByCode = [5]chess.Piece{chess.Empty, chess.Knight, chess.Bishop, chess.Rook, chess.Queen}

func polyglotPromoCode(pc chess.Piece) (uint16, bool) {
	switch chess.PieceType(pc) {
	case chess.Empty:
		return 0, true
	case chess.Knight:
		return 1, true
	case chess.Bishop:
		return 2, true
	case chess.Rook:
		return 3, true
	case chess.Queen:
		return 4, true
	}
	return 0, false
}

// EncodePolyglotMove converts an engine move into the 16-bit Polyglot encoding.
// Castling is encoded as king-to-rook (e1h1/e1a1/e8h8/e8a8).
func EncodePolyglotMove(p *chess.Position, m chess.Move) (uint16, bool) {
	fromFile, fromRank := int(m.From)&7, int(m.From)>>4
	toFile, toRank := int(m.To)&7, int(m.To)>>4
	if m.Flags.Has(chess.FlagCastleK) || m.Flags.Has(chess.FlagCastleQ) {
		ci := colorIndex(p.STM)
		side := 1 // queenside index in RookFrom
		toFile = 0
		if m.Flags.Has(chess.FlagCastleK) {
			side = 0
			toFile = 7
		}
		if p.IsChess960() && p.RookFrom[ci][side].Valid() {
			toFile = int(p.RookFrom[ci][side]) & 7
			toRank = int(p.RookFrom[ci][side]) >> 4
		}
	}
	promo, ok := polyglotPromoCode(m.Promo)
	if !ok {
		return 0, false
	}
	raw := uint16(toFile&7) | uint16(toRank&7)<<3 | uint16(fromFile&7)<<6 | uint16(fromRank&7)<<9 | promo<<12
	return raw, true
}

// DecodePolyglotMove validates a raw Polyglot move against the legal moves of
// p and returns the engine representation. It understands Polyglot castling
// (king-to-rook) and promotion codes 1=N, 2=B, 3=R, 4=Q.
func DecodePolyglotMove(p *chess.Position, raw uint16) (chess.Move, bool) {
	toFile := int(raw) & 7
	toRank := (int(raw) >> 3) & 7
	fromFile := (int(raw) >> 6) & 7
	fromRank := (int(raw) >> 9) & 7
	promoCode := (int(raw) >> 12) & 7
	if promoCode > 4 {
		return chess.Move{}, false
	}
	promo := polyglotPromoByCode[promoCode]
	from := chess.Square(fromRank*16 + fromFile)
	to := chess.Square(toRank*16 + toFile)
	legal := chess.GenerateLegalMoves(p)
	// Castling first: Polyglot names the rook square, not the king's target.
	for _, m := range legal {
		if !m.Flags.Has(chess.FlagCastleK) && !m.Flags.Has(chess.FlagCastleQ) {
			continue
		}
		if m.From != from || promoCode != 0 {
			continue
		}
		side := 1
		rookFile := 0
		if m.Flags.Has(chess.FlagCastleK) {
			side = 0
			rookFile = 7
		}
		rook := chess.Square(fromRank*16 + rookFile)
		ci := colorIndex(p.STM)
		if p.IsChess960() && p.RookFrom[ci][side].Valid() {
			rook = p.RookFrom[ci][side]
		}
		if rook == to || m.To == to {
			return m, true
		}
	}
	for _, m := range legal {
		if m.From != from || m.To != to {
			continue
		}
		if m.Flags.Has(chess.FlagCastleK) || m.Flags.Has(chess.FlagCastleQ) {
			continue
		}
		if m.Promo == promo {
			return m, true
		}
	}
	return chess.Move{}, false
}

// BookMoveInfo describes one legal, weighted book candidate.
type BookMoveInfo struct {
	Move        chess.Move `json:"-"`
	UCI         string     `json:"uci"`
	SAN         string     `json:"san"`
	Weight      int        `json:"weight"`
	Probability float64    `json:"probability"`
	Source      string     `json:"source"`
}

// BookMoves lists the legal weighted candidates for p from the active book.
// Entries with weight 0, illegal moves and unsupported variants are skipped.
func BookMoves(p chess.Position) []BookMoveInfo {
	book := activePolyglot()
	bookConfigMu.RLock()
	enabled := bookFeatureOn
	bookConfigMu.RUnlock()
	if !enabled || book == nil {
		return nil
	}
	key, ok := PolyglotHash(p)
	if !ok {
		return nil
	}
	entries := book.find(key)
	if len(entries) == 0 {
		return nil
	}
	type valid struct {
		move   chess.Move
		weight int
	}
	validEntries := make([]valid, 0, len(entries))
	total := 0
	for _, e := range entries {
		if e.Weight == 0 {
			continue
		}
		mv, ok := DecodePolyglotMove(&p, e.Move)
		if !ok {
			continue
		}
		validEntries = append(validEntries, valid{move: mv, weight: int(e.Weight)})
		total += int(e.Weight)
	}
	if total <= 0 {
		return nil
	}
	out := make([]BookMoveInfo, 0, len(validEntries))
	for _, v := range validEntries {
		out = append(out, BookMoveInfo{
			Move: v.move, UCI: moveUCI(v.move), SAN: chess.MoveToSAN(&p, v.move),
			Weight: v.weight, Probability: float64(v.weight) / float64(total),
			Source: book.source,
		})
	}
	return out
}

// polyglotBookMove performs a weighted selection over the active book. Legal
// decoding is mandatory; a corrupt entry is skipped rather than panicking.
func polyglotBookMove(p chess.Position, history map[uint64]int) (chess.Move, bool) {
	choices := BookMoves(p)
	if len(choices) == 0 {
		return chess.Move{}, false
	}
	weights := make([]int, len(choices))
	total := 0
	working := p.Clone()
	for i, c := range choices {
		w := c.Weight
		if history != nil {
			u := chess.MakeMove(&working, c.Move)
			repeats := history[working.Hash]
			chess.UnmakeMove(&working, c.Move, u)
			for j := 0; j < repeats && w > 1; j++ {
				w = w * 3 / 4
			}
		}
		if w < 1 {
			w = 1
		}
		weights[i] = w
		total += w
	}
	if total <= 0 {
		return chess.Move{}, false
	}
	bookMu.Lock()
	pick := bookRand.Intn(total)
	bookMu.Unlock()
	for i, w := range weights {
		pick -= w
		if pick < 0 {
			return choices[i].Move, true
		}
	}
	return choices[len(choices)-1].Move, true
}

// BuildDefaultBook converts DefaultBookLines into deterministic Polyglot bytes.
// Entries are deduplicated by (key, move), weights are summed, and the result
// is sorted by key for binary search.
func BuildDefaultBook() ([]byte, error) {
	type accum struct {
		weight int
		learn  uint32
	}
	byKey := make(map[uint64]map[uint16]*accum)
	for _, line := range DefaultBookLines() {
		p := chess.NewGame()
		weight := line.Weight
		if weight <= 0 {
			weight = 1
		}
		for _, uci := range line.Moves {
			mv, ok := findUCIMove(&p, uci)
			if !ok {
				return nil, fmt.Errorf("default book line %v: move %s is illegal in %s", line.Moves, uci, p.FEN())
			}
			key, ok := PolyglotHash(p)
			if !ok {
				return nil, fmt.Errorf("default book line %v: unsupported position %s", line.Moves, p.FEN())
			}
			raw, ok := EncodePolyglotMove(&p, mv)
			if !ok {
				return nil, fmt.Errorf("default book line %v: cannot encode %s", line.Moves, uci)
			}
			m := byKey[key]
			if m == nil {
				m = make(map[uint16]*accum)
				byKey[key] = m
			}
			a := m[raw]
			if a == nil {
				a = &accum{}
				m[raw] = a
			}
			a.weight += weight
			chess.MakeMove(&p, mv)
		}
	}
	keys := make([]uint64, 0, len(byKey))
	for key := range byKey {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
	out := make([]byte, 0, len(keys)*polyglotEntrySize)
	for _, key := range keys {
		moves := byKey[key]
		rawMoves := make([]int, 0, len(moves))
		for raw := range moves {
			rawMoves = append(rawMoves, int(raw))
		}
		sort.Ints(rawMoves)
		for _, raw := range rawMoves {
			var buf [polyglotEntrySize]byte
			binary.BigEndian.PutUint64(buf[0:8], key)
			binary.BigEndian.PutUint16(buf[8:10], uint16(raw))
			w := moves[uint16(raw)].weight
			if w > 0xffff {
				w = 0xffff
			}
			binary.BigEndian.PutUint16(buf[10:12], uint16(w))
			binary.BigEndian.PutUint32(buf[12:16], moves[uint16(raw)].learn)
			out = append(out, buf[:]...)
		}
	}
	return out, nil
}
