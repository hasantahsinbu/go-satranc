package ai

import (
	"sync"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestSearchDetailedWithOptionsReportsCompletedDepthsAndRespectsNodes(t *testing.T) {
	p := chess.NewGame()
	cfg := Levels[6]
	cfg.Workers = 1
	var mu sync.Mutex
	var infos []SearchInfo
	opts := SearchOptions{
		MaxNodes: 2500,
		Reporter: func(info SearchInfo) {
			mu.Lock()
			infos = append(infos, info)
			mu.Unlock()
		},
	}
	res := SearchDetailedWithOptions(p, cfg, time.Now().Add(2*time.Second), nil, nil, opts)
	if res.Move == (chess.Move{}) {
		t.Fatal("no move returned")
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m == res.Move {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("illegal move %v", res.Move)
	}
	if res.Nodes > 2500 {
		t.Fatalf("node cap exceeded: %d", res.Nodes)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(infos) == 0 {
		t.Fatal("reporter was never called")
	}
	for i, info := range infos {
		if info.Depth < 0 {
			t.Fatalf("negative depth: %+v", info)
		}
		if i > 0 && info.Depth < infos[i-1].Depth && info.Depth != infos[i-1].Depth {
			// The final line may repeat the last completed depth, never go back.
			t.Fatalf("depth regressed: %d after %d", info.Depth, infos[i-1].Depth)
		}
		if info.Nodes > 2500 {
			t.Fatalf("reported nodes exceed cap: %+v", info)
		}
		for _, uci := range info.PV {
			// The first PV move is from the root; later plies need the
			// position after the earlier moves, but every token must at least
			// be a syntactically valid UCI move.
			if len(uci) < 4 {
				t.Fatalf("malformed PV token %q", uci)
			}
		}
	}
	last := infos[len(infos)-1]
	if last.Depth != res.Depth {
		t.Fatalf("final report depth %d != result depth %d", last.Depth, res.Depth)
	}
}

func TestSearchParallelWithOptionsReportsMonotonicDepths(t *testing.T) {
	p := chess.NewGame()
	cfg := Levels[5]
	cfg.Workers = 2
	var mu sync.Mutex
	var depths []int
	var final SearchInfo
	opts := SearchOptions{
		MaxNodes: 4000,
		Reporter: func(info SearchInfo) {
			mu.Lock()
			depths = append(depths, info.Depth)
			final = info
			mu.Unlock()
		},
	}
	res := SearchParallelWithOptions(p, cfg, time.Now().Add(2*time.Second), nil, nil, 2, opts)
	if res.Move == (chess.Move{}) {
		t.Fatal("no move returned")
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m == res.Move {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("illegal move %v", res.Move)
	}
	if res.Nodes > 4000 {
		t.Fatalf("parallel node cap exceeded: %d", res.Nodes)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(depths) == 0 {
		t.Fatal("parallel reporter was never called")
	}
	for i := 1; i < len(depths); i++ {
		if depths[i] < depths[i-1] {
			t.Fatalf("parallel depths regressed: %v", depths)
		}
	}
	if final.Depth != res.Depth {
		t.Fatalf("final reported depth %d != result depth %d", final.Depth, res.Depth)
	}
}

func TestSearchOptionsZeroValueMatchesLegacy(t *testing.T) {
	p := chess.NewGame()
	cfg := Levels[5]
	cfg.Workers = 1
	cfg.MaxDepth = 2
	deadline := time.Now().Add(2 * time.Second)
	legacy := SearchDetailedWithHistory(p, cfg, deadline, nil, nil)
	withOptions := SearchDetailedWithOptions(p, cfg, deadline, nil, nil, SearchOptions{})
	if legacy.Depth != withOptions.Depth {
		t.Fatalf("depth changed: legacy=%d options=%d", legacy.Depth, withOptions.Depth)
	}
	if legacy.Score != withOptions.Score || legacy.Move != withOptions.Move {
		t.Fatalf("zero options changed the search result: %+v vs %+v", legacy, withOptions)
	}
}

func TestSearchNodeOneReturnsLegalFallback(t *testing.T) {
	p := chess.NewGame()
	cfg := Levels[9]
	cfg.Workers = 1
	res := SearchDetailedWithOptions(p, cfg, time.Now().Add(time.Second), nil, nil,
		SearchOptions{MaxNodes: 1})
	if res.Move == (chess.Move{}) {
		t.Fatal("no fallback move")
	}
	legal := false
	for _, m := range chess.GenerateLegalMoves(&p) {
		if m == res.Move {
			legal = true
		}
	}
	if !legal {
		t.Fatalf("fallback %v is illegal", res.Move)
	}
	if res.Nodes > 1 {
		t.Fatalf("node cap exceeded by %d", res.Nodes)
	}
}
