package chess

import (
	"math/rand"
	"strings"
	"testing"
)

func mustAntichess(t *testing.T, fen string) Position {
	t.Helper()
	p, err := FromFEN(fen)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	if !p.IsAntichess() {
		t.Fatalf("%q did not parse as Antichess", fen)
	}
	return p
}

func TestAntichessConstructor(t *testing.T) {
	p := NewAntichessGame()
	if !p.IsAntichess() || p.IsStandardChess() {
		t.Fatalf("constructor variant = %q", p.Variant)
	}
	if p.Castling != 0 {
		t.Fatalf("Antichess must not grant castling rights: %d", p.Castling)
	}
	if p.Hash != p.ComputeHash() {
		t.Fatal("constructor hash mismatch")
	}
	if c := AntichessPieceCount(&p, White); c != 16 {
		t.Fatalf("white pieces = %d", c)
	}
	if c := AntichessPieceCount(&p, Black); c != 16 {
		t.Fatalf("black pieces = %d", c)
	}
	for _, m := range GenerateLegalMoves(&p) {
		if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
			t.Fatal("Antichess generated a castling move")
		}
	}
}

func TestAntichessMandatoryCapture(t *testing.T) {
	p := mustAntichess(t, "4k3/8/8/3p4/4P3/8/8/4K3 w - - 0 1 +antichess")
	moves := GenerateLegalMoves(&p)
	if len(moves) == 0 {
		t.Fatal("no legal moves")
	}
	for _, m := range moves {
		if !m.Flags.Has(FlagCapture) && !m.Flags.Has(FlagEnPassant) {
			t.Fatalf("non-capture %s generated while a capture exists", m.name())
		}
	}
	found := false
	for _, m := range moves {
		if m.From == ParseSquare("e4") && m.To == ParseSquare("d5") {
			found = true
		}
	}
	if !found {
		t.Fatalf("mandatory pawn capture missing: %+v", moves)
	}
}

func TestAntichessPromotionCaptureIncludesKing(t *testing.T) {
	p := mustAntichess(t, "r3k3/1P6/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	moves := GenerateLegalMoves(&p)
	if len(moves) == 0 {
		t.Fatal("no promotion captures")
	}
	for _, m := range moves {
		if !m.Flags.Has(FlagCapture) || !m.Flags.Has(FlagPromotion) || m.To != ParseSquare("a8") {
			t.Fatalf("expected only promotion captures to a8, got %s", m.name())
		}
	}
	kingPromo := false
	for _, m := range moves {
		if m.Promo == King {
			kingPromo = true
		}
	}
	if !kingPromo {
		t.Fatal("Antichess promotion to king missing")
	}
}

func TestAntichessEnPassantCountsAsCapture(t *testing.T) {
	p := mustAntichess(t, "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1 +antichess")
	moves := GenerateLegalMoves(&p)
	if len(moves) == 0 {
		t.Fatal("en-passant capture not generated")
	}
	for _, m := range moves {
		if !m.Flags.Has(FlagEnPassant) {
			t.Fatalf("non-EP move %s generated while EP capture exists", m.name())
		}
	}
}

func TestAntichessKingCanBeCaptured(t *testing.T) {
	p := mustAntichess(t, "4k3/8/8/8/8/8/4R3/4K3 w - - 0 1 +antichess")
	var capture Move
	found := false
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == ParseSquare("e2") && m.To == ParseSquare("e8") {
			capture, found = m, true
		}
	}
	if !found {
		t.Fatal("rook capture of the king is not legal")
	}
	before := p.FEN()
	beforeHash := p.Hash
	u := MakeMove(&p, capture)
	if p.Board[ParseSquare("e8")] != WR {
		t.Fatal("capturing rook was not placed on the king square")
	}
	if p.KingSq[colorIndex(Black)] != NoSquare {
		t.Fatalf("tracked black king = %v", p.KingSq[colorIndex(Black)])
	}
	if p.Hash != p.ComputeHash() {
		t.Fatal("hash mismatch after king capture")
	}
	if w := AntichessWinner(&p); w != White {
		t.Fatalf("winner = %v, want White", w)
	}
	UnmakeMove(&p, capture, u)
	if p.FEN() != before || p.Hash != beforeHash {
		t.Fatalf("unmake mismatch:\n got %s\nwant %s", p.FEN(), before)
	}
}

func TestAntichessKingCaptureWithRemainingPiecesContinues(t *testing.T) {
	p := mustAntichess(t, "4k3/7p/8/8/8/8/4R3/4K3 w - - 0 1 +antichess")
	var capture Move
	for _, m := range GenerateLegalMoves(&p) {
		if m.From == ParseSquare("e2") && m.To == ParseSquare("e8") {
			capture = m
		}
	}
	if capture == (Move{}) {
		t.Fatal("king capture not generated")
	}
	MakeMove(&p, capture)
	if w := AntichessWinner(&p); w != 0 {
		t.Fatalf("winner = %v with a black pawn still alive", w)
	}
	if len(GenerateLegalMoves(&p)) == 0 {
		t.Fatal("black has no moves despite a pawn remaining")
	}
}

func TestAntichessFENRoundTripAndRelaxedKings(t *testing.T) {
	start := NewAntichessGame()
	fen := start.FEN()
	if !strings.HasSuffix(fen, " +antichess") {
		t.Fatalf("FEN marker missing: %s", fen)
	}
	parsed := mustAntichess(t, fen)
	if parsed.Hash != start.Hash {
		t.Fatal("FEN round-trip hash mismatch")
	}

	noKing := mustAntichess(t, "4k3/8/8/8/8/8/P7/8 w - - 0 1 +antichess")
	if noKing.KingSq[colorIndex(White)] != NoSquare {
		t.Fatal("zero-king side should track NoSquare")
	}
	multi := mustAntichess(t, "4k3/8/8/8/8/8/8/3KK3 w - - 0 1 +antichess")
	if multi.KingSq[colorIndex(White)] != ParseSquare("d1") {
		t.Fatalf("first king square = %v", multi.KingSq[colorIndex(White)])
	}
	if multi.FEN() != "4k3/8/8/8/8/8/8/3KK3 w - - 0 1 +antichess" {
		t.Fatalf("multi-king FEN = %s", multi.FEN())
	}

	for _, bad := range []string{
		"4k3/8/8/8/8/8/P7/8 w - - 0 1",   // zero kings without marker
		"4k3/8/8/8/8/8/8/3KK3 w - - 0 1", // multiple kings without marker
		"4k3/8/8/8/8/8/8/3KK3 w KQ - 0 1 +antichess",
	} {
		if _, err := FromFEN(bad); err == nil {
			t.Errorf("FromFEN accepted %q", bad)
		}
		if err := ValidateFEN(bad); err == nil {
			t.Errorf("ValidateFEN accepted %q", bad)
		}
	}
	if err := ValidateFEN(fen); err != nil {
		t.Fatalf("ValidateFEN(start): %v", err)
	}
	if err := ValidateFEN("4k3/8/8/8/8/8/8/3KK3 w - - 0 1 +antichess"); err != nil {
		t.Fatalf("ValidateFEN(multi-king): %v", err)
	}
}

func TestAntichessTerminalRules(t *testing.T) {
	whiteOnly := mustAntichess(t, "8/8/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	if w := AntichessWinner(&whiteOnly); w != White {
		t.Fatalf("winner with empty black side = %v", w)
	}
	empty := mustAntichess(t, "8/8/8/8/8/8/8/8 w - - 0 1 +antichess")
	if w := AntichessWinner(&empty); w != 0 {
		t.Fatalf("both-empty winner = %v, want draw", w)
	}
	if VariantWinner(&whiteOnly) != White {
		t.Fatal("VariantWinner did not include Antichess material")
	}
	if InsufficientMaterial(&whiteOnly) {
		t.Fatal("Antichess must not use insufficient-material draws")
	}

	// White's only pawn is blocked by a black pawn and has no capture; the
	// side to move therefore wins by the Antichess stalemate rule.
	stalemate := mustAntichess(t, "4k3/8/8/8/8/p7/P7/8 w - - 0 1 +antichess")
	if !stalemate.NoLegalMoves() {
		t.Fatalf("expected no legal moves, got %+v", GenerateLegalMoves(&stalemate))
	}
	if w := AntichessWinner(&stalemate); w != 0 {
		t.Fatalf("material winner should be 0, got %v", w)
	}

	attacked := mustAntichess(t, "4k3/8/8/8/8/8/4R3/4K3 b - - 0 1 +antichess")
	if InCheck(&attacked) {
		t.Fatal("InCheck must be false in Antichess")
	}
	if !IsSquareAttacked(&attacked, ParseSquare("e8"), White) {
		t.Fatal("geometric attack query should remain true")
	}
}

func TestAntichessSANAndPGN(t *testing.T) {
	promoPos := mustAntichess(t, "4k3/1P6/8/8/8/8/8/4K3 w - - 0 1 +antichess")
	var promo Move
	for _, m := range GenerateLegalMoves(&promoPos) {
		if m.To == ParseSquare("b8") && m.Promo == King {
			promo = m
		}
	}
	if promo == (Move{}) {
		t.Fatal("king promotion missing")
	}
	if san := MoveToSAN(&promoPos, promo); san != "b8=K" {
		t.Fatalf("king promotion SAN = %q", san)
	}

	kingCapturePos := mustAntichess(t, "4k3/7p/8/8/8/8/4R3/4K3 w - - 0 1 +antichess")
	var capture Move
	for _, m := range GenerateLegalMoves(&kingCapturePos) {
		if m.From == ParseSquare("e2") && m.To == ParseSquare("e8") {
			capture = m
		}
	}
	san := MoveToSAN(&kingCapturePos, capture)
	if san != "Rxe8" || strings.ContainsAny(san, "+#") {
		t.Fatalf("king-capture SAN = %q", san)
	}

	startFEN := kingCapturePos.FEN()
	pgn := ExportPGN(PGNInfo{Variant: string(VariantAntichess), FEN: startFEN,
		Result: "*", Moves: []string{san}})
	if !strings.Contains(pgn, `[Variant "antichess"]`) || !strings.Contains(pgn, `[SetUp "1"]`) {
		t.Fatalf("variant/setup tags missing:\n%s", pgn)
	}
	parsed, err := ParsePGN(pgn)
	if err != nil {
		t.Fatalf("ParsePGN: %v\n%s", err, pgn)
	}
	if len(parsed.SANs) != 1 || strings.ContainsAny(parsed.SANs[0], "+#") {
		t.Fatalf("SAN round trip = %v", parsed.SANs)
	}
	replay, err := FromFEN(parsed.StartFEN)
	if err != nil {
		t.Fatal(err)
	}
	for _, mv := range parsed.Moves {
		MakeMove(&replay, mv)
	}
	expected := kingCapturePos.Clone()
	MakeMove(&expected, capture)
	if replay.FEN() != expected.FEN() {
		t.Fatalf("PGN replay diverged:\n got %s\nwant %s", replay.FEN(), expected.FEN())
	}
}

func TestAntichessHashMakeUnmakeFuzz(t *testing.T) {
	rng := rand.New(rand.NewSource(20261207))
	for game := 0; game < 8; game++ {
		p := NewAntichessGame()
		if p.Hash != p.ComputeHash() {
			t.Fatal("initial hash mismatch")
		}
		for ply := 0; ply < 160; ply++ {
			before := p.FEN()
			beforeHash := p.Hash
			moves := GenerateLegalMoves(&p)
			if len(moves) == 0 {
				break
			}
			m := moves[rng.Intn(len(moves))]
			u := MakeMove(&p, m)
			if p.Hash != p.ComputeHash() {
				t.Fatalf("game %d ply %d: hash mismatch after %s", game, ply, m.name())
			}
			UnmakeMove(&p, m, u)
			if p.FEN() != before || p.Hash != beforeHash {
				t.Fatalf("game %d ply %d: unmake mismatch after %s", game, ply, m.name())
			}
			// Play forward; the next iteration verifies the incremental key.
			MakeMove(&p, m)
		}
	}
}
