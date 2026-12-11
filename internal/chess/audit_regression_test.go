package chess

import (
	"strings"
	"testing"
)

func auditMove(t *testing.T, p *Position, from, to string) Move {
	t.Helper()
	for _, m := range GenerateLegalMoves(p) {
		if m.From == ParseSquare(from) && m.To == ParseSquare(to) {
			return m
		}
	}
	t.Fatalf("move %s%s is not legal in %s", from, to, p.FEN())
	return Move{}
}

func auditPlay(t *testing.T, p *Position, moves ...string) {
	t.Helper()
	for _, mv := range moves {
		m := auditMove(t, p, mv[:2], mv[2:4])
		MakeMove(p, m)
		if p.Hash != p.ComputeHash() {
			t.Fatalf("hash mismatch after %s: incremental=%x recomputed=%x", mv, p.Hash, p.ComputeHash())
		}
	}
}

func TestAuditChess960CastleChecksWholeTravelPaths(t *testing.T) {
	for _, fen := range []string{
		"4k3/8/8/8/8/8/8/1K1RB3 w D - 0 1",
		"1k1rb3/8/8/8/8/8/8/4K3 b d - 0 1",
	} {
		p, err := FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range GenerateLegalMoves(&p) {
			if m.Flags.Has(FlagCastleK) || m.Flags.Has(FlagCastleQ) {
				t.Errorf("%s: generated castle through a piece: %+v", fen, m)
			}
		}
	}
}

func TestAuditChess960StationaryCastleIsNotCapture(t *testing.T) {
	for _, tc := range []struct {
		fen, from, to string
		fullmove      int
	}{
		{"4k3/8/8/8/8/8/8/6KR w H - 149 1", "g1", "g1", 1},
		{"1rk5/8/8/8/8/8/8/2K5 b b - 149 8", "c8", "c8", 9},
	} {
		p, err := FromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		before, beforeHash := p.FEN(), p.Hash
		m := auditMove(t, &p, tc.from, tc.to)
		u := MakeMove(&p, m)
		if u.Captured != Empty {
			t.Errorf("%s: stationary castle recorded capture %v", tc.fen, u.Captured)
		}
		if p.Halfmove != 150 || p.Fullmove != tc.fullmove {
			t.Errorf("%s: counters after castle = %d/%d, want 150/%d", tc.fen, p.Halfmove, p.Fullmove, tc.fullmove)
		}
		UnmakeMove(&p, m, u)
		if p.FEN() != before || p.Hash != beforeHash {
			t.Errorf("stationary castle undo drift: %s/%x -> %s/%x", before, beforeHash, p.FEN(), p.Hash)
		}
	}
}

func TestAuditRepetitionHashUsesOnlyLegalEnPassant(t *testing.T) {
	p := NewGame()
	counts := map[uint64]int{}
	moves := []string{"a2a4", "g8f6", "g1f3", "f6g8", "f3g1", "g8f6", "g1f3", "f6g8", "f3g1"}
	for i, mv := range moves {
		auditPlay(t, &p, mv)
		counts[p.Hash]++
		switch i {
		case 4:
			if counts[p.Hash] != 2 {
				t.Fatalf("second FIDE occurrence counted %d times", counts[p.Hash])
			}
		case 8:
			if counts[p.Hash] != 3 || !ClaimableThreefold(counts[p.Hash]) {
				t.Fatalf("third FIDE occurrence counted %d times", counts[p.Hash])
			}
		}
	}

	pinned, err := FromFEN("8/8/8/K2pP2r/8/8/8/7k w - d6 0 1")
	if err != nil {
		t.Fatal(err)
	}
	pinnedNoEP, err := FromFEN("8/8/8/K2pP2r/8/8/8/7k w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if pinned.Hash != pinnedNoEP.Hash {
		t.Error("illegally pinned en-passant capture changes repetition identity")
	}

	legal, _ := FromFEN("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	legalNoEP, _ := FromFEN("4k3/8/8/3pP3/8/8/8/4K3 w - - 0 1")
	if legal.Hash == legalNoEP.Hash {
		t.Error("legal en-passant capture does not change repetition identity")
	}
}

func TestAuditEnPassantHashProbeRestoresState(t *testing.T) {
	p := NewGame()
	auditPlay(t, &p, "a2a4")
	before := p
	nu := MakeNullMove(&p)
	if p.Hash != p.ComputeHash() {
		t.Error("null move diverged from canonical no-legal-EP hash")
	}
	UnmakeNullMove(&p, nu)
	if p != before {
		t.Error("null move did not restore no-legal-EP position")
	}

	atomic, err := FromFEN("8/8/4K3/2kpP3/8/8/8/8 w - d6 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	before = atomic
	if !hasLegalEnPassant(&atomic) {
		t.Error("legal Atomic double-explosion en-passant was not recognized")
	}
	if atomic != before {
		t.Error("Atomic en-passant legality probe mutated the position")
	}
	m := auditMove(t, &atomic, "e5", "d6")
	MakeMove(&atomic, m)
	if !AtomicDraw(&atomic) {
		t.Error("Atomic en-passant fixture did not produce its expected draw")
	}
}

func TestAuditStandardBishopKnightIsLiveMaterial(t *testing.T) {
	for _, fen := range []string{
		"8/8/8/8/8/8/6k1/2B1K1N1 w - - 0 1",
		"2b1k1n1/6K1/8/8/8/8/8/8 b - - 0 1",
	} {
		p, err := FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		if InsufficientMaterial(&p) {
			t.Errorf("K+B+N vs K declared dead: %s", fen)
		}
	}
}

func TestAuditAtomicConnectedKingsSuppressChecks(t *testing.T) {
	connected, err := FromFEN("1r6/8/8/2k5/1K6/8/8/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	if InCheck(&connected) {
		t.Error("connected Atomic kings are in check")
	}
	if err := ValidateFEN("1r6/8/8/2k5/1K6/8/8/8 b - - 0 1 +atomic"); err != nil {
		t.Errorf("connected Atomic kings rejected by FEN validation: %v", err)
	}

	p, err := FromFEN("8/8/8/p1k5/8/1K6/8/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	_ = auditMove(t, &p, "b3", "b4")

	separate, err := FromFEN("1r6/8/2k5/8/1K6/8/8/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	if !InCheck(&separate) {
		t.Error("ordinary Atomic check was suppressed while kings are not connected")
	}
	if err := ValidateFEN("1r6/8/2k5/8/1K6/8/8/8 b - - 0 1 +atomic"); err == nil {
		t.Error("ordinary Atomic check was accepted while side not to move is attacked")
	}
}

func TestAuditAtomicExplosionClearsCastlingRights(t *testing.T) {
	p, err := FromFEN("rn2k3/8/2N5/8/8/8/8/7K w q - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	before := p.FEN()
	m := auditMove(t, &p, "c6", "b8")
	u := MakeMove(&p, m)
	if p.Board[ParseSquare("a8")] != Empty {
		t.Fatal("fixture did not explode a8 rook")
	}
	if p.Castling&CastleBQ != 0 {
		t.Error("exploded rook retained castling right")
	}
	UnmakeMove(&p, m, u)
	if p.FEN() != before {
		t.Error("explosion right update was not undone")
	}

	king, err := FromFEN("r3k2r/3p4/8/8/8/8/8/3Q3K w kq - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	m = auditMove(t, &king, "d1", "d7")
	MakeMove(&king, m)
	if AtomicWinner(&king) != White {
		t.Fatal("fixture did not explode black king")
	}
	if king.Castling&(CastleBK|CastleBQ) != 0 {
		t.Error("exploded king retained castling rights")
	}
}

func TestAuditAtomicTerminalFENRoundTrip(t *testing.T) {
	win, err := FromFEN("k7/1p6/3N4/8/8/8/8/4K3 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	auditPlay(t, &win, "d6b7")
	if AtomicWinner(&win) != White {
		t.Fatal("fixture is not an Atomic win")
	}
	parsedWin, err := FromFEN(win.FEN())
	if err != nil {
		t.Fatalf("Atomic win FEN rejected: %v", err)
	}
	if parsedWin.FEN() != win.FEN() || parsedWin.Hash != win.Hash || AtomicWinner(&parsedWin) != White {
		t.Error("Atomic win changed on FEN round trip")
	}
	if err := ValidateFEN(win.FEN()); err != nil {
		t.Errorf("Atomic win rejected by strict validation: %v", err)
	}

	draw, err := FromFEN("8/p7/8/2K1k3/3p4/8/P2R3P/8 w - - 0 1 +atomic")
	if err != nil {
		t.Fatal(err)
	}
	auditPlay(t, &draw, "d2d4")
	if !AtomicDraw(&draw) {
		t.Fatal("fixture is not an Atomic double-explosion draw")
	}
	parsedDraw, err := FromFEN(draw.FEN())
	if err != nil {
		t.Fatalf("Atomic draw FEN rejected: %v", err)
	}
	if parsedDraw.FEN() != draw.FEN() || parsedDraw.Hash != draw.Hash || !AtomicDraw(&parsedDraw) {
		t.Error("Atomic draw changed on FEN round trip")
	}

	duplicate, err := FromFEN("4k3/8/8/8/8/8/8/4KK2 w - - 0 1 +atomic")
	if err == nil {
		t.Error("Atomic FEN accepted duplicate kings")
	}
	_ = duplicate
}

func TestAuditAtomicMaterialRules(t *testing.T) {
	for _, tc := range []struct {
		fen  string
		dead bool
	}{
		{"8/8/8/8/8/8/6k1/4K2R w - - 0 1 +atomic", true},
		{"8/8/8/8/8/8/6k1/4K1NN w - - 0 1 +atomic", true},
		{"8/8/8/8/8/8/6k1/4KNNN w - - 0 1 +atomic", false},
		{"8/8/8/8/8/8/6k1/2B1K1N1 w - - 0 1 +atomic", false},
		{"b3k3/8/8/8/8/8/8/2B1K3 w - - 0 1 +atomic", true},
		{"1b2k3/8/8/8/8/8/8/2B1K3 w - - 0 1 +atomic", false},
	} {
		p, err := FromFEN(tc.fen)
		if err != nil {
			t.Fatal(err)
		}
		if got := InsufficientMaterial(&p); got != tc.dead {
			t.Errorf("InsufficientMaterial(%s) = %v, want %v", tc.fen, got, tc.dead)
		}
	}
}

func TestAuditChess960NoRightsFENRetainsIdentity(t *testing.T) {
	for id := 0; id < 960; id++ {
		p := Chess960StartPosition(id)
		p.Castling = 0
		p.Hash = p.ComputeHash()
		fen := p.FEN()
		if !strings.HasSuffix(fen, " +chess960") {
			t.Fatalf("SP-ID %d: ambiguous no-rights Chess960 FEN %q", id, fen)
		}
		q, err := FromFEN(fen)
		if err != nil {
			t.Fatal(err)
		}
		if !q.IsChess960() || q.FEN() != fen || q.Hash != p.Hash {
			t.Errorf("SP-ID %d: Chess960 identity lost: %#v", id, q)
		}
	}

	legacy := "r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1"
	withRights, err := FromFEN(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if withRights.FEN() != legacy {
		t.Errorf("legacy Shredder-FEN changed: %q", withRights.FEN())
	}
	if _, err := FromFEN(legacy + " +chess960"); err != nil {
		t.Errorf("redundant but unambiguous Chess960 marker rejected: %v", err)
	}
	if _, err := FromFEN("4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1 +chess960"); err == nil {
		t.Error("accepted ambiguous KQ castling with Chess960 marker")
	}
}

func TestAuditPGNVariantWithoutFEN(t *testing.T) {
	pgn := "[Variant \"atomic\"]\n\n1. e4 d5 2. exd5 Nf6 3. d6"
	if _, err := ParsePGN(pgn); err == nil {
		t.Error("PGN replay moved a pawn that had exploded under Atomic rules")
	}
	if _, err := ParsePGN("[Variant \"atomic\"]\n\n1. e4 d5 2. exd5 Nf6"); err != nil {
		t.Errorf("legal Atomic PGN without FEN rejected: %v", err)
	}
	if _, err := ParsePGN("[Variant \"chess960\"]\n\n1. e4 e5"); err == nil {
		t.Error("Chess960 PGN without a starting FEN was replayed as standard chess")
	}
	if _, err := ParsePGN("1. e4 e5 2. Nf3 Nc6"); err != nil {
		t.Errorf("standard PGN behavior changed: %v", err)
	}
	for _, variant := range []string{"standard", "atomic", "threecheck", "koth"} {
		p, err := pgnStartPosition(variant)
		if err != nil {
			t.Errorf("pgnStartPosition(%q): %v", variant, err)
			continue
		}
		if NormalizeVariant(variant) != NormalizeVariant(p.Variant) || p.Hash != p.ComputeHash() {
			t.Errorf("pgnStartPosition(%q) produced inconsistent state", variant)
		}
	}
	chess960Start := Chess960StartPosition(518)
	chess960FEN := chess960Start.FEN()
	chess960PGN := "[Variant \"chess960\"]\n[FEN \"" + chess960FEN + "\"]\n\n1. e4 e5"
	if _, err := ParsePGN(chess960PGN); err != nil {
		t.Errorf("Chess960 PGN with FEN rejected: %v", err)
	}
}

func TestAuditValidateFENRejectsOccupiedEnPassantTarget(t *testing.T) {
	if err := ValidateFEN("4k3/8/3P4/3pP3/8/8/8/4K3 w - d6 0 1"); err == nil {
		t.Error("accepted occupied en-passant target")
	}
	if err := ValidateFEN("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1"); err != nil {
		t.Errorf("rejected valid en-passant target: %v", err)
	}
}

func TestAuditMaterialOfDoesNotInventPawnCaptures(t *testing.T) {
	initial, _ := FromFEN("7k/P7/8/8/8/8/8/4K3 w - - 0 1")
	current, _ := FromFEN("Q6k/8/8/8/8/8/8/4K3 w - - 0 1")
	m := MaterialOf(&current, &initial)
	if len(m.CapturedBlack) != 0 || len(m.CapturedWhite) != 0 {
		t.Errorf("promotion reported as capture: %+v", m)
	}

	initial, _ = FromFEN("7k/8/8/8/8/8/8/4K2R w - - 0 1")
	current, _ = FromFEN("7k/8/8/8/8/8/8/4K3 w - - 0 1")
	m = MaterialOf(&current, &initial)
	if len(m.CapturedBlack) != 1 || m.CapturedBlack[0] != "r" {
		t.Errorf("inferable non-pawn deficit was not retained: %+v", m.CapturedBlack)
	}
}
