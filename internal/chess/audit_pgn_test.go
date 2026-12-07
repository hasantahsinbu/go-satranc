package chess

import "testing"

// TestAuditCrazyhousePGNKeepsPockets covers two related findings: drops must
// export as "N@c3" (not "-1c3") and a parsed crazyhouse PGN must seed the
// initial pockets that the move history produced, otherwise replay of a
// captured piece silently changes the position.
func TestAuditCrazyhousePGNKeepsPockets(t *testing.T) {
	start := NewCrazyhouseGame()
	start.AddPocket(White, Knight, 1)
	start.Hash = start.ComputeHash()

	first := DropMove(Knight, ParseSquare("c3"))
	sans := []string{MoveToSAN(&start, first)}
	pos := start.Clone()
	MakeMove(&pos, first)

	pgn := ExportPGN(PGNInfo{Variant: "crazyhouse", Moves: sans, Result: "*"})
	parsed, err := ParsePGN(pgn)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(parsed.SANs) != 1 || parsed.SANs[0] != "N@c3" {
		t.Fatalf("SAN round trip = %v", parsed.SANs)
	}
	if parsed.StartFEN == "" {
		t.Fatal("crazyhouse PGN without initial pockets; replay cannot reconstruct them")
	}
	replay, err := FromFEN(parsed.StartFEN)
	if err != nil {
		t.Fatalf("start FEN: %v", err)
	}
	for _, mv := range parsed.Moves {
		MakeMove(&replay, mv)
	}
	if replay.FEN() != pos.FEN() {
		t.Fatalf("replay diverged:\n got %s\nwant %s", replay.FEN(), pos.FEN())
	}
}
