package tb5

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"go-satranc/internal/chess"
)

// Config controls generation.
type Config struct {
	Dir       string
	Materials []Material
	Threads   int
	MemoryMB  int
	Verify    bool
	Force     bool
	Resume    bool
	Progress  time.Duration
	MaxDTM    uint16
	Log       func(string)
}

// Stats is one material's generation evidence.
type Stats struct {
	Material  Material `json:"material"`
	States    uint64   `json:"states"`
	Slots     uint64   `json:"slots"`
	Bytes     uint64   `json:"bytes"`
	WDLBytes  uint64   `json:"wdlBytes"`
	DTMBytes  uint64   `json:"dtmBytes"`
	MaxDTM    uint16   `json:"maxDtm"`
	ElapsedMS int64    `json:"elapsedMs"`
	SHA256    string   `json:"sha256"`
	Complete  bool     `json:"complete"`
	Verified  bool     `json:"verified"`
	Error     string   `json:"error,omitempty"`
}

// manifestEntry is the durable completion record.
type manifestEntry struct {
	Material    Material  `json:"material"`
	States      uint64    `json:"states"`
	Slots       uint64    `json:"slots"`
	Bytes       uint64    `json:"bytes"`
	WDLBytes    uint64    `json:"wdlBytes"`
	DTMBytes    uint64    `json:"dtmBytes"`
	MaxDTM      uint16    `json:"maxDtm"`
	ElapsedMS   int64     `json:"elapsedMs"`
	SHA256      string    `json:"sha256"`
	Complete    bool      `json:"complete"`
	Verified    bool      `json:"verified"`
	GeneratedAt time.Time `json:"generatedAt"`
}

type manifestFile struct {
	SchemaVersion int             `json:"schemaVersion"`
	GeneratedAt   time.Time       `json:"generatedAt"`
	GoVersion     string          `json:"goVersion"`
	Arch          string          `json:"arch"`
	Entries       []manifestEntry `json:"entries"`
	Notice        string          `json:"notice,omitempty"`
}

// TablebaseDir mirrors ai.TablebaseDir without importing the parent package.
func TablebaseDir() string {
	if v := strings.TrimSpace(os.Getenv("GO_SATRANC_TB_DIR")); v != "" {
		return v
	}
	if v := strings.TrimSpace(os.Getenv("GO_SATRANC_DATA_DIR")); v != "" {
		return filepath.Join(v, "tablebase")
	}
	return filepath.Join(os.TempDir(), "go-satranc-tablebase")
}

func loadManifest(dir string) manifestFile {
	var mf manifestFile
	data, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err == nil {
		_ = json.Unmarshal(data, &mf)
	}
	if mf.SchemaVersion == 0 {
		mf.SchemaVersion = 1
	}
	return mf
}

func writeManifest(dir string, mf manifestFile) error {
	mf.SchemaVersion = 1
	mf.GeneratedAt = time.Now().UTC()
	mf.GoVersion = runtime.Version()
	mf.Arch = runtime.GOARCH
	sort.Slice(mf.Entries, func(i, j int) bool { return mf.Entries[i].Material < mf.Entries[j].Material })
	data, err := json.MarshalIndent(mf, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp := filepath.Join(dir, "manifest.json.tmp")
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_RDWR, 0o600)
	if err == nil {
		_ = f.Sync()
		_ = f.Close()
	}
	if err := os.Rename(tmp, filepath.Join(dir, "manifest.json")); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func manifestEntryFor(mf manifestFile, m Material) (manifestEntry, bool) {
	for _, e := range mf.Entries {
		if e.Material == m {
			return e, true
		}
	}
	return manifestEntry{}, false
}

// Generate builds exact WDL/DTM tables for the requested materials. This build
// implements the two feasible four-slot materials (KQvKP, KRvKP) fully; the
// three five-slot materials report an explicit unsupported error instead of a
// fabricated table. A completed file is atomic and only becomes probe-visible
// after its manifest entry says complete and verified.
func Generate(ctx context.Context, cfg Config) (Stats, error) {
	if cfg.Dir == "" {
		cfg.Dir = TablebaseDir()
	}
	setFourDiskDir(cfg.Dir)
	defer setFourDiskDir("")
	if cfg.MemoryMB <= 0 {
		cfg.MemoryMB = 512
	}
	if len(cfg.Materials) == 0 {
		cfg.Materials = Materials()
	}
	if cfg.MaxDTM == 0 {
		cfg.MaxDTM = 65534
	}
	if cfg.Log == nil {
		cfg.Log = func(string) {}
	}
	if err := os.MkdirAll(cfg.Dir, 0o700); err != nil {
		return Stats{}, err
	}
	mf := loadManifest(cfg.Dir)
	var summary Stats
	var firstErr error
	for _, m := range cfg.Materials {
		if !validMaterial(m) {
			if firstErr == nil {
				firstErr = fmt.Errorf("unknown material %q", m)
			}
			continue
		}
		if entry, ok := manifestEntryFor(mf, m); ok && entry.Complete && entry.Verified && cfg.Resume && !cfg.Force {
			cfg.Log(fmt.Sprintf("%s: already complete (%d bytes)", m, entry.Bytes))
			summary = Stats{Material: m, States: entry.States, Slots: entry.Slots, Bytes: entry.Bytes,
				MaxDTM: entry.MaxDTM, SHA256: entry.SHA256, Complete: true, Verified: true}
			continue
		}
		if m != KQvKP && m != KRvKP {
			if firstErr == nil {
				firstErr = unsupportedMaterialError(m)
			}
			cfg.Log(materialLabel(m) + ": unsupported in this build (five-slot state space)")
			continue
		}
		estimate := stateCount(m) * 12
		if estimate > uint64(cfg.MemoryMB)*1024*1024 {
			err := fmt.Errorf("%w: need ~%d MiB, budget %d MiB", errStateSpace, estimate/(1024*1024), cfg.MemoryMB)
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		cfg.Log(fmt.Sprintf("%s: generating %d slots", m, stateCount(m)*2))
		start := time.Now()
		wdl, dtm, maxDTM, err := generateMaterial(ctx, m, cfg)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			cfg.Log(materialLabel(m) + ": " + err.Error())
			continue
		}
		path := filepath.Join(cfg.Dir, string(m)+".tb5")
		sha, size, err := writeTableFile(path, m, stateCount(m), stateCount(m)*2, wdl, dtm, maxDTM)
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		verified := cfg.Verify
		if !verified {
			verified = verifySample(m, wdl, dtm, 2048)
		}
		if cfg.Verify {
			if err := verifyArrays(m, wdl, dtm); err != nil {
				verified = false
				if firstErr == nil {
					firstErr = err
				}
			}
		}
		if !verified {
			// Never publish an unverified table or a complete manifest entry.
			// The atomic file exists only until this point.
			_ = os.Remove(path)
			if firstErr == nil {
				firstErr = fmt.Errorf("%s: verification failed", m)
			}
			continue
		}
		entry := manifestEntry{Material: m, States: stateCount(m), Slots: stateCount(m) * 2,
			Bytes: size, MaxDTM: maxDTM, SHA256: sha, Complete: true, Verified: verified,
			ElapsedMS: time.Since(start).Milliseconds(), GeneratedAt: time.Now().UTC()}
		filtered := filterEntries(mf.Entries, m)
		mf.Entries = append(filtered, entry)
		if err := writeManifest(cfg.Dir, mf); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		summary = Stats{Material: m, States: entry.States, Slots: entry.Slots, Bytes: size,
			MaxDTM: maxDTM, ElapsedMS: entry.ElapsedMS, SHA256: sha, Complete: true, Verified: verified}
		cfg.Log(fmt.Sprintf("%s: %d slots, %d bytes, maxDTM=%d, %s, verified=%v",
			m, entry.Slots, size, maxDTM, sha[:16], verified))
	}
	if firstErr != nil {
		summary.Error = firstErr.Error()
		return summary, firstErr
	}
	return summary, nil
}

func filterEntries(entries []manifestEntry, keep Material) []manifestEntry {
	out := make([]manifestEntry, 0, len(entries)+1)
	for _, e := range entries {
		if e.Material != keep {
			out = append(out, e)
		}
	}
	return out
}

func generateMaterial(ctx context.Context, m Material, cfg Config) ([]int8, []uint16, uint16, error) {
	n := int(stateCount(m) * 2)
	moveBuf := make([]chess.Move, 0, 64)
	wdl := make([]int8, n)
	dtm := make([]uint16, n)
	rem := make([]uint8, n)
	hasDraw := newBitSet(n)
	seenWin := newBitSet(n)
	for i := range wdl {
		wdl[i] = threeUnknown
		dtm[i] = dtmNone
	}
	buckets := make([][]int32, 16)
	push := func(d int, idx int32) error {
		if d < 0 || d > int(cfg.MaxDTM) {
			return fmt.Errorf("DTM %d exceeds cap %d", d, cfg.MaxDTM)
		}
		for d >= len(buckets) {
			buckets = append(buckets, nil)
		}
		buckets[d] = append(buckets[d], idx)
		return nil
	}
	progressEvery := time.Second
	if cfg.Progress > 0 {
		progressEvery = cfg.Progress
	}
	lastLog := time.Now()
	var pos chess.Position
	for i := 0; i < n; i++ {
		if i&0xffff == 0 {
			select {
			case <-ctx.Done():
				return nil, nil, 0, ctx.Err()
			default:
			}
			if time.Since(lastLog) >= progressEvery {
				cfg.Log(fmt.Sprintf("%s: init %d/%d slots", m, i, n))
				lastLog = time.Now()
			}
		}
		sk, wk, p1, p2, stm := decodeSlot(i)
		if !positionFromSlotInto(&pos, m, sk, wk, p1, p2, stm) || !legalState(&pos) {
			wdl[i] = threeInvalid
			continue
		}
		moves := chess.GenerateLegalMovesInto(&pos, moveBuf)
		if len(moves) == 0 {
			if chess.InCheck(&pos) {
				wdl[i], dtm[i] = threeLoss, 0
				if err := push(0, int32(i)); err != nil {
					return nil, nil, 0, err
				}
			} else {
				wdl[i], dtm[i] = threeDraw, dtmNone
			}
			continue
		}
		unknownMoves := 0
		draw := 0
		winMin := 1 << 30
		maxWin := 0
		immediate := false
		for _, mv := range moves {
			if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
				cw, cd, ok := captureResultCtx(ctx, &pos, mv)
				if !ok {
					if err := ctx.Err(); err != nil {
						return nil, nil, 0, err
					}
					cfg.Log(fmt.Sprintf("%s: unresolved promotion/capture %s from %s", m, chess.SquareName(mv.From), pos.FEN()))
					return nil, nil, 0, unsupportedMaterialError(m)
				}
				switch cw {
				case threeLoss:
					immediate = true
					if int(cd)+1 < winMin {
						winMin = int(cd) + 1
					}
				case threeDraw:
					draw = 1
				case threeWin:
					if int(cd)+1 > maxWin {
						maxWin = int(cd) + 1
					}
				}
				continue
			}
			unknownMoves++
		}
		if immediate {
			wdl[i] = threeWin
			dtm[i] = uint16(winMin)
			if err := push(winMin, int32(i)); err != nil {
				return nil, nil, 0, err
			}
			continue
		}
		if unknownMoves == 0 {
			if draw != 0 {
				wdl[i], dtm[i] = threeDraw, dtmNone
			} else {
				wdl[i] = threeLoss
				dtm[i] = uint16(maxWin)
				if err := push(maxWin, int32(i)); err != nil {
					return nil, nil, 0, err
				}
			}
			continue
		}
		rem[i] = uint8(minInt(unknownMoves, 255))
		if draw != 0 {
			hasDraw.set(i)
		}
	}
	for cur := 0; cur < len(buckets); cur++ {
		for _, idx32 := range buckets[cur] {
			idx := int(idx32)
			if wdl[idx] != threeWin && wdl[idx] != threeLoss {
				continue
			}
			sk, wk, p1, p2, stm := decodeSlot(idx)
			if !positionFromSlotInto(&pos, m, sk, wk, p1, p2, stm) {
				continue
			}
			repeat := seenWin.get(idx)
			forEachPredecessor(&pos, func(pred int) {
				if pred < 0 || pred >= n {
					return
				}
				if pred == 95041 {
					cfg.Log(fmt.Sprintf("debug pred=%d idx=%d childWDL=%d childDTM=%d cur=%d rem=%d seen=%v", pred, idx, wdl[idx], dtm[idx], cur, rem[pred], seenWin.get(idx)))
				}
				// A child can be revisited with a shorter DTM. It still updates the
				// predecessor's DTM, but it must never decrement rem twice.
				if wdl[pred] == threeWin && wdl[idx] == threeLoss && cur+1 < int(dtm[pred]) {
					dtm[pred] = uint16(cur + 1)
					_ = push(cur+1, int32(pred))
					return
				}
				if wdl[pred] == threeLoss && wdl[idx] == threeWin && cur+1 < int(dtm[pred]) {
					dtm[pred] = uint16(cur + 1)
					_ = push(cur+1, int32(pred))
					return
				}
				if wdl[pred] != threeUnknown {
					return
				}
				if wdl[idx] == threeLoss {
					wdl[pred] = threeWin
					dtm[pred] = uint16(cur + 1)
					_ = push(cur+1, int32(pred))
					return
				}
				if wdl[idx] == threeWin && !repeat {
					if rem[pred] > 0 {
						rem[pred]--
					}
					if rem[pred] == 0 {
						if hasDraw.get(pred) {
							wdl[pred], dtm[pred] = threeDraw, dtmNone
						} else {
							wdl[pred], dtm[pred] = outcomeFromChildren(&pos, wdl, dtm, moveBuf, func(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
								return captureResultCtx(ctx, p, mv)
							})
							if wdl[pred] == threeWin || wdl[pred] == threeLoss {
								_ = push(int(dtm[pred]), int32(pred))
							}
						}
					}
				}
			})
			seenWin.set(idx)
		}
	}
	maxDTM := uint16(0)
	for i := 0; i < n; i++ {
		if wdl[i] == threeUnknown {
			wdl[i], dtm[i] = threeDraw, dtmNone
		}
		if wdl[i] == threeWin || wdl[i] == threeLoss {
			if dtm[i] > maxDTM {
				maxDTM = dtm[i]
			}
		}
	}
	return wdl, dtm, maxDTM, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// captureResult resolves a capture/promotion edge through the exact 3-piece
// tables. Promotions additionally need one of the four pawnless four-piece
// tables, which are built on first use and cached.
func captureResult(p *chess.Position, mv chess.Move) (int8, uint16, bool) {
	return captureResultCtx(nil, p, mv)
}

func captureResultCtx(ctx context.Context, p *chess.Position, mv chess.Move) (int8, uint16, bool) {
	child := *p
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
		// A pawn promotion leaves KQvKQ/KQvKR/KQvKB/KQvKN. Resolve the edge
		// through the exact pawnless four-piece table for that material.
		m, _, ok := fourMaterialFor(&child)
		if !ok {
			return threeUnknown, dtmNone, false
		}
		return fourLookupCtx(ctx, m, &child)
	default:
		return threeUnknown, dtmNone, false
	}
}

func sq(v int) chess.Square { return square64(v) }

func pieceColorIs(pc chess.Piece, c chess.Color) bool {
	return (pc > 0) == (c == chess.White)
}

func colorIdx(c chess.Color) int {
	if c == chess.Black {
		return 1
	}
	return 0
}

// forEachPredecessor enumerates non-capture predecessor slots by reversing one
// move of the side that just moved. It mutates and restores one position rather
// than cloning it per candidate, which keeps the retrograde hot loop allocation
// free.
func forEachPredecessor(p *chess.Position, fn func(int)) {
	mover := p.STM.Opponent()
	tryPred := func(from, to chess.Square, pc chess.Piece, isKing bool) {
		if !from.Valid() || p.Board[from] != chess.Empty {
			return
		}
		oldTo := p.Board[to]
		oldSTM := p.STM
		oldEP := p.EP
		oldCastling := p.Castling
		oldHalf, oldFull := p.Halfmove, p.Fullmove
		oldK0, oldK1 := p.KingSq[0], p.KingSq[1]
		p.Board[to] = chess.Empty
		p.Board[from] = pc
		p.STM = mover
		p.EP = chess.NoSquare
		p.Castling = 0
		p.Halfmove, p.Fullmove = 0, 1
		if isKing {
			p.KingSq[colorIdx(mover)] = from
		}
		idx, ok := 0, false
		if legalState(p) {
			idx, ok = predIndex(p)
		}
		p.Board[to] = oldTo
		p.Board[from] = chess.Empty
		p.STM = oldSTM
		p.EP = oldEP
		p.Castling = oldCastling
		p.Halfmove, p.Fullmove = oldHalf, oldFull
		p.KingSq[0], p.KingSq[1] = oldK0, oldK1
		if ok {
			fn(idx)
		}
	}
	for to := chess.Square(0); to < 128; to++ {
		if to&0x88 != 0 {
			continue
		}
		pc := p.Board[to]
		if pc == chess.Empty || !pieceColorIs(pc, mover) {
			continue
		}
		kind := chess.PieceType(pc)
		switch kind {
		case chess.Pawn:
			step := 8
			if mover == chess.Black {
				step = -8
			}
			from := to - chess.Square(step)
			if from.Valid() {
				tryPred(from, to, pc, false)
			}
			rank := rankOf(to)
			// Reversing a double push also requires the jumped square to be
			// empty in the predecessor; otherwise the pawn teleports through a
			// piece and the retrograde graph is corrupted.
			intermediate := to - chess.Square(step)
			if mover == chess.White && rank == 3 && intermediate.Valid() && p.Board[intermediate] == chess.Empty {
				from2 := to - 16
				if from2.Valid() {
					tryPred(from2, to, pc, false)
				}
			}
			if mover == chess.Black && rank == 4 && intermediate.Valid() && p.Board[intermediate] == chess.Empty {
				from2 := to + 16
				if from2.Valid() {
					tryPred(from2, to, pc, false)
				}
			}
		case chess.Knight, chess.King:
			offsets := knightOffsets
			if kind == chess.King {
				offsets = kingOffsets
			}
			for _, off := range offsets {
				from := to + off
				if from.Valid() {
					tryPred(from, to, pc, kind == chess.King)
				}
			}
		case chess.Queen, chess.Rook, chess.Bishop:
			var dirs []chess.Square
			switch kind {
			case chess.Rook:
				dirs = rookDirs[:]
			case chess.Bishop:
				dirs = bishopDirs[:]
			default:
				dirs = queenDirs[:]
			}
			for _, dir := range dirs {
				for from := to + dir; from.Valid(); from += dir {
					if p.Board[from] != chess.Empty {
						break
					}
					tryPred(from, to, pc, false)
				}
			}
		}
	}
}

var queenDirs = [8]chess.Square{16, -16, 1, -1, 17, 15, -15, -17}
var rookDirs = [4]chess.Square{16, -16, 1, -1}
var bishopDirs = [4]chess.Square{17, 15, -15, -17}
var knightOffsets = [8]chess.Square{33, 31, 18, 14, -14, -18, -31, -33}
var kingOffsets = [8]chess.Square{17, 16, 15, 1, -1, -15, -16, -17}

// predIndex maps a strong-White position back into the canonical slot space.
func predIndex(p *chess.Position) (int, bool) {
	if p.STM != chess.White && p.STM != chess.Black {
		return 0, false
	}
	sk := sq64(p.KingSq[0])
	wk := sq64(p.KingSq[1])
	var p1, p2 = -1, -1
	for s := 0; s < 64; s++ {
		pc := p.Board[square64(s)]
		if pc == chess.Empty || chess.PieceType(pc) == chess.King {
			continue
		}
		if pc > 0 {
			if p1 != -1 {
				return 0, false
			}
			p1 = s
		} else {
			if p2 != -1 {
				return 0, false
			}
			p2 = s
		}
	}
	if p1 == -1 || p2 == -1 {
		return 0, false
	}
	sk, wk, p1, p2, _ = canonicalSlots(sk, wk, p1, p2)
	return slotIndex(sk, wk, p1, p2, boolToInt(p.STM == chess.Black)), true
}

// Verify reads and fully rechecks a table file's checksum, format and a
// deterministic recurrence sample.
func Verify(ctx context.Context, path string) error {
	m, wdl, dtm, h, err := readTableFile(path)
	if err != nil {
		return err
	}
	if h.maxDTM != maxDTMOf(dtm) {
		return errors.New("maxDTM header mismatch")
	}
	return verifyArraysCtx(ctx, m, wdl, dtm)
}

func maxDTMOf(dtm []uint16) uint16 {
	var max uint16
	for _, d := range dtm {
		if d != dtmNone && d > max {
			max = d
		}
	}
	return max
}

func verifySample(m Material, wdl []int8, dtm []uint16, n int) bool {
	buf := make([]chess.Move, 0, 64)
	var pos chess.Position
	for i := 0; i < n; i++ {
		idx := (i*7919 + 13) % len(wdl)
		if !verifyOne(nil, m, idx, wdl, dtm, buf, &pos) {
			sk, wk, p1, p2, stm := decodeSlot(idx)
			p, _ := positionFromSlot(m, sk, wk, p1, p2, stm)
			if p != nil {
				_, _ = fmt.Fprintf(os.Stderr, "tb5: sampled verification failed at slot %d (%s)\n", idx, p.FEN())
			} else {
				_, _ = fmt.Fprintf(os.Stderr, "tb5: sampled verification failed at slot %d\n", idx)
			}
			dumpVerifyFailure(m, idx, wdl, dtm, buf)
			return false
		}
	}
	return true
}

func verifyArrays(m Material, wdl []int8, dtm []uint16) error {
	return verifyArraysCtx(nil, m, wdl, dtm)
}

func verifyArraysCtx(ctx context.Context, m Material, wdl []int8, dtm []uint16) error {
	buf := make([]chess.Move, 0, 64)
	var pos chess.Position
	for i := 0; i < len(wdl); i++ {
		if ctx != nil && i&0xffff == 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}
		if !verifyOne(ctx, m, i, wdl, dtm, buf, &pos) {
			sk, wk, p1, p2, stm := decodeSlot(i)
			p, _ := positionFromSlot(m, sk, wk, p1, p2, stm)
			if p != nil {
				_, _ = fmt.Fprintf(os.Stderr, "tb5: verification failed at slot %d (%s)\n", i, p.FEN())
			} else {
				_, _ = fmt.Fprintf(os.Stderr, "tb5: verification failed at slot %d\n", i)
			}
			dumpVerifyFailure(m, i, wdl, dtm, buf)
			return fmt.Errorf("verification failed at slot %d", i)
		}
	}
	return nil
}

// verifyOne checks the stored recurrence for one state.
func verifyOne(ctx context.Context, m Material, idx int, wdl []int8, dtm []uint16, verifyBuf []chess.Move, pos *chess.Position) bool {
	sk, wk, p1, p2, stm := decodeSlot(idx)
	if !positionFromSlotInto(pos, m, sk, wk, p1, p2, stm) || !legalState(pos) {
		return wdl[idx] == threeInvalid
	}
	p := pos
	moves := chess.GenerateLegalMovesInto(p, verifyBuf)
	if len(moves) == 0 {
		if chess.InCheck(p) {
			return wdl[idx] == threeLoss && dtm[idx] == 0
		}
		return wdl[idx] == threeDraw
	}
	winMin, maxWin := 1<<30, 0
	allKnown, anyLoss, anyDraw, anyWin := true, false, false, false
	for _, mv := range moves {
		var cw int8
		var cd uint16
		if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
			var ok bool
			cw, cd, ok = captureResultCtx(ctx, p, mv)
			if !ok {
				return false
			}
		} else {
			child := *p
			chess.MakeMove(&child, mv)
			if ci, ok := predIndex(&child); ok {
				cw, cd = wdl[ci], dtm[ci]
			} else {
				allKnown = false
				continue
			}
		}
		switch cw {
		case threeLoss:
			anyLoss = true
			if int(cd)+1 < winMin {
				winMin = int(cd) + 1
			}
		case threeDraw:
			anyDraw = true
		case threeWin:
			anyWin = true
			if int(cd)+1 > maxWin {
				maxWin = int(cd) + 1
			}
		default:
			allKnown = false
		}
	}
	switch wdl[idx] {
	case threeWin:
		return anyLoss && int(dtm[idx]) == winMin
	case threeLoss:
		return allKnown && !anyDraw && anyWin && int(dtm[idx]) == maxWin
	case threeDraw:
		return !anyLoss && (!allKnown || anyDraw)
	default:
		return false
	}
}

// dumpVerifyFailure emits the stored result and every child result for a
// sampled failing slot. It is diagnostic only and never changes verification.
func dumpVerifyFailure(m Material, idx int, wdl []int8, dtm []uint16, buf []chess.Move) {
	sk, wk, p1, p2, stm := decodeSlot(idx)
	p, ok := positionFromSlot(m, sk, wk, p1, p2, stm)
	if p == nil || !ok {
		_, _ = fmt.Fprintf(os.Stderr, "tb5: slot %d invalid (wdl=%d dtm=%d)\n", idx, wdl[idx], dtm[idx])
		return
	}
	_, _ = fmt.Fprintf(os.Stderr, "tb5: slot %d %s stored wdl=%d dtm=%d\n", idx, p.FEN(), wdl[idx], dtm[idx])
	for _, mv := range chess.GenerateLegalMovesInto(p, buf) {
		child := *p
		chess.MakeMove(&child, mv)
		var cw int8
		var cd uint16
		if mv.Flags.Has(chess.FlagCapture) || mv.Flags.Has(chess.FlagPromotion) {
			cw, cd, _ = captureResultCtx(nil, p, mv)
		} else if ci, good := predIndex(&child); good {
			cw, cd = wdl[ci], dtm[ci]
		} else {
			_, _ = fmt.Fprintf(os.Stderr, "  %s%s%s -> %s no-slot\n", chess.SquareName(mv.From), chess.SquareName(mv.To), chess.PieceLetter(mv.Promo), child.FEN())
			continue
		}
		_, _ = fmt.Fprintf(os.Stderr, "  %s%s%s -> %s wdl=%d dtm=%d\n", chess.SquareName(mv.From), chess.SquareName(mv.To), chess.PieceLetter(mv.Promo), child.FEN(), cw, cd)
	}
}
