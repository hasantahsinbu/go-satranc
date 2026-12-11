package chess

import "testing"

// MINIPRO-2 fuzz hedefleri. FuzzParsePGN mevcut hedefi fuzz_test.go'da
// genişletildi; burada FEN/SAN/UCI için görevde istenen isimlerde hedefler.
//
// Değişmezler: hiçbir girdi panic'e yol açmamalı; başarılı parse sonucu
// yeniden serileştirilip parse edildiğinde aynı sonucu vermeli; parse
// pozisyonu değiştirmemeli.

// FuzzParseFEN: FromFEN ile ValidateFEN aynı girdiyi kabul/reddetmeli ve
// kabul edilen her FEN kanonik biçimiyle gidiş-dönüş yapmalıdır.
func FuzzParseFEN(f *testing.F) {
	for _, tc := range perftReferenceCases {
		f.Add(tc.fen)
	}
	for _, seed := range []string{
		"rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1",
		"r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR[NP] w KQkq - 0 1",
		"4k3/8/8/8/8/8/8/4K3 w K - 0 1",                        // rok hakkı kalesiz
		"4k3/8/8/4P3/8/8/8/4K3 w - d6 0 1",                     // EP arkasında piyon yok
		"4k3/8/8/8/8/8/8/4K3 w - - 00 01",                      // baş sıfırlı sayaçlar
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq -", // eksik sayaçlar
		"not a fen",
		"",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, fen string) {
		p, ferr := FromFEN(fen)
		verr := ValidateFEN(fen)
		if (ferr == nil) != (verr == nil) {
			t.Fatalf("FromFEN/ValidateFEN disagree on %q: FromFEN=%v ValidateFEN=%v", fen, ferr, verr)
		}
		if ferr != nil {
			return
		}
		s := p.FEN()
		p2, err := FromFEN(s)
		if err != nil {
			t.Fatalf("canonical FEN %q (from %q) rejected: %v", s, fen, err)
		}
		if p2.FEN() != s {
			t.Fatalf("FEN drift: %q -> %q -> %q", fen, s, p2.FEN())
		}
		if p2.Hash != p.Hash {
			t.Fatalf("hash drift for %q", fen)
		}
	})
}

// FuzzParseSAN sabit pozisyonlar kümesinde SAN çözer (görev tanımı:
// sabit pozisyonda). Pozisyon seçimi girdinin ilk baytından deterministik
// yapılır; fen fuzz girdisi değildir.
func FuzzParseSAN(f *testing.F) {
	seedFENs := []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
		"r3k2r/pppppppp/8/8/8/8/PPPPPPPP/R3K2R w KQkq - 0 1",
		"7k/P7/8/8/8/8/8/K7 w - - 0 1",
		"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1",
		"1K4k1/8/8/8/1Q5Q/8/8/7Q w - - 0 1",
	}
	positions := make([]Position, len(seedFENs))
	for i, fen := range seedFENs {
		p, err := FromFEN(fen)
		if err != nil {
			f.Fatalf("seed FEN %q: %v", fen, err)
		}
		positions[i] = p
	}
	for _, seed := range []string{
		"e4", "Nf3", "O-O", "0-0", "a8Q", "a8=Q+", "exd6 e.p.", "Qh4e1", "Qe1",
		"Nf3!?", "nf3", "garbage", "",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, san string) {
		idx := 0
		if len(san) > 0 {
			idx = int(san[0]) % len(positions)
		}
		p := positions[idx]
		before := p.FEN()
		m, err := ParseSAN(&p, san)
		if p.FEN() != before {
			t.Fatalf("ParseSAN(%q) mutated position", san)
		}
		if err != nil {
			return
		}
		legal := false
		for _, cand := range GenerateLegalMoves(&p) {
			if cand == m {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("ParseSAN(%q) resolved to illegal move %+v", san, m)
		}
		canonical := MoveToSAN(&p, m)
		m2, err := ParseSAN(&p, canonical)
		if err != nil || m2 != m {
			t.Fatalf("canonical SAN %q reparses to %+v err=%v, want %+v", canonical, m2, err, m)
		}
	})
}

// FuzzParseUCI: kabul edilen UCI hamlesi yasal olmalı, pozisyon
// değişmemeli, MoveToUCI çıktısı aynı hamleye geri çözülmelidir.
func FuzzParseUCI(f *testing.F) {
	for _, pair := range [][2]string{
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "e2e4"},
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "E2E4"},
		{"7k/P7/8/8/8/8/8/K7 w - - 0 1", "a7a8Q"},
		{"r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1g1"},
		{"r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1", "e1h1"},
		{"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "e5d6"},
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR[P] w KQkq - 0 1", "P@e4"},
		{"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "0000"},
		{"not a fen", "e2e4"},
	} {
		f.Add(pair[0], pair[1])
	}
	f.Fuzz(func(t *testing.T, fen, uci string) {
		p, err := FromFEN(fen)
		if err != nil {
			return
		}
		before := p.FEN()
		m, ok := ParseUCIMove(&p, uci)
		if p.FEN() != before {
			t.Fatalf("ParseUCIMove(%q) mutated position", uci)
		}
		if !ok {
			return
		}
		legal := false
		for _, cand := range GenerateLegalMoves(&p) {
			if cand == m {
				legal = true
				break
			}
		}
		if !legal {
			t.Fatalf("ParseUCIMove(%q) resolved to illegal move %+v in %s", uci, m, fen)
		}
		rendered := MoveToUCI(m)
		m2, ok := ParseUCIMove(&p, rendered)
		if !ok || m2 != m {
			t.Fatalf("MoveToUCI(%+v)=%q reparses to %+v ok=%v", m, rendered, m2, ok)
		}
	})
}
