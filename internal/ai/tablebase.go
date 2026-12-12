package ai

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/ai/tb5"
	"go-satranc/internal/chess"
)

// TablebaseResult is a proven win/draw/loss for the side to move together
// with the distance to mate in plies. Proven=false means the position is not
// covered or the exact solver did not finish before its deadline; callers must
// never treat an unproven result as a draw.
type TablebaseResult struct {
	Supported bool   `json:"supported"`
	Proven    bool   `json:"proven"`
	Signature string `json:"signature,omitempty"`
	WDL       int    `json:"wdl"` // 1 win, 0 draw, -1 loss from the side to move
	DTMPlies  int    `json:"dtmPlies,omitempty"`
	DTMMoves  int    `json:"dtmMoves,omitempty"`
	Source    string `json:"source,omitempty"`
	// Phase 10 additive TB5 fields. Older clients ignore them.
	BestMoveUCI string `json:"bestMoveUci,omitempty"`
	DTZPlies    int    `json:"dtzPlies,omitempty"`
	Material    string `json:"material,omitempty"`
}

const tbMate = 100000

type tbEntry struct {
	Key       uint64 `json:"key"`
	Signature string `json:"signature"`
	WDL       int    `json:"wdl"`
	DTMPlies  int    `json:"dtmPlies"`
	Checksum  uint64 `json:"checksum"`
}

var tbCache = struct {
	sync.Mutex
	entries map[uint64]tbEntry
	loaded  bool
	dir     string
}{entries: make(map[uint64]tbEntry)}

var tbCacheLoadOnce sync.Once

// TablebaseDir resolves the on-disk cache directory. GO_SATRANC_TB_DIR wins;
// otherwise the data directory (or the OS temp directory) is used.
func TablebaseDir() string {
	if v := strings.TrimSpace(os.Getenv("GO_SATRANC_TB_DIR")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GO_SATRANC_DATA_DIR")); v != "" {
		return filepath.Join(v, "tablebase")
	}
	return filepath.Join(os.TempDir(), "go-satranc-tablebase")
}

func ensureTBCacheLoaded() {
	tbCacheLoadOnce.Do(func() {
		dir := TablebaseDir()
		loaded := make(map[uint64]tbEntry)
		if f, err := os.Open(filepath.Join(dir, "cache.jsonl")); err == nil {
			scanner := bufio.NewScanner(f)
			scanner.Buffer(make([]byte, 0, 4096), 1<<20)
			for scanner.Scan() {
				var e tbEntry
				if json.Unmarshal(scanner.Bytes(), &e) != nil || e.Checksum != tbChecksum(e) || e.Signature == "" {
					continue
				}
				loaded[e.Key] = e
			}
			_ = f.Close()
		}
		// Disk I/O happened outside tbCache; the swap is a short locked merge.
		tbCache.Lock()
		tbCache.dir = dir
		for k, v := range loaded {
			tbCache.entries[k] = v
		}
		tbCache.loaded = true
		tbCache.Unlock()
	})
}

func tbChecksum(e tbEntry) uint64 {
	h := fnv.New64a()
	fmt.Fprintf(h, "%x|%s|%d|%d", e.Key, e.Signature, e.WDL, e.DTMPlies)
	return h.Sum64()
}

func tbPersist(e tbEntry) {
	tbCache.Lock()
	dir := tbCache.dir
	tbCache.Unlock()
	if dir == "" {
		return
	}
	if os.MkdirAll(dir, 0o750) != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "cache.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	data, err := json.Marshal(e)
	if err != nil {
		return
	}
	if _, err := f.Write(append(data, '\n')); err != nil {
		return
	}
	_ = f.Sync()
}

// TablebaseSignature returns a canonical material name for one of the seven
// supported endgames, or "" when the position is out of scope.
func TablebaseSignature(p *chess.Position) string {
	if p == nil {
		return ""
	}
	if p.Variant != "" && p.Variant != string(chess.VariantStandard) &&
		p.Variant != string(chess.VariantChess960) {
		return ""
	}
	if p.Castling != 0 || p.EP.Valid() || p.IsCrazyhouse() || p.WhiteChecks != 0 || p.BlackChecks != 0 {
		return ""
	}
	for _, promoted := range p.Promoted {
		if promoted {
			return ""
		}
	}
	type count struct{ q, r, b, n, pawn int }
	var c [2]count
	total := 0
	kings := [2]int{}
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty {
			continue
		}
		total++
		ci := 0
		if pc < 0 {
			ci = 1
		}
		switch chess.PieceType(pc) {
		case chess.King:
			kings[ci]++
		case chess.Queen:
			c[ci].q++
		case chess.Rook:
			c[ci].r++
		case chess.Bishop:
			c[ci].b++
		case chess.Knight:
			c[ci].n++
		case chess.Pawn:
			c[ci].pawn++
		}
	}
	if kings[0] != 1 || kings[1] != 1 || total < 3 || total > 4 {
		return ""
	}
	// Try both orientations so the strong side may be White or Black.
	for strong := 0; strong < 2; strong++ {
		weak := 1 - strong
		s, w := c[strong], c[weak]
		wTotal := w.q + w.r + w.b + w.n + w.pawn
		sTotal := s.q + s.r + s.b + s.n + s.pawn
		name := ""
		switch {
		case sTotal == 1 && wTotal == 0 && s.q == 1:
			name = "KQvK"
		case sTotal == 1 && wTotal == 0 && s.r == 1:
			name = "KRvK"
		case sTotal == 1 && wTotal == 0 && s.pawn == 1:
			name = "KPvK"
		case sTotal == 2 && wTotal == 0 && s.b == 2:
			name = "KBBvK"
		case sTotal == 2 && wTotal == 0 && s.b == 1 && s.n == 1:
			name = "KBNvK"
		case sTotal == 1 && wTotal == 1 && s.q == 1 && w.r == 1:
			if strong == 0 {
				return "KQvKR"
			}
			return "KQvKR"
		case sTotal == 1 && wTotal == 1 && s.r == 1 && w.pawn == 1:
			if strong == 0 {
				return "KRvKP"
			}
			return "KRvKP"
		}
		if name != "" {
			return name
		}
	}
	return ""
}

func isSupportedTablebase(name string) bool {
	switch name {
	case "KQvK", "KRvK", "KPvK", "KBBvK", "KBNvK", "KQvKR", "KRvKP":
		return true
	}
	return false
}

// TablebaseCached returns a proven cached result without starting a search.
// Search uses this cheap probe at shallow nodes; the HTTP endpoint calls the
// full TablebaseProbe to generate missing entries.
func TablebaseCached(p *chess.Position) (TablebaseResult, bool) {
	name := TablebaseSignature(p)
	if name == "" {
		return TablebaseResult{}, false
	}
	ensureTBCacheLoaded()
	key := p.ComputeHash() ^ uint64(p.STM+2)*0x9E3779B97F4A7C15
	tbCache.Lock()
	e, ok := tbCache.entries[key]
	tbCache.Unlock()
	if !ok || e.Signature != name {
		return TablebaseResult{Supported: true, Signature: name}, false
	}
	return resultFromEntry(e, "cache"), true
}

func resultFromEntry(e tbEntry, source string) TablebaseResult {
	return TablebaseResult{Supported: true, Proven: true, Signature: e.Signature,
		WDL: e.WDL, DTMPlies: e.DTMPlies, DTMMoves: (e.DTMPlies + 1) / 2, Source: source}
}

// Four-piece positions can require a longer proof than an HTTP request should
// hold open. They are generated once in the background and cached; callers
// receive Source="generating" until the proof lands.
var tb4Jobs = struct {
	sync.Mutex
	running map[uint64]bool
	closed  bool
	slots   chan struct{}
	wg      sync.WaitGroup
}{running: make(map[uint64]bool), slots: make(chan struct{}, 2)}

var tb4Ctx, tb4Cancel = context.WithCancel(context.Background())

// StopTablebaseGeneration cancels and joins bounded four-piece generators.
func StopTablebaseGeneration() {
	tb4Jobs.Lock()
	tb4Jobs.closed = true
	tb4Jobs.Unlock()
	tb4Cancel()
	tb4Jobs.wg.Wait()
}

func startFourPieceGeneration(name string, p chess.Position) {
	key := p.ComputeHash() ^ uint64(p.STM+2)*0x9E3779B97F4A7C15
	tb4Jobs.Lock()
	if tb4Jobs.closed || tb4Jobs.running[key] || len(tb4Jobs.slots) >= cap(tb4Jobs.slots) {
		tb4Jobs.Unlock()
		return
	}
	tb4Jobs.running[key] = true
	tb4Jobs.slots <- struct{}{}
	tb4Jobs.wg.Add(1)
	tb4Jobs.Unlock()
	go func() {
		defer func() {
			<-tb4Jobs.slots
			tb4Jobs.wg.Done()
		}()
		defer func() {
			tb4Jobs.Lock()
			delete(tb4Jobs.running, key)
			tb4Jobs.Unlock()
		}()
		timeout := 90 * time.Second
		if name == "KBBvK" {
			timeout = 45 * time.Second
		}
		ctx, cancel := context.WithTimeout(tb4Ctx, timeout)
		defer cancel()
		maxDepth := 80
		if name == "KBBvK" {
			maxDepth = 40
		}
		score, proven, timedOut := solveDTM(ctx, p, maxDepth)
		if timedOut || !proven {
			return
		}
		wdl, dtm := 0, 0
		switch {
		case score >= tbMate-1000:
			wdl, dtm = 1, tbMate-score
		case score <= -tbMate+1000:
			wdl, dtm = -1, tbMate+score
		}
		e := tbEntry{Key: key, Signature: name, WDL: wdl, DTMPlies: dtm}
		e.Checksum = tbChecksum(e)
		ensureTBCacheLoaded()
		tbCache.Lock()
		tbCache.entries[key] = e
		tbCache.Unlock()
		tbPersist(e)
	}()
}

// TablebaseProbe returns an exact result for a supported endgame. Three-piece
// tables are solved by bounded retrograde iteration; four-piece positions use
// the same distance-to-mate recurrence with a cycle-aware transposition table
// and a hard deadline. Unsupported or timed-out positions return Proven=false.
func TablebaseProbe(p *chess.Position, timeout time.Duration) TablebaseResult {
	// Phase 10 TB5: the four-slot materials KQvKP/KRvKP (and the five-piece
	// materials when their exact files exist) are probed before the legacy
	// bounded path. A missing table is reported as unproven, never as a draw.
	if _, ok := tb5.MaterialFor(p); ok {
		if res, supported := tb5.Probe(p); supported {
			out := TablebaseResult{Supported: true, Proven: res.Proven, WDL: int(res.WDL),
				DTMPlies: res.DTMPlies, DTMMoves: (res.DTMPlies + 1) / 2, Source: res.Source,
				Signature: string(res.Material), Material: string(res.Material),
				BestMoveUCI: res.BestMoveUCI, DTZPlies: res.DTMPlies}
			if res.Proven {
				return out
			}
			if res.Source == "missing" {
				return out
			}
		}
	}
	name := TablebaseSignature(p)
	if !isSupportedTablebase(name) {
		return TablebaseResult{Supported: false, Signature: name}
	}
	if cached, ok := TablebaseCached(p); ok {
		return cached
	}
	if name == "KQvK" || name == "KRvK" || name == "KPvK" {
		if tr, ok := probeThreePiece(name, p); ok {
			// Persist the proven retrograde result so subsequent calls remain
			// cheap even after a restart.
			e := tbEntry{Key: p.ComputeHash() ^ uint64(p.STM+2)*0x9E3779B97F4A7C15,
				Signature: name, WDL: tr.WDL, DTMPlies: tr.DTMPlies}
			e.Checksum = tbChecksum(e)
			ensureTBCacheLoaded()
			tbCache.Lock()
			tbCache.entries[e.Key] = e
			tbCache.Unlock()
			tbPersist(e)
			return tr
		}
	}
	if name == "KBBvK" || name == "KBNvK" || name == "KQvKR" || name == "KRvKP" {
		startFourPieceGeneration(name, p.Clone())
		return TablebaseResult{Supported: true, Signature: name, Source: "generating"}
	}
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	key := p.ComputeHash() ^ uint64(p.STM+2)*0x9E3779B97F4A7C15
	maxDepth := 64
	if name == "KBBvK" || name == "KBNvK" || name == "KQvKR" || name == "KRvKP" {
		maxDepth = 80
	}
	score, proven, timedOut := solveDTM(ctx, p.Clone(), maxDepth)
	if timedOut || !proven {
		return TablebaseResult{Supported: true, Signature: name, Source: "timeout"}
	}
	wdl, dtm := 0, 0
	switch {
	case score >= tbMate-1000:
		wdl = 1
		dtm = tbMate - score
	case score <= -tbMate+1000:
		wdl = -1
		dtm = tbMate + score
	default:
		wdl = 0
	}
	e := tbEntry{Key: key, Signature: name, WDL: wdl, DTMPlies: dtm}
	e.Checksum = tbChecksum(e)
	ensureTBCacheLoaded()
	tbCache.Lock()
	tbCache.entries[key] = e
	tbCache.Unlock()
	tbPersist(e)
	return resultFromEntry(e, "generated")
}

// solveDTM iteratively deepens the exact distance-to-mate recurrence. At the
// final depth a score of zero means no forced mate exists within the proven
// bound for these seven small endgames.
func solveDTM(ctx context.Context, pos chess.Position, maxDepth int) (int, bool, bool) {
	for depth := 1; depth <= maxDepth; depth++ {
		if ctx.Err() != nil {
			return 0, false, true
		}
		s := &dtmSearcher{ctx: ctx, tt: make(map[uint64]dtmTT), path: make(map[uint64]int)}
		score := s.search(&pos, depth, -tbMate, tbMate, 0)
		if s.aborted {
			return 0, false, true
		}
		if score >= tbMate-1000 || score <= -tbMate+1000 {
			return score, true, false
		}
	}
	return 0, true, false
}

type dtmTT struct {
	depth int
	score int
	flag  int8 // 0 exact, 1 lower, 2 upper
}

type dtmSearcher struct {
	ctx     context.Context
	tt      map[uint64]dtmTT
	path    map[uint64]int
	nodes   int
	aborted bool
}

func (s *dtmSearcher) search(p *chess.Position, depth, alpha, beta, ply int) int {
	s.nodes++
	if s.nodes&1023 == 0 && s.ctx.Err() != nil {
		s.aborted = true
		return 0
	}
	if depth <= 0 {
		return 0
	}
	moves := chess.GenerateLegalMoves(p)
	if len(moves) == 0 {
		if chess.InCheck(p) {
			return -tbMate + ply
		}
		return 0
	}
	if chess.InsufficientMaterial(p) && p.IsStandardChess() {
		return 0
	}
	// A repeated position is a draw for exact DTM purposes; the 50/75 move
	// rules are handled by the caller's normal search, not by this proof.
	if s.path[p.Hash] > 0 {
		return 0
	}
	key := p.Hash ^ uint64(depth)*0x9E3779B97F4A7C15
	if e, ok := s.tt[key]; ok && e.depth >= depth {
		switch e.flag {
		case 0:
			return e.score
		case 1:
			if e.score >= beta {
				return e.score
			}
		case 2:
			if e.score <= alpha {
				return e.score
			}
		}
	}
	origAlpha, origBeta := alpha, beta
	best := -tbMate
	s.path[p.Hash]++
	for _, m := range moves {
		u := chess.MakeMove(p, m)
		score := -s.search(p, depth-1, -beta, -alpha, ply+1)
		chess.UnmakeMove(p, m, u)
		if s.aborted {
			s.path[p.Hash]--
			return 0
		}
		if score > best {
			best = score
		}
		if score > alpha {
			alpha = score
		}
		if alpha >= beta {
			break
		}
	}
	s.path[p.Hash]--
	flag := int8(0)
	if best <= origAlpha {
		flag = 2
	} else if best >= origBeta {
		flag = 1
	}
	s.tt[key] = dtmTT{depth: depth, score: best, flag: flag}
	return best
}

// TablebaseScore converts a proven result into a search score relative to the
// side to move, or returns ok=false when the result cannot be used safely.
func TablebaseScore(r TablebaseResult) (int, bool) {
	if !r.Supported || !r.Proven {
		return 0, false
	}
	switch r.WDL {
	case 1:
		return MATE - min(r.DTMPlies, 900), true
	case -1:
		return -MATE + min(r.DTMPlies, 900), true
	default:
		return 0, true
	}
}

// TablebaseInfo is the HTTP DTO shell used by the server package.
func TablebaseInfo(p *chess.Position, timeout time.Duration) TablebaseResult {
	return TablebaseProbe(p, timeout)
}

// ClearTablebaseCache removes in-memory entries (tests only).
func ClearTablebaseCache() {
	ensureTBCacheLoaded()
	tbCache.Lock()
	tbCache.entries = make(map[uint64]tbEntry)
	tbCache.Unlock()
}

// tablebaseCacheStats reports the number of cached entries for diagnostics.
func tablebaseCacheStats() (int, string) {
	ensureTBCacheLoaded()
	tbCache.Lock()
	defer tbCache.Unlock()
	return len(tbCache.entries), tbCache.dir
}

// TablebaseCacheSummary is exposed by /api/metrics.
func TablebaseCacheSummary() string {
	n, dir := tablebaseCacheStats()
	return strconv.Itoa(n) + "@" + dir
}
