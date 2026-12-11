package chess

import (
	"math/rand"
	"strings"
	"testing"
)

// MINIPRO-2 notasyon testleri: FEN gidiş-dönüş + reddedilmesi gerekenler,
// SAN üretimi/okuma (belirsizlik giderme ve tolerans politikası), UCI
// gidiş-dönüş, PGN okuma/yazma (yorum, varyasyon, NAG, çoklu oyun, BOM/CRLF,
// satır yorumları), bozuk girdide çökmeme ve kaynak sınırları.

func minipro2MustFEN(t *testing.T, fen string) Position {
	t.Helper()
	p, err := FromFEN(fen)
	if err != nil {
		t.Fatalf("FromFEN(%q): %v", fen, err)
	}
	if err := ValidateFEN(fen); err != nil {
		t.Fatalf("ValidateFEN(%q) rejected a FEN FromFEN accepted: %v", fen, err)
	}
	return p
}

func TestMinipro2FENRoundTripValid(t *testing.T) {
	fens := []string{}
	for _, tc := range perftReferenceCases {
		fens = append(fens, tc.fen)
	}
	fens = append(fens,
		// Oyun ortası: İtalyan tuzağı öncesi (Qh5), beyaz Qxf7# oynayacak.
		"r1bqkb1r/pppp1ppp/2n2n2/4p2Q/2B1P3/8/PPPP1PPP/RNB1K1NR w KQkq - 4 4",
		// Geçiş karesi dolu pozisyon (beyaz d6 EP oynayabilir).
		"rnbqkbnr/ppp1pppp/8/3pP3/8/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2",
		// Terfi yarışı.
		"8/P7/8/8/8/8/k6K/8 w - - 0 1",
		"4k3/8/8/8/8/8/8/R3K2R w KQ - 0 1",
		"r3k2r/8/8/8/8/8/8/R3K2R b kq - 0 1",
	)
	for _, fen := range fens {
		p := minipro2MustFEN(t, fen)
		if got := p.FEN(); got != fen {
			t.Errorf("FEN round trip:\n got %q\nwant %q", got, fen)
			continue
		}
		p2, err := FromFEN(p.FEN())
		if err != nil {
			t.Errorf("reparse of %q: %v", p.FEN(), err)
			continue
		}
		if p2 != p {
			t.Errorf("position drift after round trip for %q", fen)
		}
	}

	// Chess960 Shredder-FEN: üretilen biçimin kendisi gidiş-dönüş yapmalı.
	sp518 := Chess960StartPosition(518)
	fen960 := sp518.FEN()
	p960 := minipro2MustFEN(t, fen960)
	if got := p960.FEN(); got != fen960 {
		t.Errorf("chess960 round trip: got %q want %q", got, fen960)
	}

	// Crazyhouse cepli FEN.
	house := NewCrazyhouseGame()
	house.AddPocket(White, Knight, 1)
	house.AddPocket(Black, Queen, 1)
	house.Hash = house.ComputeHash()
	houseFEN := house.FEN()
	ph := minipro2MustFEN(t, houseFEN)
	if got := ph.FEN(); got != houseFEN {
		t.Errorf("crazyhouse round trip: got %q want %q", got, houseFEN)
	}
	if ph.Pockets[colorIndex(White)][Knight] != 1 || ph.Pockets[colorIndex(Black)][Queen] != 1 {
		t.Errorf("pockets lost in round trip: %+v", ph.Pockets)
	}
}

func TestMinipro2FENRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		fen  string
	}{
		{"bos", ""},
		{"sadece-bosluk", "   "},
		{"bes-alan-eksik-sayac", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0"},
		{"yedi-satir", "4k3/8/8/8/8/8/8 w - - 0 1"},
		{"dokuz-satir", "4k3/8/8/8/8/8/8/8/4K3 w - - 0 1"},
		{"sonda-slash", "4k3/8/8/8/8/8/8/4K3/ w - - 0 1"},
		{"yedi-sutun", "4k3/8/8/8/8/8/8/3K3 w - - 0 1"},
		{"dokuz-sutun-rakam", "4k3/8/8/8/8/8/8/9 w - - 0 1"},
		{"rakam-tasmasi", "4k3/8/8/8/8/8/8/44K2 w - - 0 1"},
		{"rakam-sifir", "4k3/8/8/8/8/8/8/0K7 w - - 0 1"},
		{"bilinmeyen-tas", "4k3/8/8/8/8/8/8/4X3 w - - 0 1"},
		{"sah-yok-beyaz", "4k3/8/8/8/8/8/8/8 w - - 0 1"},
		{"sah-yok-siyah", "8/8/8/8/8/8/8/4K3 w - - 0 1"},
		{"iki-beyaz-sah", "4k3/8/8/8/8/8/8/3KK3 w - - 0 1"},
		{"iki-siyah-sah", "3kk3/8/8/8/8/8/8/4K3 w - - 0 1"},
		{"piyon-8-yatay", "P3k3/8/8/8/8/8/8/4K3 w - - 0 1"},
		{"piyon-1-yatay", "4k3/8/8/8/8/8/8/P3K3 w - - 0 1"},
		{"sira-olmayan-sah-altinda", "4k2R/8/8/8/8/8/8/4K3 w - - 0 1"},
		{"sahlar-yanyana", "8/8/8/8/8/5k2/5K2/8 w - - 0 1"},
		{"rok-kalesiz-K", "4k3/8/8/8/8/8/8/4K3 w K - 0 1"},
		{"rok-kale-var-sah-yok-e1de", "4k3/8/8/8/8/8/8/5K1R w K - 0 1"},
		{"rok-kalesiz-Q", "4k3/8/8/8/8/8/8/4K3 w Q - 0 1"},
		{"rok-kalesiz-k", "4k3/8/8/8/8/8/8/4K3 b k - 0 1"},
		{"rok-cift-yazim", "4k3/8/8/8/8/8/8/R3K2R w KK - 0 1"},
		{"rok-karisik-KQ-H", "4k3/8/8/8/8/8/8/R3K2R w KH - 0 1"},
		{"rok-gecersiz-harf", "4k3/8/8/8/8/8/8/R3K2R w X - 0 1"},
		{"shredder-kale-yok", "4k3/8/8/8/8/8/8/4K3 w H - 0 1"},
		{"shredder-yanlis-renk-kale", "4k3/8/8/8/8/8/8/4K2r w H - 0 1"},
		{"ep-yanlis-yatay", "4k3/8/8/3pP3/8/8/8/4K3 w - e4 0 1"},
		{"ep-arkada-piyon-yok", "4k3/8/8/4P3/8/8/8/4K3 w - d6 0 1"},
		{"ep-dolu-hedef", "4k3/8/3P4/3pP3/8/8/8/4K3 w - d6 0 1"},
		{"ep-onu-dolu", "4k3/3P4/8/3pP3/8/8/8/4K3 w - d6 0 1"},
		{"ep-yanlis-renk-piyon", "4k3/8/8/3PP3/8/8/8/4K3 w - d6 0 1"},
		{"ep-sira-uyumsuz", "4k3/8/8/3pP3/8/8/8/4K3 b - d6 0 1"},
		{"yarim-negatif", "4k3/8/8/8/8/8/8/4K3 w - - -1 1"},
		{"yarim-harf", "4k3/8/8/8/8/8/8/4K3 w - - x 1"},
		{"yarim-bas-sifir", "4k3/8/8/8/8/8/8/4K3 w - - 00 01"},
		{"yarim-devasa", "4k3/8/8/8/8/8/8/4K3 w - - 99999999999999999999 1"},
		{"tam-hamle-sifir", "4k3/8/8/8/8/8/8/4K3 w - - 0 0"},
		{"tam-hamle-harf", "4k3/8/8/8/8/8/8/4K3 w - - 0 bir"},
		{"taraf-gecersiz", "4k3/8/8/8/8/8/8/4K3 x - - 0 1"},
		{"yedinci-alan-cop", "4k3/8/8/8/8/8/8/4K3 w - - 0 1 +cop"},
		{"dokuz-piyon", "4k3/8/8/8/8/P7/PPPPPPPP/4K3 w - - 0 1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := FromFEN(tc.fen); err == nil {
				t.Errorf("FromFEN accepted invalid FEN %q", tc.fen)
			}
			if err := ValidateFEN(tc.fen); err == nil {
				t.Errorf("ValidateFEN accepted invalid FEN %q", tc.fen)
			}
		})
	}
}

// TestMinipro2FENMissingCountersPolicy belgeler: sayaç alanları eksik FEN
// (yalnızca 4 veya 5 alan) toleranslı kabul EDİLMEZ; 6 alan zorunludur.
func TestMinipro2FENMissingCountersPolicy(t *testing.T) {
	for _, fen := range []string{
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq -",
		"rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0",
	} {
		if _, err := FromFEN(fen); err == nil {
			t.Errorf("missing-counter FEN %q accepted by FromFEN", fen)
		}
		if err := ValidateFEN(fen); err == nil {
			t.Errorf("missing-counter FEN %q accepted by ValidateFEN", fen)
		}
	}
}

func minipro2SANOf(t *testing.T, fen, from, to string, promo Piece) string {
	t.Helper()
	p := minipro2MustFEN(t, fen)
	m := miniproMustMove(t, &p, from, to, promo)
	return MoveToSAN(&p, m)
}

func TestMinipro2SANGeneration(t *testing.T) {
	cases := []struct {
		name  string
		fen   string
		from  string
		to    string
		promo Piece
		want  string
	}{
		{"piyon", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "e2", "e4", Empty, "e4"},
		{"at-dosya-ayrimi", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "b1", "d2", Empty, "Nbd2"},
		{"at-dosya-ayrimi-2", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "f3", "d2", Empty, "Nfd2"},
		{"kale-yatay-ayrimi", "4k3/8/8/R7/8/8/8/R3K3 w - - 0 1", "a1", "a3", Empty, "R1a3"},
		{"kale-yatay-ayrimi-2", "4k3/8/8/R7/8/8/8/R3K3 w - - 0 1", "a5", "a3", Empty, "R5a3"},
		{"vezir-iki-ayrim", "1K4k1/8/8/8/1Q5Q/8/8/7Q w - - 0 1", "h4", "e1", Empty, "Qh4e1"},
		{"vezir-dosya-ayrimi", "1K4k1/8/8/8/1Q5Q/8/8/7Q w - - 0 1", "b4", "e1", Empty, "Qbe1"},
		{"vezir-yatay-ayrimi", "1K4k1/8/8/8/1Q5Q/8/8/7Q w - - 0 1", "h1", "e1", Empty, "Q1e1"},
		{"rok-kisa", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1", "g1", Empty, "O-O"},
		{"rok-uzun", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1", "c1", Empty, "O-O-O"},
		{"alis-piyon", "rnbqkbnr/ppp1pppp/8/3p4/4P3/8/PPPP1PPP/RNBQKBNR w KQkq - 0 2", "e4", "d5", Empty, "exd5"},
		{"terfi-surus", "1r2k3/2P5/8/8/8/8/8/4K3 w - - 0 1", "c7", "c8", Queen, "c8=Q+"},
		{"terfi-alarak", "1r2k3/2P5/8/8/8/8/8/4K3 w - - 0 1", "c7", "b8", Queen, "cxb8=Q+"},
		{"terfi-at", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a7", "a8", Knight, "a8=N"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := minipro2SANOf(t, tc.fen, tc.from, tc.to, tc.promo); got != tc.want {
				t.Errorf("SAN(%s%s) = %q, want %q", tc.from, tc.to, got, tc.want)
			}
		})
	}
	// Mat işareti: Aptal Matı.
	t.Run("mat-aptall-mati", func(t *testing.T) {
		p := NewGame()
		for _, uci := range []string{"f2f3", "e7e5", "g2g4"} {
			miniproPlay(t, &p, uci)
		}
		m := miniproMustMove(t, &p, "d8", "h4", Empty)
		if got := MoveToSAN(&p, m); got != "Qh4#" {
			t.Fatalf("mat SAN = %q, want Qh4#", got)
		}
	})
}

func TestMinipro2SANParsingTolerance(t *testing.T) {
	cases := []struct {
		name    string
		fen     string
		san     string
		from    string
		to      string
		promo   Piece
		wantSAN string
	}{
		{"terfi-esittir-siz", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8Q", "a7", "a8", Queen, "a8=Q+"},
		{"terfi-kucuk-harf", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8=q", "a7", "a8", Queen, "a8=Q+"},
		{"terfi-sah-isareti", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8=Q+", "a7", "a8", Queen, "a8=Q+"},
		{"terfi-yalanci-mat", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8=Q#", "a7", "a8", Queen, "a8=Q+"},
		{"terfi-unlem", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8=Q!?", "a7", "a8", Queen, "a8=Q+"},
		{"ep-duz", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "exd6", "e5", "d6", Empty, "exd6"},
		{"ep-noktali", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "exd6 e.p.", "e5", "d6", Empty, "exd6"},
		{"ep-birlesik", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "exd6e.p.", "e5", "d6", Empty, "exd6"},
		{"ep-arti", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "exd6+", "e5", "d6", Empty, "exd6"},
		{"rok-sifir", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "0-0", "e1", "g1", Empty, "O-O"},
		{"rok-sifir-uzun", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "0-0-0", "e1", "c1", Empty, "O-O-O"},
		{"rok-kucuk-o", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "o-o", "e1", "g1", Empty, "O-O"},
		{"rok-arti", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "O-O+", "e1", "g1", Empty, "O-O"},
		{"at-kucuk-harf", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "nf3", "g1", "f3", Empty, "Nf3"},
		{"at-buyuk-harf-kare", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "NF3", "g1", "f3", Empty, "Nf3"},
		{"piyon-buyuk-harf", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "E4", "e2", "e4", Empty, "e4"},
		{"at-yalanci-sah", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "Nf3+", "g1", "f3", Empty, "Nf3"},
		{"at-unlem-soru", "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", "Nf3!?", "g1", "f3", Empty, "Nf3"},
		{"ayrimli", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "Nbd2!?", "b1", "d2", Empty, "Nbd2"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := minipro2MustFEN(t, tc.fen)
			before := p.FEN()
			m, err := ParseSAN(&p, tc.san)
			if err != nil {
				t.Fatalf("ParseSAN(%q) in %s: %v", tc.san, tc.fen, err)
			}
			if p.FEN() != before {
				t.Fatalf("ParseSAN mutated position: %s -> %s", before, p.FEN())
			}
			want := miniproMustMove(t, &p, tc.from, tc.to, tc.promo)
			if m != want {
				t.Fatalf("ParseSAN(%q) = %+v, want %+v (SAN %s)", tc.san, m, want, tc.wantSAN)
			}
			if got := MoveToSAN(&p, m); got != tc.wantSAN {
				t.Fatalf("canonical SAN of parsed move = %q, want %q", got, tc.wantSAN)
			}
		})
	}
}

func TestMinipro2SANRejectsAmbiguousAndIllegal(t *testing.T) {
	start := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	cases := []struct {
		name string
		fen  string
		san  string
	}{
		{"belirsiz-at", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "Nd2"},
		{"belirsiz-vezir", "1K4k1/8/8/8/Q6Q/8/8/7Q w - - 0 1", "Qe1"},
		{"gereksiz-ayrim", start, "Ng1f3"},
		{"yasadisi-piyon", start, "e5"},
		{"yasadisi-kare", start, "Nf9"},
		{"yasadisi-tas", start, "Qh5"},
		{"bos", start, ""},
		{"cop", start, "garbage"},
		{"uci-biçimi-san", start, "e2e4"},
		{"terfi-sah-standard", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8=K"},
		{"terfi-eksik-parca-yok", "7k/P7/8/8/8/8/8/K7 w - - 0 1", "a8"},
		{"ep-yokken-ep-yazimi", start, "exd6 e.p."},
		{"rok-taslar-arada", start, "O-O"},
		{"b-piyonu-bishop-karisimi", "4k3/8/8/8/8/8/8/4KB2 w - - 0 1", "bc4"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := minipro2MustFEN(t, tc.fen)
			if m, err := ParseSAN(&p, tc.san); err == nil {
				t.Errorf("ParseSAN(%q) accepted as %s (%+v) in %s", tc.san, MoveToSAN(&p, m), m, tc.fen)
			}
		})
	}
}

// Rastgele yasal oyunlarda Move -> SAN -> Move ve Move -> UCI -> Move birebir.
func TestMinipro2SANAndUCIRoundTripRandomGames(t *testing.T) {
	rng := rand.New(rand.NewSource(20261211))
	starts := []string{}
	for _, tc := range perftReferenceCases {
		starts = append(starts, tc.fen)
	}
	starts = append(starts, "7k/P7/8/8/8/8/8/K7 w - - 0 1")
	games := 120
	if testing.Short() {
		games = 25
	}
	for g := 0; g < games; g++ {
		p := minipro2MustFEN(t, starts[g%len(starts)])
		for ply := 0; ply < 160; ply++ {
			moves := GenerateLegalMoves(&p)
			if len(moves) == 0 {
				break
			}
			m := moves[rng.Intn(len(moves))]
			san := MoveToSAN(&p, m)
			parsed, err := ParseSAN(&p, san)
			if err != nil {
				t.Fatalf("game %d ply %d: ParseSAN(%q) in %s: %v", g, ply+1, san, p.FEN(), err)
			}
			if parsed != m {
				t.Fatalf("game %d ply %d: SAN round trip %q -> %+v, want %+v in %s", g, ply+1, san, parsed, m, p.FEN())
			}
			uci := MoveToUCI(m)
			parsedUCI, ok := ParseUCIMove(&p, uci)
			if !ok || parsedUCI != m {
				t.Fatalf("game %d ply %d: UCI round trip %q -> %+v ok=%v, want %+v in %s", g, ply+1, uci, parsedUCI, ok, m, p.FEN())
			}
			MakeMove(&p, m)
		}
	}
}

func TestMinipro2UCI(t *testing.T) {
	start := "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"
	promoFEN := "7k/P7/8/8/8/8/8/K7 w - - 0 1"
	castleFEN := "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1"
	epFEN := "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1"
	accept := []struct {
		name, fen, uci, from, to string
		promo                    Piece
	}{
		{"baslangic", start, "e2e4", "e2", "e4", Empty},
		{"kesme-bosluk", start, "  e2e4  ", "e2", "e4", Empty},
		{"buyuk-harf-kare", start, "E2E4", "e2", "e4", Empty},
		{"terfi", promoFEN, "a7a8q", "a7", "a8", Queen},
		{"terfi-buyuk-harf", promoFEN, "A7A8Q", "a7", "a8", Queen},
		{"rok", castleFEN, "e1g1", "e1", "g1", Empty},
		{"rok-uzun", castleFEN, "e1c1", "e1", "c1", Empty},
		{"ep", epFEN, "e5d6", "e5", "d6", Empty},
	}
	for _, tc := range accept {
		t.Run("kabul/"+tc.name, func(t *testing.T) {
			p := minipro2MustFEN(t, tc.fen)
			m, ok := ParseUCIMove(&p, tc.uci)
			if !ok {
				t.Fatalf("ParseUCIMove(%q) rejected in %s", tc.uci, tc.fen)
			}
			want := miniproMustMove(t, &p, tc.from, tc.to, tc.promo)
			if m != want {
				t.Fatalf("ParseUCIMove(%q) = %+v want %+v", tc.uci, m, want)
			}
		})
	}
	reject := []struct {
		name, fen, uci string
	}{
		{"bos", start, ""},
		{"kisa", start, "e2"},
		{"uzun", start, "e2e4qq"},
		{"carpi", start, "e2e4x"},
		{"kotu-kare", start, "z2e4"},
		{"yatay-disinda", start, "e9e4"},
		{"yasadisi", start, "e2e5"},
		{"yanlis-taraf", start, "e7e5"},
		{"terfi-oyunu-degil", start, "e2e4q"},
		{"terfi-soneki-eksik", promoFEN, "a7a8"},
		{"terfi-sah-yok", promoFEN, "a7a8k"},
		{"standartta-kale-kare", castleFEN, "e1h1"},
		{"null-hamle", start, "0000"},
		{"at-drop-yoksuz", start, "N@f3"},
		{"drop-sah", start, "K@e4"},
	}
	for _, tc := range reject {
		t.Run("red/"+tc.name, func(t *testing.T) {
			p := minipro2MustFEN(t, tc.fen)
			if m, ok := ParseUCIMove(&p, tc.uci); ok {
				t.Errorf("ParseUCIMove(%q) accepted as %+v in %s", tc.uci, m, tc.fen)
			}
		})
	}

	t.Run("960-sah-kaleye", func(t *testing.T) {
		p := minipro2MustFEN(t, "r3k2r/8/8/8/8/8/8/R3K2R w HAha - 0 1")
		if !p.IsChess960() {
			t.Fatalf("position not chess960: %s variant=%q", p.FEN(), p.Variant)
		}
		cases := map[string]MoveFlag{
			"e1h1": FlagCastleK, // şahın kaleye gittiği gösterim
			"e1a1": FlagCastleQ,
			"e1g1": FlagCastleK, // şahın varış karesi gösterimi de kabul
			"e1c1": FlagCastleQ,
		}
		for uci, flag := range cases {
			m, ok := ParseUCIMove(&p, uci)
			if !ok || !m.Flags.Has(flag) {
				t.Errorf("ParseUCIMove(%q) = %+v ok=%v, want castle flag %d", uci, m, ok, flag)
			}
		}
	})

	t.Run("crazyhouse-drop", func(t *testing.T) {
		p := NewCrazyhouseGame()
		p.AddPocket(White, Knight, 1)
		p.AddPocket(White, Pawn, 1)
		p.Hash = p.ComputeHash()
		for uci, piece := range map[string]Piece{"N@f3": Knight, "n@f3": Knight, "P@e4": Pawn} {
			m, ok := ParseUCIMove(&p, uci)
			if !ok || !m.IsDrop() || m.Promo != piece {
				t.Errorf("ParseUCIMove(%q) = %+v ok=%v, want drop of %d", uci, m, ok, piece)
			}
			if got := MoveToUCI(m); got != strings.ToUpper(uci[:1])+"@"+uci[2:] && piece == Knight && uci == "N@f3" {
				t.Errorf("MoveToUCI(drop) = %q, want N@f3", got)
			}
		}
	})

	t.Run("moveToUCI-biçimleri", func(t *testing.T) {
		p := minipro2MustFEN(t, promoFEN)
		m := miniproMustMove(t, &p, "a7", "a8", Queen)
		if got := MoveToUCI(m); got != "a7a8q" {
			t.Errorf("MoveToUCI(promo) = %q, want a7a8q", got)
		}
		p2 := minipro2MustFEN(t, castleFEN)
		c := miniproMustMove(t, &p2, "e1", "g1", Empty)
		if got := MoveToUCI(c); got != "e1g1" {
			t.Errorf("MoveToUCI(castle) = %q, want e1g1", got)
		}
	})
}

// PGN okuma: etiketler, yorumlar, satır yorumları, varyasyonlar, NAG'lar,
// hamle numarası biçimleri, sonuçlar, BOM, CRLF, Türkçe adlar, FEN başlangıcı.
func TestMinipro2PGNReading(t *testing.T) {
	doc := "[Event \"Ayşe Şahin Kupası\"]\n" +
		"[Site \"İstanbul\"]\n" +
		"[Date \"2026.12.11\"]\n" +
		"[Round \"3\"]\n" +
		"[White \"Ayşe Şahin\"]\n" +
		"[Black \"Ğanî Öztürk\"]\n" +
		"[Result \"1/2-1/2\"]\n" +
		"[ECO \"C50\"]\n" +
		"[Opening \"İtalyan Açılışı\"]\n" +
		"[TimeControl \"180+2\"]\n" +
		"\n" +
		"1. e4 {Türkçe yorum: merkez piyonu} e5 ;satır yorumu burada\n" +
		"2. Nf3 $1 Nc6 $14 3. Bc4 (3. Bb5 {İspanyol varyasyonu} a6 3... Nf6) Bc5 1/2-1/2\n"
	game, err := ParsePGN(doc)
	if err != nil {
		t.Fatalf("ParsePGN(full): %v", err)
	}
	if got := strings.Join(game.SANs, " "); got != "e4 e5 Nf3 Nc6 Bc4 Bc5" {
		t.Fatalf("mainline SANs = %q", got)
	}
	if game.Tags["White"] != "Ayşe Şahin" || game.Tags["Black"] != "Ğanî Öztürk" || game.Tags["ECO"] != "C50" {
		t.Fatalf("tags lost: %+v", game.Tags)
	}
	if ann := game.Annotations["1"]; !strings.Contains(ann.Comment, "Türkçe yorum") {
		t.Fatalf("ply1 annotation = %+v", ann)
	}
	if ann := game.Annotations["3"]; len(ann.NAGs) != 1 || ann.NAGs[0] != "$1" {
		t.Fatalf("ply3 annotation = %+v, want $1", ann)
	}
	if ann := game.Annotations["4"]; len(ann.NAGs) != 1 || ann.NAGs[0] != "$14" {
		t.Fatalf("ply4 annotation = %+v, want $14", ann)
	}

	// Ağaç çözümleyicisi aynı belgede varyasyonu ve yorumu korumalı;
	// satır yorumu düğüm ÜRETMEMELİ.
	info, tree := ParsePGNTree(doc)
	if info.White != "Ayşe Şahin" || info.Result != "1/2-1/2" {
		t.Fatalf("tree info = %+v", info)
	}
	if len(tree) != 1 {
		t.Fatalf("tree roots = %d", len(tree))
	}
	chain := []*TreeNode{}
	for n := tree[0]; n != nil; {
		chain = append(chain, n)
		if len(n.Variations) == 0 {
			break
		}
		n = n.Variations[0]
	}
	sans := make([]string, len(chain))
	for i, n := range chain {
		sans[i] = n.SAN
	}
	if got := strings.Join(sans, " "); got != "e4 e5 Nf3 Nc6 Bc4 Bc5" {
		t.Fatalf("tree mainline = %q (satır yorumu düğüm üretmiş olabilir)", got)
	}
	if !strings.Contains(chain[0].Comment, "Türkçe yorum") {
		t.Fatalf("tree e4 comment = %q", chain[0].Comment)
	}
	bc4 := chain[4]
	if len(bc4.SideVariations) == 0 || bc4.SideVariations[0].SAN != "Bb5" {
		t.Fatalf("Bc4 side variation = %+v", bc4.SideVariations)
	}

	t.Run("hamle-numara-bicimleri", func(t *testing.T) {
		for _, tc := range []string{"1. e4 e5", "1.e4 1...e5", "1... e5", "1.e4 e5"} {
			g, err := ParsePGN(tc)
			if err != nil {
				t.Logf("form %q -> %v (1... ile başlayan beyaz açılışı yasadışı olabilir, atlanır)", tc, err)
			} else if len(g.SANs) == 0 {
				t.Errorf("form %q parsed zero moves", tc)
			}
		}
		g, err := ParsePGN("1.e4 1...e5 2.Nf3!? Nc6")
		if err != nil || strings.Join(g.SANs, " ") != "e4 e5 Nf3 Nc6" {
			t.Fatalf("compact forms: %v %+v", err, g.SANs)
		}
	})

	t.Run("sonuclar", func(t *testing.T) {
		for _, res := range []string{"1-0", "0-1", "1/2-1/2", "*"} {
			g, err := ParsePGN("1. e4 e5 " + res)
			if err != nil || len(g.SANs) != 2 {
				t.Errorf("result %s: err=%v sans=%v", res, err, g.SANs)
			}
		}
	})

	t.Run("bom-ve-crlf", func(t *testing.T) {
		g, err := ParsePGN("\ufeff[Event \"BOM\"]\r\n[White \"Ayşe\"]\r\n\r\n1. e4 e5 *\r\n")
		if err != nil {
			t.Fatalf("BOM/CRLF ParsePGN: %v", err)
		}
		if g.Tags["Event"] != "BOM" || g.Tags["White"] != "Ayşe" || len(g.SANs) != 2 {
			t.Fatalf("BOM/CRLF game = %+v sans=%v", g.Tags, g.SANs)
		}
		info, tree2 := ParsePGNTree("\ufeff[Event \"BOM\"]\r\n1. e4 e5 *\r\n")
		if info.Event != "BOM" || len(tree2) != 1 {
			t.Fatalf("BOM tree: info=%+v roots=%d", info, len(tree2))
		}
	})

	t.Run("fen-baslangic-siyah", func(t *testing.T) {
		g, err := ParsePGN("[Event \"Siyah\"]\n[SetUp \"1\"]\n[FEN \"rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1\"]\n\n1... e5 2. Nf3 Nc6 *\n")
		if err != nil {
			t.Fatalf("black-start PGN: %v", err)
		}
		if got := strings.Join(g.SANs, " "); got != "e5 Nf3 Nc6" {
			t.Fatalf("black-start SANs = %q", got)
		}
	})

	t.Run("ep-yazimi", func(t *testing.T) {
		g, err := ParsePGN("[FEN \"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1\"]\n\n1. exd6 e.p. Kd8 *\n")
		if err != nil {
			t.Fatalf("e.p. PGN: %v", err)
		}
		if len(g.SANs) != 2 || g.SANs[0] != "exd6" {
			t.Fatalf("e.p. SANs = %v", g.SANs)
		}
	})
}

func TestMinipro2PGNMultipleGames(t *testing.T) {
	doc := "[Event \"Birinci\"]\n[White \"Ayşe\"]\n[Result \"1-0\"]\n\n1. e4 e5 1-0\n\n" +
		"[Event \"İkinci\"]\n[White \"Bora\"]\n[Result \"*\"]\n\n1. d4 d5 *\n"
	first, err := ParsePGN(doc)
	if err != nil {
		t.Fatalf("ParsePGN(multi): %v", err)
	}
	if first.Tags["Event"] != "Birinci" || strings.Join(first.SANs, " ") != "e4 e5" {
		t.Fatalf("ParsePGN(multi) should return FIRST game, got event=%q sans=%v", first.Tags["Event"], first.SANs)
	}
	all, err := ParsePGNAll(doc)
	if err != nil {
		t.Fatalf("ParsePGNAll: %v", err)
	}
	if len(all) != 2 || all[0].Tags["Event"] != "Birinci" || all[1].Tags["Event"] != "İkinci" {
		t.Fatalf("ParsePGNAll = %d games: %+v", len(all), all)
	}
	if strings.Join(all[1].SANs, " ") != "d4 d5" {
		t.Fatalf("second game SANs = %v", all[1].SANs)
	}

	// Sonuçtan sonraki hamleler aynı oyunun parçası değildir.
	g, err := ParsePGN("1. e4 e5 1-0 2. Nf3 *")
	if err != nil || strings.Join(g.SANs, " ") != "e4 e5" {
		t.Fatalf("after-result continuation: err=%v sans=%v", err, g.SANs)
	}
}

func TestMinipro2PGNExport(t *testing.T) {
	// Deterministik uzun oyun.
	rng := rand.New(rand.NewSource(777))
	p := NewGame()
	var sans []string
	for len(sans) < 120 {
		moves := GenerateLegalMoves(&p)
		if len(moves) == 0 {
			break
		}
		m := moves[rng.Intn(len(moves))]
		sans = append(sans, MoveToSAN(&p, m))
		MakeMove(&p, m)
	}
	ann := map[string]PGNAnnotation{
		"1": {Comment: "uzun bir başlangıç yorumu burada kesinlikle yer alıyor", NAGs: []string{"$1"}, Highlights: []string{"e4", "d4"}},
		"5": {Comment: "ikinci yorum"},
	}
	out := ExportPGN(PGNInfo{
		Event: "Uzun Oyun", White: "Ayşe Şahin", Black: "Bora", Result: "1/2-1/2",
		Moves: sans, ECO: "C50", Annotations: ann,
	})
	// 80 karakter sarma: tek sözcük 80'i aşamayacağı için satırlar <= 80.
	for _, line := range strings.Split(out, "\n") {
		if len(line) > 80 {
			t.Fatalf("export line >80 chars (%d): %q", len(line), line)
		}
	}
	// Etiket sırası: yedi zorunlu etiket ilk yedide.
	lines := strings.Split(out, "\n")
	wantTags := []string{"Event", "Site", "Date", "Round", "White", "Black", "Result"}
	for i, name := range wantTags {
		if !strings.HasPrefix(lines[i], "["+name+" \"") {
			t.Fatalf("tag %d = %q, want %s (full head: %q)", i, lines[i], name, strings.Join(lines[:7], " | "))
		}
	}
	if !strings.HasSuffix(out, "1/2-1/2\n") {
		t.Fatalf("result not at end: tail=%q", out[max(0, len(out)-40):])
	}
	// Çıktı tekrar okunabilmeli ve nitelikler korunmalı.
	g, err := ParsePGN(out)
	if err != nil {
		t.Fatalf("reparse exported PGN: %v\n%s", err, out)
	}
	if strings.Join(g.SANs, " ") != strings.Join(sans, " ") {
		t.Fatalf("export round trip SAN mismatch:\n got %v\nwant %v", g.SANs, sans)
	}
	if !strings.Contains(g.Annotations["1"].Comment, "uzun bir başlangıç yorumu") {
		t.Fatalf("annotation comment lost: %+v", g.Annotations["1"])
	}
	if got := g.Annotations["1"]; len(got.NAGs) != 1 || got.NAGs[0] != "$1" {
		t.Fatalf("annotation NAG lost: %+v", got)
	}
	if got := g.Annotations["1"]; len(got.Highlights) < 2 {
		t.Fatalf("annotation highlights lost: %+v", got)
	}
	if g.Tags["White"] != "Ayşe Şahin" {
		t.Fatalf("exported White tag = %q", g.Tags["White"])
	}
}

func TestMinipro2PGNErrors(t *testing.T) {
	t.Run("yasadisi-hamle-mesaji", func(t *testing.T) {
		_, err := ParsePGN("[Event \"X\"]\n\n1. e4 e5 2. Nf3 BADMOVE\n")
		if err == nil {
			t.Fatal("illegal move accepted")
		}
		msg := err.Error()
		if !strings.Contains(msg, `"BADMOVE"`) || !strings.Contains(msg, "ply 4") || !strings.Contains(msg, "move 2") || !strings.Contains(msg, "black") {
			t.Fatalf("error does not locate the move: %q", msg)
		}
	})
	t.Run("yasadisi-hamle-siyahtan-baslangic", func(t *testing.T) {
		_, err := ParsePGN("[FEN \"rnbqkbnr/pppppppp/8/8/4P3/8/PPPP1PPP/RNBQKBNR b KQkq e3 0 1\"]\n\n1... e5 2. Nf3 BAD\n")
		if err == nil || !strings.Contains(err.Error(), "ply 3") || !strings.Contains(err.Error(), "move 2") {
			t.Fatalf("black-start error = %v", err)
		}
	})
	t.Run("gecersiz-fen-etiketi", func(t *testing.T) {
		_, err := ParsePGN("[FEN \"cop\"]\n\n1. e4\n")
		if err == nil || !strings.Contains(err.Error(), "invalid PGN FEN") {
			t.Fatalf("invalid FEN tag error = %v", err)
		}
	})
	t.Run("asiri-buyuk-girdi", func(t *testing.T) {
		big := strings.Repeat("1. e4 ", (maxPGNInputSize/6)+10)
		if _, err := ParsePGN(big); err == nil || !strings.Contains(err.Error(), "too large") {
			t.Fatalf("oversized PGN error = %v", err)
		}
	})
}

// Bozuk PGN asla asılı kalmamalı / panic etmemeli. Özellikle stray ')'
// ve yorum içi parantez, retainPGNAnnotations'ta sonsuz döngü üretirdi.
func TestMinipro2PGNMalformedNoHang(t *testing.T) {
	cases := []struct {
		name    string
		pgn     string
		wantErr bool
		wantSAN string
	}{
		{"sapmis-parantez-kapatma", "1. e4 ) e5 *", true, ""},
		{"sapmis-suslu", "1. e4 } e5 *", true, ""},
		{"yorum-icinde-parantez", "1. e4 (1. d4 {yorum ) icinde parantez var} c5) e5 *", false, "e4 e5"},
		{"kapanmamis-yorum", "1. e4 {yorum kapanmadi e5", false, "e4"},
		{"kapanmamis-varyasyon", "1. e4 (1. d4 e5", false, "e4"},
		{"kapanmamis-iki-varyasyon", "1. e4 ((1. d4 (", false, "e4"},
		{"bos-varyasyon", "1. e4 () e5 *", false, "e4 e5"},
		{"sadece-yorum", "{sadece yorum} *", false, ""},
		{"sadece-sapmislar", ") } ( *", true, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			g, err := ParsePGN(tc.pgn)
			if tc.wantErr && err == nil {
				t.Fatalf("expected error, got sans=%v", g.SANs)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.wantErr && strings.Join(g.SANs, " ") != tc.wantSAN {
				t.Fatalf("sans = %v, want %q", g.SANs, tc.wantSAN)
			}
		})
	}

	t.Run("derin-varyasyon-10000", func(t *testing.T) {
		deep := "1. e4 " + strings.Repeat("(", 10000) + "1. d4 " + strings.Repeat(")", 10000) + "e5 *"
		g, err := ParsePGN(deep)
		if err != nil || strings.Join(g.SANs, " ") != "e4 e5" {
			t.Fatalf("deep variation ParsePGN: err=%v sans=%v", err, g.SANs)
		}
		_, tree := ParsePGNTree(deep)
		if len(tree) != 1 {
			t.Fatalf("deep variation tree roots = %d", len(tree))
		}
		// Ana hat e4 -> e5 olmalı (derin varyasyon ana hattı yutmamalı).
		if tree[0].SAN != "e4" || len(tree[0].Variations) == 0 || tree[0].Variations[0].SAN != "e5" {
			t.Fatalf("deep tree mainline broken: root=%+v", tree[0])
		}
	})
}
