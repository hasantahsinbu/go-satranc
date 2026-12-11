package server

import (
	"testing"

	"go-satranc/internal/chess"
)

// MINIPRO-2: sunucunun UCI/SAN çözümü chess paketindeki tek sözdizimini
// kullanmalı (büyük harf terfi, crazyhouse drop, 960 şah→kale kabul).
func TestMinipro2ServerParseUCIMoveDelegates(t *testing.T) {
	promo, err := chess.FromFEN("7k/P7/8/8/8/8/8/K7 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := parseUCIMove(&promo, "A7A8Q"); !ok || m.Promo != chess.Queen {
		t.Fatalf("uppercase promo = %+v ok=%v", m, ok)
	}
	if _, ok := parseUCIMove(&promo, "a7a8"); ok {
		t.Fatal("promotion without suffix accepted")
	}

	house := chess.NewCrazyhouseGame()
	house.AddPocket(chess.White, chess.Knight, 1)
	house.Hash = house.ComputeHash()
	if m, ok := parseUCIMove(&house, "N@f3"); !ok || !m.IsDrop() {
		t.Fatalf("drop = %+v ok=%v", m, ok)
	}

	f960, err := chess.FromFEN("r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := parseUCIMove(&f960, "e1h1"); !ok || !m.Flags.Has(chess.FlagCastleK) {
		t.Fatalf("960 king-to-rook = %+v ok=%v", m, ok)
	}

	start := chess.NewGame()
	if m, ok := matchMove(&start, "0-0"); ok {
		t.Fatalf("castling through pieces accepted as %+v", m)
	}
	// matchMove SAN tolerances via chess.ParseSAN.
	ep, err := chess.FromFEN("4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1")
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := matchMove(&ep, "exd6 e.p."); !ok || m.To != chess.ParseSquare("d6") {
		t.Fatalf("matchMove e.p. = %+v ok=%v", m, ok)
	}
	if m, ok := matchMove(&start, "nf3"); !ok || m.To != chess.ParseSquare("f3") {
		t.Fatalf("matchMove nf3 = %+v ok=%v", m, ok)
	}
}
