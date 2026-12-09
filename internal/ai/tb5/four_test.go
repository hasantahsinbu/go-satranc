package tb5

import (
	"os"
	"testing"

	"go-satranc/internal/chess"
)

func TestFourLookupTablePackedIndexAndDTM(t *testing.T) {
	p, err := chess.FromFEN("q3k3/8/8/8/8/8/8/Q3K3 w - - 0 1")
	if err != nil {
		t.Fatal(err)
	}
	m, strong, ok := fourMaterialFor(&p)
	if !ok || m != fKQvKQ {
		t.Fatalf("material = %q %v", m, ok)
	}
	_ = strong
	_, idx, ok := fourQuery(&p)
	if !ok || idx < 0 {
		t.Fatal("query failed")
	}
	wdl := make([]byte, idx/4+1)
	dtm := make([]byte, idx+1)
	wdl[idx/4] |= byte(2) << uint((idx%4)*2) // threeWin
	dtm[idx] = 12
	table := &fourTable{material: m, spec: fourSpecs[m], wdlPacked: wdl, dtm8: dtm, maxDTM: 12}
	w, d, ok := fourLookupTable(table, &p)
	if !ok || w != threeWin || d != 12 {
		t.Fatalf("lookup = %d %d %v, want win/12/true", w, d, ok)
	}
	// A draw code must clear DTM, and an invalid code must not be reported.
	wdl[idx/4] = byte(1) << uint((idx%4)*2)
	if w, d, ok := fourLookupTable(table, &p); !ok || w != threeDraw || d != dtmNone {
		t.Fatalf("draw lookup = %d %d %v", w, d, ok)
	}
	wdl[idx/4] = byte(3) << uint((idx%4)*2)
	if _, _, ok := fourLookupTable(table, &p); ok {
		t.Fatal("invalid code reported as proven")
	}
}

func TestFourMaterialForSupportsPromotionOutcomes(t *testing.T) {
	cases := []struct {
		fen  string
		want fourMaterial
	}{
		{"q3k3/8/8/8/8/8/8/Q3K3 w - - 0 1", fKQvKQ},
		{"r3k3/8/8/8/8/8/8/Q3K3 w - - 0 1", fKQvKR},
		{"b3k3/8/8/8/8/8/8/Q3K3 w - - 0 1", fKQvKB},
		{"n3k3/8/8/8/8/8/8/Q3K3 w - - 0 1", fKQvKN},
		{"q3k3/8/8/8/8/8/8/R3K3 w - - 0 1", fKQvKR},
	}
	for _, tc := range cases {
		p, err := chess.FromFEN(tc.fen)
		if err != nil {
			t.Fatalf("%s: %v", tc.fen, err)
		}
		got, _, ok := fourMaterialFor(&p)
		if !ok || got != tc.want {
			t.Errorf("%s: got %q %v, want %q", tc.fen, got, ok, tc.want)
		}
	}
}

func TestFourQueryEqualMaterialColourSwapIsLegal(t *testing.T) {
	p, err := chess.FromFEN("8/8/8/8/8/8/Q7/K1kq4 w - - 0 2")
	if err != nil {
		t.Fatal(err)
	}
	m, idx, ok := fourQuery(&p)
	if !ok || m != fKQvKQ {
		t.Fatalf("query = %q %d %v", m, idx, ok)
	}
	sk, wk, p1, p2, stm := decodeSlot(idx)
	pos, ok := fourPositionFromSlot(m, sk, wk, p1, p2, stm)
	if !ok || !legalState(pos) {
		t.Fatalf("colour-swapped representative is illegal: idx=%d fen=%v", idx, pos)
	}
}

func TestFourDiskCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GO_SATRANC_TB_DIR", dir)
	n := int(stateCount(KQvKP) * 2)
	tab := &fourTable{material: fKQvKQ, spec: fourSpecs[fKQvKQ],
		wdlPacked: make([]byte, (n+3)/4), dtm8: make([]byte, n), maxDTM: 46}
	tab.wdlPacked[7] = 0x4a
	tab.dtm8[19] = 17
	if err := writeFourDisk(tab); err != nil {
		t.Fatal(err)
	}
	got, err := readFourDisk(fKQvKQ)
	if err != nil {
		t.Fatal(err)
	}
	if got.maxDTM != tab.maxDTM || got.wdlPacked[7] != 0x4a || got.dtm8[19] != 17 {
		t.Fatal("four-piece disk cache did not round trip")
	}
	if err := os.WriteFile(fourDiskPath(fKQvKQ), []byte("corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readFourDisk(fKQvKQ); err == nil {
		t.Fatal("corrupt four-piece cache accepted")
	}
}
