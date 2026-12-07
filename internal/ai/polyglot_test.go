package ai

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"go-satranc/internal/chess"
)

func polyglotTestPosition(t *testing.T, fen string) chess.Position {
	t.Helper()
	p, err := chess.FromFEN(fen)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	return p
}

func TestPolyglotKnownHashVectors(t *testing.T) {
	p := chess.NewGame()
	hashOf := func(label string) uint64 {
		t.Helper()
		h, ok := PolyglotHash(p)
		if !ok {
			t.Fatalf("%s: PolyglotHash unsupported", label)
		}
		return h
	}
	if got := hashOf("start"); got != 0x463b96181691fc9c {
		t.Fatalf("start hash = 0x%016x", got)
	}
	applyUCI(t, &p, "e2e4")
	if got := hashOf("after e4"); got != 0x823c9b50fd114196 {
		t.Fatalf("after e4 = 0x%016x", got)
	}
	applyUCI(t, &p, "d7d5")
	if got := hashOf("after e4 d5"); got != 0x0756b94461c50fb0 {
		t.Fatalf("after e4 d5 = 0x%016x", got)
	}
	// The published 0x662fafb965db29d4 vector belongs to 1.e4 d5 2.e5, not
	// 2.exd5; this is a well-known documentation typo. Both canonical values
	// are asserted against the published Polyglot table.
	applyUCI(t, &p, "e4e5")
	if got := hashOf("after e4 d5 e5"); got != 0x662fafb965db29d4 {
		t.Fatalf("after e4 d5 e5 = 0x%016x", got)
	}

	// 1.e4 d5 2.exd5 independently verified against the canonical hasher.
	d5 := chess.NewGame()
	applyUCI(t, &d5, "e2e4")
	applyUCI(t, &d5, "d7d5")
	applyUCI(t, &d5, "e4d5")
	h, ok := PolyglotHash(d5)
	if !ok {
		t.Fatal("exd5 hash unsupported")
	}
	if h != 0x2089b309bbaa4db6 {
		t.Fatalf("after e4 d5 exd5 = 0x%016x", h)
	}
}

func TestPolyglotHashCastlingAndEnPassant(t *testing.T) {
	start := chess.NewGame()
	noCastle := start
	noCastle.Castling = 0
	h1, _ := PolyglotHash(start)
	h2, _ := PolyglotHash(noCastle)
	if h1 == h2 {
		t.Fatal("castling rights do not affect the Polyglot key")
	}

	// A double push that no pawn can capture must not hash the EP file.
	noCapture := polyglotTestPosition(t, "4k3/8/8/8/8/8/8/4K3 b - - 0 1")
	withEP := noCapture
	withEP.EP = chess.ParseSquare("d6")
	a, _ := PolyglotHash(noCapture)
	b, _ := PolyglotHash(withEP)
	if a != b {
		t.Fatal("Polyglot hashed an en-passant file with no legal capture")
	}

	// A legal EP capture must hash the file.
	legal := polyglotTestPosition(t, "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	plain := legal
	plain.EP = chess.NoSquare
	lh, _ := PolyglotHash(legal)
	ph, _ := PolyglotHash(plain)
	if lh == ph {
		t.Fatal("legal en passant did not change the Polyglot key")
	}
	if lh^ph != polyglotRandom[772+3] {
		t.Fatal("en passant key mismatch")
	}
}

func TestPolyglotHashMakeUnmakeAndVariants(t *testing.T) {
	p := chess.NewGame()
	before, _ := PolyglotHash(p)
	move := mustFindUCI(t, &p, "g1f3")
	u := chess.MakeMove(&p, move)
	mid, _ := PolyglotHash(p)
	chess.UnmakeMove(&p, move, u)
	after, _ := PolyglotHash(p)
	if before != after {
		t.Fatal("Polyglot hash changed after make/unmake")
	}
	if before == mid {
		t.Fatal("Polyglot hash did not change after a move")
	}

	for _, fen := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w - - 0 1 +antichess",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1 +koth",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w - - 0 1 +chess960",
	} {
		p := polyglotTestPosition(t, fen)
		if _, ok := PolyglotHash(p); ok {
			t.Fatalf("PolyglotHash accepted variant/Chess960 position %q", fen)
		}
	}
	house := chess.NewCrazyhouseGame()
	house.AddPocket(chess.White, chess.Pawn, 1)
	if _, ok := PolyglotHash(house); ok {
		t.Fatal("PolyglotHash accepted a Crazyhouse pocket")
	}
}

func mustFindUCI(t *testing.T, p *chess.Position, uci string) chess.Move {
	t.Helper()
	mv, ok := findUCIMove(p, uci)
	if !ok {
		t.Fatalf("%s is illegal in %s", uci, p.FEN())
	}
	return mv
}

func TestPolyglotCastlingEncoding(t *testing.T) {
	white := polyglotTestPosition(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1")
	black := white
	black.STM = chess.Black
	black.Hash = black.ComputeHash()

	cases := []struct {
		pos  *chess.Position
		flag chess.MoveFlag
		raw  uint16
	}{
		{&white, chess.FlagCastleK, 0x0107}, // e1h1
		{&white, chess.FlagCastleQ, 0x0100}, // e1a1
		{&black, chess.FlagCastleK, 0x0F3F}, // e8h8
		{&black, chess.FlagCastleQ, 0x0F38}, // e8a8
	}
	for _, tc := range cases {
		var castle chess.Move
		for _, m := range chess.GenerateLegalMoves(tc.pos) {
			if m.Flags.Has(tc.flag) {
				castle = m
				break
			}
		}
		if castle == (chess.Move{}) {
			t.Fatalf("no castle move with flag %v", tc.flag)
		}
		raw, ok := EncodePolyglotMove(tc.pos, castle)
		if !ok || raw != tc.raw {
			t.Fatalf("encode %v = 0x%04x ok=%v, want 0x%04x", tc.flag, raw, ok, tc.raw)
		}
		decoded, ok := DecodePolyglotMove(tc.pos, tc.raw)
		if !ok || !decoded.Flags.Has(tc.flag) {
			t.Fatalf("decode 0x%04x = %v ok=%v", tc.raw, decoded, ok)
		}
	}
}

func TestPolyglotExternalBookAndFallback(t *testing.T) {
	t.Cleanup(func() { _ = SetOpeningBook("") })
	dir := t.TempDir()
	path := filepath.Join(dir, "book.bin")
	data, err := BuildDefaultBook()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetOpeningBook(path); err != nil {
		t.Fatalf("SetOpeningBook(valid): %v", err)
	}
	info := OpeningBookInfo()
	if info.Source != "external" || info.Entries != len(data)/16 || info.Path != "book.bin" {
		t.Fatalf("external book info = %+v", info)
	}

	corrupt := filepath.Join(dir, "corrupt.bin")
	if err := os.WriteFile(corrupt, data[:len(data)-3], 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetOpeningBook(corrupt); err == nil {
		t.Fatal("truncated book accepted")
	}
	if info := OpeningBookInfo(); info.Source != "embedded" || info.Entries == 0 {
		t.Fatalf("fallback info = %+v", info)
	}
	if err := SetOpeningBook(filepath.Join(dir, "missing.bin")); err == nil {
		t.Fatal("missing book accepted")
	}
	empty := filepath.Join(dir, "empty.bin")
	if err := os.WriteFile(empty, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetOpeningBook(empty); err == nil {
		t.Fatal("empty book accepted")
	}
	if _, err := LoadPolyglot(corrupt); err == nil {
		t.Fatal("LoadPolyglot accepted a truncated book")
	}
}

func TestPolyglotEmbeddedBookAndGeneratorRoundTrip(t *testing.T) {
	embedded, err := parsePolyglot(embeddedPolyglotBytes, "embedded", "")
	if err != nil {
		t.Fatalf("embedded book: %v", err)
	}
	if embedded.Len() == 0 {
		t.Fatal("embedded book is empty")
	}
	generated, err := BuildDefaultBook()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(generated, embeddedPolyglotBytes) {
		t.Fatal("embedded book is stale; run go run ./cmd/bookgen")
	}
	parsed, err := parsePolyglot(generated, "generated", "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Len() != embedded.Len() {
		t.Fatalf("generated entries = %d, embedded = %d", parsed.Len(), embedded.Len())
	}
	second, err := BuildDefaultBook()
	if err != nil || !bytes.Equal(generated, second) {
		t.Fatal("BuildDefaultBook is not deterministic")
	}
	// Entries must be sorted by key for binary search.
	entries := parsed.Entries()
	if !sort.SliceIsSorted(entries, func(i, j int) bool { return entries[i].Key < entries[j].Key }) {
		t.Fatal("generated book is not sorted by key")
	}
}

func TestPolyglotStartBookHasMultipleMovesAndIsWeighted(t *testing.T) {
	t.Cleanup(func() { SetBookEnabled(true) })
	SetBookEnabled(true)
	start := chess.NewGame()
	moves := BookMoves(start)
	if len(moves) < 2 {
		t.Fatalf("start book moves = %+v", moves)
	}
	seen := map[string]bool{}
	total := 0.0
	for _, m := range moves {
		if m.Weight <= 0 {
			t.Fatalf("non-positive weight %+v", m)
		}
		if m.Probability <= 0 || m.Probability > 1 {
			t.Fatalf("bad probability %+v", m)
		}
		seen[m.UCI] = true
		total += m.Probability
	}
	if total < 0.999 || total > 1.001 {
		t.Fatalf("probabilities sum to %f", total)
	}
	for _, want := range []string{"e2e4", "d2d4", "c2c4", "g1f3"} {
		if !seen[want] {
			t.Fatalf("start book missing %s: %+v", want, seen)
		}
	}
}

func TestPolyglotWeightZeroAndDeterministicSelection(t *testing.T) {
	t.Cleanup(func() { _ = SetOpeningBook(""); SetBookEnabled(true) })
	start := chess.NewGame()
	key, ok := PolyglotHash(start)
	if !ok {
		t.Fatal("no start hash")
	}
	good := mustFindUCI(t, &start, "e2e4")
	rawGood, _ := EncodePolyglotMove(&start, good)
	// A syntactically valid but illegal move (a1a8) with positive weight must
	// be skipped rather than returned.
	badRaw := uint16(0) | uint16(7)<<3 | uint16(0)<<6 | uint16(0)<<9
	zeroRaw := rawGood
	if rawGood == badRaw {
		badRaw = 0x0107
	}
	var buf bytes.Buffer
	writeEntry := func(key uint64, raw, weight uint16) {
		var b [16]byte
		binary.BigEndian.PutUint64(b[0:8], key)
		binary.BigEndian.PutUint16(b[8:10], raw)
		binary.BigEndian.PutUint16(b[10:12], weight)
		buf.Write(b[:])
	}
	writeEntry(key, badRaw, 10)
	writeEntry(key, zeroRaw, 0)
	writeEntry(key, rawGood, 5)
	book, err := parsePolyglot(buf.Bytes(), "test", "")
	if err != nil {
		t.Fatal(err)
	}
	bookConfigMu.Lock()
	activeBook = book
	bookConfigMu.Unlock()
	moves := BookMoves(start)
	if len(moves) != 1 || moves[0].UCI != "e2e4" {
		t.Fatalf("weight/legality filtering = %+v", moves)
	}

	SetBookSeed(1234)
	first := make([]chess.Move, 24)
	for i := range first {
		mv, ok := BookMoveWithHistory(start, nil)
		if !ok {
			t.Fatal("selected no book move")
		}
		first[i] = mv
		if mv != good {
			t.Fatalf("book returned illegal/zero-weight move %v", mv)
		}
	}
	SetBookSeed(1234)
	for i := range first {
		mv, ok := BookMoveWithHistory(start, nil)
		if !ok || mv != first[i] {
			t.Fatalf("selection not deterministic at %d: %v vs %v", i, mv, first[i])
		}
	}
}

func TestPolyglotDisabledAndVariant(t *testing.T) {
	t.Cleanup(func() { SetBookEnabled(true) })
	SetBookEnabled(false)
	if BookEnabled() {
		t.Fatal("BookEnabled did not toggle")
	}
	if _, ok := BookMove(chess.NewGame()); ok {
		t.Fatal("disabled book returned a move")
	}
	if info := OpeningBookInfo(); info.Enabled {
		t.Fatalf("info enabled after disable: %+v", info)
	}
	SetBookEnabled(true)
	anti := chess.NewAntichessGame()
	if moves := BookMoves(anti); len(moves) != 0 {
		t.Fatalf("book returned Antichess moves: %+v", moves)
	}
	if _, ok := BookMove(anti); ok {
		t.Fatal("book returned an Antichess move")
	}
}

func TestPolyglotNoPanicOnMalformedInput(t *testing.T) {
	for _, data := range [][]byte{nil, {1}, make([]byte, 15), make([]byte, 17)} {
		if _, err := parsePolyglot(data, "bad", ""); err == nil {
			t.Fatalf("accepted malformed book of %d bytes", len(data))
		}
	}
	start := chess.NewGame()
	var randomLookup bytes.Buffer
	for i := 0; i < 32; i++ {
		var b [16]byte
		binary.BigEndian.PutUint64(b[0:8], uint64(i)*0x9E3779B97F4A7C15)
		binary.BigEndian.PutUint16(b[8:10], 0xFFFF)
		binary.BigEndian.PutUint16(b[10:12], 1)
		randomLookup.Write(b[:])
	}
	book, err := parsePolyglot(randomLookup.Bytes(), "random", "")
	if err != nil {
		t.Fatal(err)
	}
	bookConfigMu.Lock()
	activeBook = book
	bookConfigMu.Unlock()
	t.Cleanup(func() { _ = SetOpeningBook(""); SetBookEnabled(true) })
	// Malformed raw moves must decode to nothing, never panic.
	if moves := BookMoves(start); len(moves) != 0 {
		t.Fatalf("malformed moves decoded: %+v", moves)
	}
}

func TestOpeningBookInfoDocumentedShape(t *testing.T) {
	t.Cleanup(func() { _ = SetOpeningBook(""); SetBookEnabled(true) })
	_ = SetOpeningBook("")
	info := OpeningBookInfo()
	if info.Source != "embedded" || info.Entries <= 0 || !info.Enabled || !info.Found {
		t.Fatalf("embedded info = %+v", info)
	}
	start := chess.NewGame()
	if _, ok := BookMove(start); !ok {
		t.Fatal("embedded book has no start move")
	}
}
