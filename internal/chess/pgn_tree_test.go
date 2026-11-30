package chess

import (
	"strings"
	"testing"
)

const pgnTreeFixture = `[Event "Test"]
[White "A"]
[Black "B"]
[Result "*"]
1. e4 $1 {Merkez [%cal e2e4] [%csl e4]} 1... e5 (1... c5 {Sicilya}) *`

func TestPGNTreeRoundTrip(t *testing.T) {
	info, tree := ParsePGNTree(pgnTreeFixture)
	if info.Event != "Test" || len(tree) != 1 || tree[0].SAN != "e4" {
		t.Fatalf("tags/movetext lost: %+v %+v", info, tree)
	}
	secondNode := tree[0].Variations[0]
	if tree[0].Comment != "Merkez" || len(tree[0].NAGs) != 1 || len(tree[0].Arrows) != 1 || len(tree[0].Highlights) != 1 {
		t.Fatalf("root annotations lost: %+v", tree[0])
	}
	if tree[0].NodeID != "1" || secondNode.NodeID != "2" {
		t.Fatalf("unstable node identity: %+v %+v", tree[0], secondNode)
	}
	if len(secondNode.SideVariations) != 1 || secondNode.SideVariations[0].SAN != "c5" || secondNode.SideVariations[0].Comment != "Sicilya" {
		t.Fatalf("nested variation lost: %+v", secondNode.SideVariations)
	}
	first := ExportPGNTree(info, tree)
	secondInfo, secondTree := ParsePGNTree(first)
	second := ExportPGNTree(secondInfo, secondTree)
	if first != second {
		t.Fatalf("round trip changed bytes:\n%s\n---\n%s", first, second)
	}
	if !strings.Contains(first, "$1") || !strings.Contains(first, "[%cal e2e4]") || !strings.Contains(first, "[%csl e4]") {
		t.Fatalf("annotation lost on export: %s", first)
	}
}

func TestPGNAnnotationRetention(t *testing.T) {
	pgn := `[Event "T"]
[Variant "atomic"]
[FEN "8/8/8/8/8/8/5k2/4K3 w - - 0 1 +atomic"]
1. Kd2 $1 {şah merkeze yaklaşır [%csl e1,d2]} *`
	game, err := ParsePGN(pgn)
	if err != nil {
		t.Fatal(err)
	}
	if game.Variant != "atomic" || game.StartFEN == "" {
		t.Fatalf("variant metadata lost: %+v", game)
	}
	annotation, ok := game.Annotations["1"]
	if !ok || annotation.Comment == "" || len(annotation.NAGs) != 1 || len(annotation.Highlights) < 2 {
		t.Fatalf("annotations lost: %+v", game.Annotations)
	}
	info := PGNInfo{Event: "T", Variant: "atomic", FEN: game.StartFEN, Moves: game.SANs, Result: "*", Annotations: game.Annotations}
	exported := ExportPGN(info)
	if !strings.Contains(exported, "$1") || !strings.Contains(exported, "[%csl e1,d2]") || !strings.Contains(exported, "[Variant \"atomic\"]") {
		t.Fatalf("export lost annotations or variant: %s", exported)
	}
}
