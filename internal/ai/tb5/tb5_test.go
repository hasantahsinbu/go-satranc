package tb5

import (
	"bytes"
	"context"
	"math/rand"
	"testing"

	"go-satranc/internal/chess"
)

func TestSlotIndexBijectionAndCanonicalMirror(t *testing.T) {
	seen := make(map[int]bool)
	for i := 0; i < 100000; i++ {
		sk, wk, p1, p2 := rand.Intn(64), rand.Intn(64), rand.Intn(64), rand.Intn(64)
		sk, wk, p1, p2, mirror := canonicalSlots(sk, wk, p1, p2)
		if sk%8 > 3 {
			t.Fatalf("strong king not canonical: %d", sk)
		}
		stm := i & 1
		idx := slotIndex(sk, wk, p1, p2, stm)
		if idx < 0 || idx >= int(stateCount(KQvKP)*2) {
			t.Fatalf("index %d out of range", idx)
		}
		isk, iwk, ip1, ip2, istm := decodeSlot(idx)
		if isk != sk || iwk != wk || ip1 != p1 || ip2 != p2 || istm != stm {
			t.Fatalf("round trip mismatch: %d,%d,%d,%d,%d -> %d,%d,%d,%d,%d",
				sk, wk, p1, p2, stm, isk, iwk, ip1, ip2, istm)
		}
		if mirror && rand.Intn(2) == 0 {
			// Mirror invariance is a property of the canonical representative.
			msk, mwk, mp1, mp2 := mirror64(sk), mirror64(wk), mirror64(p1), mirror64(p2)
			csk, cwk, cp1, cp2, _ := canonicalSlots(msk, mwk, mp1, mp2)
			if csk != sk || cwk != wk || cp1 != p1 || cp2 != p2 {
				t.Fatal("mirror did not canonicalize back")
			}
		}
		seen[idx] = true
	}
	if len(seen) < 50000 {
		t.Fatalf("index space suspiciously small: %d", len(seen))
	}
}

func TestRLEBlockCodec(t *testing.T) {
	raw := make([]byte, 1000)
	for i := range raw {
		raw[i] = byte(i * 7)
	}
	for i := 200; i < 320; i++ {
		raw[i] = 4
	}
	comp := compressBlocks(raw)
	got, err := decompressBlocks(comp, len(raw))
	if err != nil || !bytes.Equal(got, raw) {
		t.Fatalf("round trip: %v", err)
	}
	if _, err := decompressBlocks(comp[:len(comp)-1], len(raw)); err == nil {
		t.Fatal("truncated stream accepted")
	}
	if _, err := decompressBlocks(comp, len(raw)+1); err == nil {
		t.Fatal("overrun accepted")
	}
}

func TestWDLAndDTMPack(t *testing.T) {
	wdl := []int8{threeWin, threeDraw, threeLoss, threeInvalid, threeWin}
	raw := packWDL(wdl)
	got := unpackWDL(raw, len(wdl))
	for i := range wdl {
		if got[i] != wdl[i] {
			t.Fatalf("wdl %d: %d != %d", i, got[i], wdl[i])
		}
	}
	dtm := []uint16{0, 1, 2, dtmNone, 65534}
	rawD := packDTM(dtm)
	gotD := unpackDTM(rawD, len(dtm))
	for i := range dtm {
		if gotD[i] != dtm[i] {
			t.Fatalf("dtm %d: %d != %d", i, gotD[i], dtm[i])
		}
	}
}

func TestHeaderCorruptionMatrix(t *testing.T) {
	h := header{material: KQvKP, stateCount: stateCount(KQvKP), slotCount: stateCount(KQvKP) * 2,
		wdlOffset: headerSize, wdlBytes: 10, dtmOffset: headerSize + 10, dtmBytes: 10,
		indexOffset: headerSize + 20, maxDTM: 10}
	hdr, err := encodeHeader(h)
	if err != nil {
		t.Fatal(err)
	}
	bad := [][]byte{nil, hdr[:100]}
	for _, b := range bad {
		if _, err := decodeHeader(b); err == nil {
			t.Fatal("short header accepted")
		}
	}
	for _, mutate := range []func([]byte){
		func(b []byte) { b[0] ^= 1 },
		func(b []byte) { b[8] = 9 },
		func(b []byte) { b[20] = 1 },
		func(b []byte) { b[40] = 1 },
	} {
		copyH := append([]byte(nil), hdr...)
		mutate(copyH)
		if _, err := decodeHeader(copyH); err == nil {
			t.Fatal("corrupt header accepted")
		}
	}
}

func TestMaterialFor(t *testing.T) {
	cases := []struct {
		fen  string
		want Material
	}{
		{"4k3/4p3/8/8/8/8/8/3QK3 w - - 0 1", KQvKP},
		{"4k3/4p3/8/8/8/8/8/3RK3 w - - 0 1", KRvKP},
		{"4k3/8/8/8/8/8/8/3QK3 w - - 0 1", ""},
	}
	for _, tc := range cases {
		p, err := chess.FromFEN(tc.fen)
		if err != nil {
			t.Fatalf("%s: %v", tc.fen, err)
		}
		got, ok := MaterialFor(&p)
		if tc.want == "" {
			if ok {
				t.Errorf("%s: unexpectedly supported %s", tc.fen, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Errorf("%s: got %q %v, want %s", tc.fen, got, ok, tc.want)
		}
	}
	// Castling and en-passant rights must not receive a table result.
	p, _ := chess.FromFEN("4k3/4p3/8/8/8/8/8/3QK3 w - - 0 1")
	p.Castling = chess.CastleWK
	if _, ok := MaterialFor(&p); ok {
		t.Fatal("castling position accepted")
	}
}

func TestGenerateRejectsUnsupportedAndUnknownMaterials(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Dir: dir, Materials: []Material{"NOPE"}, Resume: true}
	if _, err := Generate(context.Background(), cfg); err == nil {
		t.Fatal("unknown material accepted")
	}
	cfg.Materials = []Material{KRPvKR}
	if _, err := Generate(context.Background(), cfg); err == nil {
		t.Fatal("unsupported five-slot material reported success")
	}
}

func TestLossDTMFromChildrenUsesMaximum(t *testing.T) {
	idx := 17067
	sk, wk, p1, p2, stm := decodeSlot(idx)
	p, ok := positionFromSlot(KQvKP, sk, wk, p1, p2, stm)
	if !ok {
		t.Fatal("slot rejected")
	}
	wdl := make([]int8, stateCount(KQvKP)*2)
	dtm := make([]uint16, stateCount(KQvKP)*2)
	for _, mv := range chess.GenerateLegalMoves(p) {
		child := *p
		chess.MakeMove(&child, mv)
		ci, ok := predIndex(&child)
		if !ok {
			t.Fatal("child outside slot space")
		}
		wdl[ci] = threeWin
		switch chess.SquareName(mv.To) {
		case "d2":
			dtm[ci] = 11
		case "c2":
			dtm[ci] = 13
		}
	}
	got := lossDTMFromChildren(p, wdl, dtm, make([]chess.Move, 0, 64), func(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
		return captureResult(p, mv)
	})
	if got != 14 {
		t.Fatalf("loss DTM = %d, want 14", got)
	}
}
