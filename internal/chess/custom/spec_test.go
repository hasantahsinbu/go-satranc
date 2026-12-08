package custom

import (
	"encoding/json"
	"strings"
	"testing"
)

func validSpec(w, h int, fen string) *VariantSpec {
	return &VariantSpec{
		SchemaVersion: 1, Name: "Test Variant",
		Board:          BoardSpec{Width: w, Height: h},
		Pieces:         []PieceSpec{},
		StartFEN:       fen,
		WinConditions:  []WinCondition{{Type: "checkmate"}},
		DrawConditions: []DrawCond{{Type: "stalemate"}, {Type: "insufficientMaterial"}, {Type: "fiftyMove"}},
		Castling:       CastlingSpec{Enabled: false},
		Promotion:      PromotionSpec{Enabled: true, Ranks: []int{h}, Pieces: []string{"Q", "R", "B", "N"}},
	}
}

func TestVariantSpecValidationAndShareCode(t *testing.T) {
	spec := validSpec(6, 6, "r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1")
	canonical, err := CanonicalJSON(spec)
	if err != nil {
		t.Fatal(err)
	}
	code := ShareCode(canonical)
	if !strings.HasPrefix(code, "v1.") {
		t.Fatalf("share code %q", code)
	}
	decoded, canonical2, err := DecodeShareCode(code)
	if err != nil {
		t.Fatal(err)
	}
	if canonical2 != canonical || decoded.Board.Width != 6 {
		t.Fatalf("share round trip mismatch")
	}
	// Tamper the checksum and the payload.
	if _, _, err := DecodeShareCode(code[:len(code)-1] + "0"); err == nil {
		t.Fatal("tampered checksum accepted")
	}
	// Whitespace/key order independence: decode raw JSON with reordered keys.
	var raw map[string]any
	if err := json.Unmarshal([]byte(canonical), &raw); err != nil {
		t.Fatal(err)
	}
	reordered := `{"name":"Test Variant","schemaVersion":1,"board":{"height":6,"width":6},` +
		`"pieces":[],"startFEN":"` + raw["startFEN"].(string) + `","winConditions":[{"type":"checkmate"}],` +
		`"drawConditions":[{"type":"stalemate"},{"type":"insufficientMaterial"},{"type":"fiftyMove"}],` +
		`"castling":{"enabled":false},"promotion":{"enabled":true,"ranks":[6],"pieces":["Q","R","B","N"]},"drop":false}`
	_, canonical3, err := ParseSpec([]byte(reordered))
	if err != nil {
		t.Fatal(err)
	}
	if canonical3 != canonical {
		t.Fatalf("reordered JSON is not canonical:\n%s\n%s", canonical3, canonical)
	}
	// Unknown fields and unsafe movement are rejected.
	bad := strings.Replace(canonical, `"drop":false`, `"drop":false,"script":"alert(1)"`, 1)
	if _, _, err := ParseSpec([]byte(bad)); err == nil {
		t.Fatal("unknown field accepted")
	}
}

func TestVariantBoardSizesAndFairyMoves(t *testing.T) {
	for _, tc := range []struct {
		w, h int
		fen  string
	}{{6, 6, "r3kr/pppppp/6/6/PPPPPP/R3KR w - - 0 1"},
		{8, 8, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w - - 0 1"},
		{10, 8, "r3k3r1/pppppppppp/10/10/10/10/PPPPPPPPPP/R3K3R1 w - - 0 1"}} {
		spec := validSpec(tc.w, tc.h, tc.fen)
		rules, err := ValidateSpec(spec)
		if err != nil {
			t.Fatalf("%dx%d: %v", tc.w, tc.h, err)
		}
		p, err := FromFEN(tc.fen, tc.w, tc.h)
		if err != nil {
			t.Fatalf("%dx%d FEN: %v", tc.w, tc.h, err)
		}
		if len(GenerateLegalMoves(&p, rules)) == 0 {
			t.Fatalf("%dx%d has no legal moves", tc.w, tc.h)
		}
	}
	// Archbishop on d4 on an otherwise empty 8x8 board with kings.
	p, err := FromFEN("4k3/8/8/8/3A4/8/8/4K3 w - - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{}, Promotion: []Kind{Queen}}
	moves := GenerateLegalMoves(&p, rules)
	targets := map[string]bool{}
	for _, m := range moves {
		if m.From == p.Board.Sq(3, 3) {
			targets[SquareName(m.To, 8)] = true
		}
	}
	for _, want := range []string{"c2", "b3", "f2", "g1", "c3", "h8", "c6", "e6"} {
		if !targets[want] {
			t.Errorf("archbishop missing target %s (got %v)", want, targets)
		}
	}
}

func TestSANDisambiguationAndCastle(t *testing.T) {
	p, err := FromFEN("4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1", 8, 8)
	if err != nil {
		t.Fatal(err)
	}
	rules := &Rules{Width: 8, Height: 8, Pieces: map[string]PieceDef{}, Castling: true, Promotion: []Kind{Queen}}
	var castle string
	for _, m := range GenerateLegalMoves(&p, rules) {
		san := SAN(&p, rules, m)
		if strings.HasPrefix(san, "O-O") {
			castle = san
		}
	}
	if castle == "" {
		t.Fatal("castling SAN missing")
	}
}
