package ai

import (
	"sync"
	"sync/atomic"

	"go-satranc/internal/chess"
)

const (
	ttExact = 0
	ttLower = 1
	ttUpper = 2

	ttShards    = 16
	ttShardBits = 18
	ttShardSize = 1 << ttShardBits
	ttShardMask = ttShardSize - 1
)

type ttEntry struct {
	key   uint64
	depth int8
	score int32
	flag  uint8
	move  chess.Move
}

type ttShard struct {
	mu      sync.Mutex
	entries [ttShardSize]ttEntry
	gen     uint32
	fill    uint64
}

var (
	tt          [ttShards]ttShard
	ttGen       uint32
	ttTotalFill uint64
)

func shardFor(key uint64) *ttShard {
	return &tt[key&(ttShards-1)]
}

func incrementGen() {
	atomic.AddUint32(&ttGen, 1)
	for i := range tt {
		atomic.StoreUint32(&tt[i].gen, ttGen)
	}
}

func ClearTT() {
	incrementGen()
	for i := range tt {
		tt[i].mu.Lock()
		for j := range tt[i].entries {
			tt[i].entries[j] = ttEntry{}
		}
		tt[i].fill = 0
		tt[i].mu.Unlock()
	}
	atomic.StoreUint64(&ttTotalFill, 0)
}

func TTStore(entry ttEntry) {
	shard := shardFor(entry.key)
	shard.mu.Lock()
	idx := entry.key & ttShardMask
	old := shard.entries[idx]
	if old.key == entry.key && int(old.depth) > int(entry.depth) && old.flag == ttExact {
		shard.mu.Unlock()
		return
	}
	shard.entries[idx] = entry
	shard.fill++
	atomic.AddUint64(&ttTotalFill, 1)
	shard.mu.Unlock()
}

func TTProbe(key uint64, depth int, alpha, beta, ply int) (chess.Move, int, bool, bool) {
	shard := shardFor(key)
	shard.mu.Lock()
	e := shard.entries[key&ttShardMask]
	shard.mu.Unlock()

	if e.key != key {
		return chess.Move{}, 0, false, false
	}
	move := e.move
	if int(e.depth) < depth {
		return move, 0, false, true
	}
	score := int(e.score)
	if score >= mateThreshold {
		score -= ply
	} else if score <= -mateThreshold {
		score += ply
	}
	switch e.flag {
	case ttExact:
		return move, score, true, true
	case ttLower:
		if score >= beta {
			return move, beta, true, true
		}
	case ttUpper:
		if score <= alpha {
			return move, alpha, true, true
		}
	}
	return move, 0, false, true
}

func TTFill() uint64 {
	return atomic.LoadUint64(&ttTotalFill)
}

func TTGeneration() uint32 {
	return atomic.LoadUint32(&ttGen)
}

func ttStore(entry ttEntry) { TTStore(entry) }

func ttProbe(key uint64, depth int, alpha, beta, ply int) (chess.Move, int, bool, bool) {
	return TTProbe(key, depth, alpha, beta, ply)
}
