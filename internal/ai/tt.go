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
	gen   uint32
	move  chess.Move
}

type ttShard struct {
	mu      sync.Mutex
	entries [ttShardSize]ttEntry
	fill    uint64
}

var (
	tt          [ttShards]ttShard
	ttGen       uint32
	ttTotalFill uint64
)

// RuleAwareKey mixes position hash with halfmove clock and repetition count so
// draw scores from a different rule context cannot be reused.
func RuleAwareKey(hash uint64, halfmove, repetitions int) uint64 {
	const halfMul = 0x9E3779B97F4A7C15
	const repMul = 0xBF58476D1CE4E5B9
	return hash ^ uint64(uint16(halfmove))*halfMul ^ uint64(uint16(repetitions))*repMul
}

func shardFor(key uint64) *ttShard {
	return &tt[key&(ttShards-1)]
}

func incrementGen() {
	atomic.AddUint32(&ttGen, 1)
}

func ClearTT() {
	incrementGen()
	for i := range tt {
		tt[i].mu.Lock()
		for j := range tt[i].entries {
			tt[i].entries[j] = ttEntry{}
		}
		atomic.StoreUint64(&tt[i].fill, 0)
		tt[i].mu.Unlock()
	}
	atomic.StoreUint64(&ttTotalFill, 0)
}

// NewTTSearch allocates a generation token for one search. Each search keeps
// its own token, so a concurrent search cannot invalidate its entries: only
// entries tagged with the same token are visible to a probe. Tokens are cheap
// integers, so no per-search table is allocated.
func NewTTSearch() uint32 {
	return atomic.AddUint32(&ttGen, 1)
}

// TTStoreGen tags an entry with an explicit search generation.
func TTStoreGen(entry ttEntry, gen uint32) {
	shard := shardFor(entry.key)
	shard.mu.Lock()
	idx := entry.key & ttShardMask
	entry.gen = gen
	old := shard.entries[idx]
	if old.key == entry.key && int(old.depth) > int(entry.depth) && old.flag == ttExact && old.gen == gen {
		shard.mu.Unlock()
		return
	}
	if old.key != entry.key || old.gen != gen {
		atomic.AddUint64(&shard.fill, 1)
		atomic.AddUint64(&ttTotalFill, 1)
	}
	shard.entries[idx] = entry
	shard.mu.Unlock()
}

// TTProbeGen reads only entries belonging to the given search generation.
func TTProbeGen(key uint64, depth int, alpha, beta, ply int, gen uint32) (chess.Move, int, bool, bool) {
	shard := shardFor(key)
	shard.mu.Lock()
	e := shard.entries[key&ttShardMask]
	shard.mu.Unlock()

	if e.key != key || e.gen != gen {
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

// TTStore and TTProbe are convenience wrappers for direct table users (tests
// and benchmarks) that have no search token; searches use the Gen variants.
func TTStore(entry ttEntry) { TTStoreGen(entry, atomic.LoadUint32(&ttGen)) }

func TTProbe(key uint64, depth int, alpha, beta, ply int) (chess.Move, int, bool, bool) {
	return TTProbeGen(key, depth, alpha, beta, ply, atomic.LoadUint32(&ttGen))
}

// TTFill reports the number of occupied slots (one per distinct live key)
// across all shards.
func TTFill() uint64 {
	total := uint64(0)
	for i := range tt {
		total += atomic.LoadUint64(&tt[i].fill)
	}
	return total
}

func TTGeneration() uint32 {
	return atomic.LoadUint32(&ttGen)
}
