package ai

import (
	"fmt"
	"os"
	"strconv"
	"strings"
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
	// DefaultTTMemoryMB is the right-sized default for constrained devices.
	// CHESS_TT_MB can raise it to 128 MB or more on capable machines.
	DefaultTTMemoryMB = 16
	ttMaxBits         = 22
	ttMinBits         = 8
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

// ttTable is one immutable TT geometry: the shard slice, the per-shard
// entry mask and the shard-selection shift always belong together.
// ConfigureTT publishes a whole ttTable through ttPublished so a hot-path
// store/probe observes one consistent triple even while a resize is in
// flight (MINIPRO-4). Previously the slice header and mask were plain
// writes raced by unsynchronised reads, which could tear the header or
// index a smaller new table with the old mask and panic the search
// goroutine.
type ttTable struct {
	shards []ttShard
	mask   uint64
	bits   int
}

var (
	ttPublished atomic.Pointer[ttTable]
	ttGen       uint32
	ttTotalFill uint64
	// ttConfigMu only serialises ConfigureTT calls against each other;
	// readers never take it.
	ttConfigMu sync.RWMutex
)

func currentTTTable() *ttTable { return ttPublished.Load() }

func init() {
	mb := DefaultTTMemoryMB
	if value := strings.TrimSpace(os.Getenv("CHESS_TT_MB")); value != "" {
		if n, err := strconv.Atoi(value); err == nil && n > 0 {
			mb = n
		}
	}
	if err := ConfigureTTMemoryMB(mb); err != nil {
		_ = ConfigureTT(ttShards, 14)
	}
}

// ConfigureTTMemoryMB sizes the table to at most mb megabytes. The per-shard
// entry count is always a power of two, so index masking stays within bounds.
func ConfigureTTMemoryMB(mb int) error {
	if mb < 1 {
		return fmt.Errorf("tt memory must be at least 1 MB, got %d", mb)
	}
	entryBytes := int64(unsafe.Sizeof(ttEntry{}))
	budget := int64(mb) * 1024 * 1024
	targetEntries := budget / entryBytes
	shards := ttShards
	if targetEntries < int64(shards)*(1<<ttMinBits) {
		shards = 1
	}
	perShard := targetEntries / int64(shards)
	bits := ttMinBits
	for bits < ttMaxBits && (int64(1)<<(bits+1)) <= perShard {
		bits++
	}
	return ConfigureTT(shards, bits)
}

// ConfigureTT resizes the shared table. It is safe to call concurrently
// with searches (MINIPRO-4): the new geometry is published atomically and
// in-flight probes/stores finish against the snapshot they loaded;
// entries written to a superseded table are simply orphaned. Callers
// that need a quiescent table (tests) still clear it afterwards. Maximum
// bits are capped so a misconfiguration cannot exhaust memory; the
// returned byte count is available through TTMemoryBytes.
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
	ttPublished.Store(&ttTable{shards: store, mask: uint64(1<<bits - 1), bits: bits})
	atomic.AddUint32(&ttGen, 1)
	atomic.StoreUint64(&ttTotalFill, 0)
	return nil
}

// TTConfig reports the current shard count and bits per shard.
func TTConfig() (int, int) {
	table := currentTTTable()
	if table == nil {
		return 0, ttMinBits
	}
	return len(table.shards), table.bits
}

// TTMemoryBytes reports the exact allocated size of the table entries.
func TTMemoryBytes() uint64 {
	table := currentTTTable()
	if table == nil {
		return 0
	}
	return uint64(len(table.shards)) * (1 << table.bits) * uint64(unsafe.Sizeof(ttEntry{}))
}

// RuleAwareKey mixes position hash with halfmove clock and repetition count so
// draw scores from a different rule context cannot be reused.
func RuleAwareKey(hash uint64, halfmove, repetitions int) uint64 {
	const halfMul = 0x9E3779B97F4A7C15
	const repMul = 0xBF58476D1CE4E5B9
	return hash ^ uint64(uint16(halfmove))*halfMul ^ uint64(uint16(repetitions))*repMul
}

// shardFor uses the HIGH key bits for sharding while the low bits select the
// slot inside a shard. Using the same low bits for both collapses the table to
// a single shard's worth of distinct slots. It returns the shard and the
// entry mask from the same published table snapshot.
func shardFor(key uint64) (*ttShard, uint64) {
	table := currentTTTable()
	if table == nil || len(table.shards) == 0 {
		return nil, 0
	}
	return &table.shards[(key>>uint(table.bits))&uint64(len(table.shards)-1)], table.mask
}

func incrementGen() {
	atomic.AddUint32(&ttGen, 1)
}

func ClearTT() {
	incrementGen()
	table := currentTTTable()
	if table == nil {
		return
	}
	for i := range table.shards {
		table.shards[i].mu.Lock()
		for j := range table.shards[i].entries {
			table.shards[i].entries[j] = ttEntry{}
		}
		atomic.StoreUint64(&table.shards[i].fill, 0)
		table.shards[i].mu.Unlock()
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
	shard, mask := shardFor(entry.key)
	if shard == nil {
		return
	}
	shard.mu.Lock()
	idx := entry.key & mask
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
	shard, mask := shardFor(key)
	if shard == nil {
		return chess.Move{}, 0, false, false
	}
	shard.mu.Lock()
	e := shard.entries[key&mask]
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
	table := currentTTTable()
	if table == nil {
		return 0
	}
	total := uint64(0)
	for i := range table.shards {
		total += atomic.LoadUint64(&table.shards[i].fill)
	}
	return total
}

// TTTotalFill mirrors TTFill but is maintained incrementally so callers can
// check accounting consistency without walking every shard.
func TTTotalFill() uint64 { return atomic.LoadUint64(&ttTotalFill) }

// ttHashFullPermill reports table occupancy in UCI permill units (0..1000).
func ttHashFullPermill() int {
	shards, bits := TTConfig()
	total := uint64(shards) << uint(bits)
	if total == 0 {
		return 0
	}
	full := TTFill() * 1000 / total
	if full > 1000 {
		full = 1000
	}
	return int(full)
}

func TTGeneration() uint32 { return atomic.LoadUint32(&ttGen) }
