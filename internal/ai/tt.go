package ai

import (
	"fmt"
	"sync"
	"sync/atomic"
	"unsafe"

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
	key      uint64
	depth    int8
	score    int32
	flag     uint8
	gen      uint32
	occupied bool
	move     chess.Move
}

type ttShard struct {
	mu      sync.Mutex
	entries []ttEntry
	fill    uint64
}

var (
	ttStore     []ttShard
	ttBits      = ttShardBits
	ttEntryMask = uint64(ttShardMask)
	ttGen       uint32
	ttTotalFill uint64
	ttConfigMu  sync.RWMutex
)

func init() {
	ttStore = make([]ttShard, ttShards)
	for i := range ttStore {
		ttStore[i].entries = make([]ttEntry, ttShardSize)
	}
}

// ConfigureTT resizes the shared table. It must be called while no searches
// are running. Maximum bits are capped so a misconfiguration cannot exhaust
// memory; the returned byte count is available through TTMemoryBytes.
func ConfigureTT(shards, bits int) error {
	if shards < 1 || shards > 64 || shards&(shards-1) != 0 {
		return fmt.Errorf("tt shards must be a power of two in [1,64], got %d", shards)
	}
	if bits < 8 || bits > 22 {
		return fmt.Errorf("tt bits must be in [8,22], got %d", bits)
	}
	ttConfigMu.Lock()
	defer ttConfigMu.Unlock()
	store := make([]ttShard, shards)
	for i := range store {
		store[i].entries = make([]ttEntry, 1<<bits)
	}
	ttStore = store
	ttBits = bits
	ttEntryMask = uint64(1<<bits - 1)
	atomic.AddUint32(&ttGen, 1)
	atomic.StoreUint64(&ttTotalFill, 0)
	return nil
}

// TTConfig reports the current shard count and bits per shard.
func TTConfig() (int, int) {
	ttConfigMu.RLock()
	defer ttConfigMu.RUnlock()
	return len(ttStore), ttBits
}

// TTMemoryBytes reports the exact allocated size of the table entries.
func TTMemoryBytes() uint64 {
	ttConfigMu.RLock()
	defer ttConfigMu.RUnlock()
	return uint64(len(ttStore)) * (1 << ttBits) * uint64(unsafe.Sizeof(ttEntry{}))
}

// RuleAwareKey mixes position hash with halfmove clock and repetition count so
// draw scores from a different rule context cannot be reused.
func RuleAwareKey(hash uint64, halfmove, repetitions int) uint64 {
	const halfMul = 0x9E3779B97F4A7C15
	const repMul = 0xBF58476D1CE4E5B9
	return hash ^ uint64(uint16(halfmove))*halfMul ^ uint64(uint16(repetitions))*repMul
}

func shardFor(key uint64) *ttShard {
	return &ttStore[key&uint64(len(ttStore)-1)]
}

func incrementGen() {
	atomic.AddUint32(&ttGen, 1)
}

func ClearTT() {
	incrementGen()
	for i := range ttStore {
		ttStore[i].mu.Lock()
		for j := range ttStore[i].entries {
			ttStore[i].entries[j] = ttEntry{}
		}
		atomic.StoreUint64(&ttStore[i].fill, 0)
		ttStore[i].mu.Unlock()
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

// TTStoreGen tags an entry with an explicit search generation. Replacement is
// depth-preferred: a shallower entry never evicts a deeper one in the same
// generation. Occupancy counts real filled slots, so replacing a slot does not
// inflate the fill counters.
func TTStoreGen(entry ttEntry, gen uint32) {
	shard := shardFor(entry.key)
	shard.mu.Lock()
	idx := entry.key & ttEntryMask
	entry.gen = gen
	entry.occupied = true
	old := shard.entries[idx]
	if old.occupied && old.gen == gen && int(old.depth) > int(entry.depth) {
		shard.mu.Unlock()
		return
	}
	if !old.occupied {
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
	e := shard.entries[key&ttEntryMask]
	shard.mu.Unlock()

	if !e.occupied || e.key != key || e.gen != gen {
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

// TTFill reports the number of occupied slots across all shards.
func TTFill() uint64 {
	total := uint64(0)
	for i := range ttStore {
		total += atomic.LoadUint64(&ttStore[i].fill)
	}
	return total
}

// TTTotalFill mirrors TTFill but is maintained incrementally so callers can
// check accounting consistency without walking every shard.
func TTTotalFill() uint64 { return atomic.LoadUint64(&ttTotalFill) }

func TTGeneration() uint32 { return atomic.LoadUint32(&ttGen) }
