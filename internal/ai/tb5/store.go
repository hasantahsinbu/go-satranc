package tb5

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// Result is a proven five-piece probe result from the actual side to move.
type Result struct {
	Material    Material   `json:"material,omitempty"`
	WDL         WDL        `json:"wdl"`
	DTMPlies    int        `json:"dtmPlies,omitempty"`
	BestMove    chess.Move `json:"-"`
	BestMoveUCI string     `json:"bestMove,omitempty"`
	Proven      bool       `json:"proven"`
	Source      string     `json:"source,omitempty"`
}

type loadedTable struct {
	material Material
	dir      string
	wdl      []int8
	dtm      []uint16
	used     time.Time
}

var tableCache = struct {
	sync.Mutex
	entries map[Material]*loadedTable
	order   []Material
}{entries: make(map[Material]*loadedTable)}

func loadTable(m Material) (*loadedTable, error) {
	dir := TablebaseDir()
	tableCache.Lock()
	if t, ok := tableCache.entries[m]; ok && t.dir == dir {
		t.used = time.Now()
		tableCache.Unlock()
		return t, nil
	}
	tableCache.Unlock()
	mf := loadManifest(dir)
	entry, ok := manifestEntryFor(mf, m)
	if !ok || !entry.Complete || !entry.Verified {
		return nil, os.ErrNotExist
	}
	path := filepath.Join(dir, string(m)+".tb5")
	_, wdl, dtm, _, err := readTableFile(path)
	if err != nil {
		return nil, err
	}
	t := &loadedTable{material: m, dir: dir, wdl: wdl, dtm: dtm, used: time.Now()}
	tableCache.Lock()
	tableCache.entries[m] = t
	tableCache.order = append(tableCache.order, m)
	// Bound the cache to two materials by least-recent use.
	for len(tableCache.order) > 2 {
		oldest := tableCache.order[0]
		tableCache.order = tableCache.order[1:]
		if old := tableCache.entries[oldest]; old != nil && old != t {
			delete(tableCache.entries, oldest)
		}
	}
	tableCache.Unlock()
	return t, nil
}

// canonicalQuery maps a real position to the canonical strong-White tuple.
func canonicalQuery(m Material, p *chess.Position, strong chess.Color) (sk, wk, p1, p2 int, stm int, ok bool) {
	var strongSq, weakSq []int
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := p.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		if (pc > 0) == (strong == chess.White) {
			strongSq = append(strongSq, sq64(sq))
		} else {
			weakSq = append(weakSq, sq64(sq))
		}
	}
	if len(strongSq) != 1 || len(weakSq) != 1 {
		return 0, 0, 0, 0, 0, false
	}
	if strong == chess.White {
		sk, wk = sq64(p.KingSq[0]), sq64(p.KingSq[1])
		p1, p2 = strongSq[0], weakSq[0]
		stm = boolToInt(p.STM == chess.Black)
	} else {
		sk = rotate180(sq64(p.KingSq[1]))
		wk = rotate180(sq64(p.KingSq[0]))
		p1 = rotate180(strongSq[0])
		p2 = rotate180(weakSq[0])
		stm = boolToInt(p.STM == chess.White)
	}
	sk, wk, p1, p2, _ = canonicalSlots(sk, wk, p1, p2)
	return sk, wk, p1, p2, stm, true
}

func lookupSlot(t *loadedTable, sk, wk, p1, p2, stm int) (int8, uint16, bool) {
	idx := slotIndex(sk, wk, p1, p2, stm)
	if idx < 0 || idx >= len(t.wdl) {
		return threeInvalid, dtmNone, false
	}
	w := t.wdl[idx]
	if w == threeInvalid || w == threeUnknown {
		return w, dtmNone, false
	}
	return w, t.dtm[idx], true
}

// Probe returns a proven result for a supported 4/5-piece material when its
// table is complete and verified. A missing table is never reported as a draw.
func Probe(p *chess.Position) (Result, bool) {
	m, strong, ok := materialFor(p)
	if !ok {
		return Result{WDL: 0, Proven: false, Source: "unsupported"}, false
	}
	sk, wk, p1, p2, stm, ok := canonicalQuery(m, p, strong)
	if !ok {
		return Result{Material: m, WDL: 0, Proven: false, Source: "invalid"}, false
	}
	if m != KQvKP && m != KRvKP {
		return Result{Material: m, Proven: false, Source: "missing"}, true
	}
	t, err := loadTable(m)
	if err != nil {
		return Result{Material: m, Proven: false, Source: "missing"}, true
	}
	w, d, ok := lookupSlot(t, sk, wk, p1, p2, stm)
	if !ok {
		return Result{Material: m, Proven: false, Source: "invalid"}, true
	}
	res := Result{Material: m, WDL: wdlFromInt(w), DTMPlies: int(d), Proven: true, Source: "tb5"}
	if mv, ok := bestMove(p, t, m, w, int(d)); ok {
		res.BestMove = mv
		res.BestMoveUCI = uciOf(mv)
	}
	return res, true
}

func wdlFromInt(v int8) WDL {
	switch v {
	case threeWin:
		return Win
	case threeLoss:
		return Loss
	default:
		return Draw
	}
}

func wdlToInt(v WDL) int8 {
	switch v {
	case Win:
		return threeWin
	case Loss:
		return threeLoss
	default:
		return threeDraw
	}
}

// bestMove selects a move that preserves the exact WDL and follows DTM rules.
func bestMove(p *chess.Position, t *loadedTable, m Material, target int8, targetDTM int) (chess.Move, bool) {
	moves := chess.GenerateLegalMoves(p)
	if len(moves) == 0 {
		return chess.Move{}, false
	}
	best := chess.Move{}
	bestDTM := 0
	found := false
	for _, mv := range moves {
		cw, cd, ok := childResult(p, mv, t)
		if !ok {
			continue
		}
		if !preserves(target, cw) {
			continue
		}
		if !found || betterMove(target, int(cd), cw, int(bestDTM), moves, mv, best) {
			best, bestDTM, found = mv, int(cd), true
		}
	}
	if !found {
		// Missing sub-tables can leave every candidate unresolved. Never
		// publish an arbitrary legal move as if it preserved the exact result;
		// the WDL/DTM proof remains valid without a best-move claim.
		return chess.Move{}, false
	}
	return best, true
}

func preserves(root, child int8) bool {
	switch root {
	case threeWin:
		return child == threeLoss
	case threeLoss:
		return child == threeWin
	default:
		return child == threeDraw
	}
}

func betterMove(target int8, candDTM int, candWDL int8, bestDTM int, moves []chess.Move, cand, best chess.Move) bool {
	if candWDL == threeLoss && target == threeWin {
		if candDTM != bestDTM {
			return candDTM < bestDTM
		}
	}
	if candWDL == threeWin && target == threeLoss {
		if candDTM != bestDTM {
			return candDTM > bestDTM
		}
	}
	_ = moves
	return uciOf(cand) < uciOf(best)
}

// childResult resolves the exact result of a move that stays in the same
// material or reaches a three-piece table. For a root win the child is a loss,
// and the returned DTM is the child's DTM.
func childResult(p *chess.Position, mv chess.Move, t *loadedTable) (int8, uint16, bool) {
	if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
		return captureResultCached(p, mv)
	}
	child := p.Clone()
	chess.MakeMove(&child, mv)
	if len(chess.GenerateLegalMoves(&child)) == 0 {
		if chess.InCheck(&child) {
			return threeLoss, 0, true
		}
		return threeDraw, dtmNone, true
	}
	m2, strong2, ok := materialFor(&child)
	if !ok || m2 != t.material {
		// A non-capture move can still promote; promotion was handled above.
		return threeUnknown, dtmNone, false
	}
	sk, wk, p1, p2, stm, ok := canonicalQuery(m2, &child, strong2)
	if !ok {
		return threeUnknown, dtmNone, false
	}
	return lookupSlot(t, sk, wk, p1, p2, stm)
}

// captureResultCached resolves capture/promotion edges without building a
// missing four-piece table during an HTTP probe.
func captureResultCached(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
	child := p.Clone()
	chess.MakeMove(&child, mv)
	nonKings := 0
	for sq := chess.Square(0); sq < 128; sq++ {
		if sq&0x88 != 0 {
			continue
		}
		pc := child.Board[sq]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		nonKings++
	}
	switch nonKings {
	case 0:
		return threeDraw, dtmNone, true
	case 1:
		return threeFromBoard(&child)
	case 2:
		m, _, ok := fourMaterialFor(&child)
		if !ok {
			return threeUnknown, dtmNone, false
		}
		return fourLookupCached(m, &child)
	default:
		return threeUnknown, dtmNone, false
	}
}

func uciOf(m chess.Move) string {
	if m.Flags.Has(chess.FlagDrop) {
		return strings.ToUpper(chess.PieceLetter(m.Promo)) + "@" + chess.SquareName(m.To)
	}
	out := chess.SquareName(m.From) + chess.SquareName(m.To)
	if m.Flags.Has(chess.FlagPromotion) && m.Promo != chess.Empty {
		out += strings.ToLower(chess.PieceLetter(m.Promo))
	}
	return out
}

// RunCLI implements `--gen-tb5`. It never starts storage or HTTP.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("gen-tb5", flag.ContinueOnError)
	fs.SetOutput(stderr)
	dir := fs.String("tb5-dir", "", "tablebase directory")
	endgames := fs.String("tb5-endgames", "KQvKP,KRvKP,KRPvKR,KBBvKN,KQPvKQ", "comma-separated materials")
	threads := fs.Int("tb5-threads", 2, "worker threads")
	mem := fs.Int("tb5-memory-mb", 512, "hard memory budget")
	verify := fs.Bool("tb5-verify", false, "full verification after generation")
	force := fs.Bool("tb5-force", false, "regenerate even if complete")
	progress := fs.Duration("tb5-progress", 5*time.Second, "progress interval")
	resume := fs.Bool("tb5-resume", true, "resume completed materials")
	// Accept both --tb5-progress 5 (seconds, as documented) and 5s.
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--tb5-progress" || args[i] == "-tb5-progress" {
			v := strings.TrimSpace(args[i+1])
			if v != "" && !strings.ContainsAny(v, "smh") {
				args[i+1] = v + "s"
			}
		}
	}
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *threads < 1 || *threads > 64 {
		fmt.Fprintln(stderr, "tb5: --tb5-threads must be 1..64")
		return 2
	}
	if *mem < 64 || *mem > 64*1024 {
		fmt.Fprintln(stderr, "tb5: --tb5-memory-mb must be 64..65536")
		return 2
	}
	if *progress <= 0 {
		fmt.Fprintln(stderr, "tb5: --tb5-progress must be positive")
		return 2
	}
	mats := []Material{}
	for _, part := range strings.Split(*endgames, ",") {
		m := Material(strings.TrimSpace(part))
		if !validMaterial(m) {
			fmt.Fprintf(stderr, "tb5: unknown material %q\n", part)
			return 2
		}
		mats = append(mats, m)
	}
	if len(mats) == 0 {
		fmt.Fprintln(stderr, "tb5: at least one material is required")
		return 2
	}
	cfg := Config{Dir: *dir, Materials: mats, Threads: *threads, MemoryMB: *mem,
		Verify: *verify, Force: *force, Resume: *resume, Progress: *progress,
		Log: func(s string) { fmt.Fprintln(stdout, s) }}
	allOK := true
	for _, m := range mats {
		one := cfg
		one.Materials = []Material{m}
		start := time.Now()
		stats, err := Generate(ctx, one)
		if err != nil {
			fmt.Fprintf(stdout, "%-7s ERROR %v\n", m, err)
			allOK = false
			continue
		}
		fmt.Fprintf(stdout, "%-7s states=%d slots=%d bytes=%d maxDTM=%d elapsed=%s sha256=%s complete=%v verified=%v\n",
			m, stats.States, stats.Slots, stats.Bytes, stats.MaxDTM, time.Since(start).Round(time.Millisecond),
			shortSHA(stats.SHA256), stats.Complete, stats.Verified)
		if !stats.Complete || !stats.Verified {
			allOK = false
		}
	}
	if !allOK {
		return 1
	}
	return 0
}

func shortSHA(s string) string {
	if len(s) > 16 {
		return s[:16]
	}
	return s
}

// ClearCache drops loaded tables (tests).
func ClearCache() {
	tableCache.Lock()
	tableCache.entries = make(map[Material]*loadedTable)
	tableCache.order = nil
	tableCache.Unlock()
}

// ManifestStats returns the public manifest entries without loading payloads.
func ManifestStats() []Stats {
	mf := loadManifest(TablebaseDir())
	out := make([]Stats, 0, len(mf.Entries))
	for _, e := range mf.Entries {
		out = append(out, Stats{Material: e.Material, States: e.States, Slots: e.Slots,
			Bytes: e.Bytes, MaxDTM: e.MaxDTM, ElapsedMS: e.ElapsedMS, SHA256: e.SHA256,
			Complete: e.Complete, Verified: e.Verified})
	}
	return out
}
