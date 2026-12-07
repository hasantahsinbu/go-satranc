package ai

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"go-satranc/internal/chess"
)

// V30-06: reproducible puzzle soundness proof.
//
// A starved search must return an error, never a verdict: publishing a score
// from an incomplete sweep is how ambiguous puzzles entered the bank. The
// cache key binds the verdict to a content hash, a profile fingerprint and a
// verification budget, so an engine/profile change invalidates it.
var (
	ErrSearchStarved     = errors.New("verification budget too small for a completed search")
	ErrSearchIncomplete  = errors.New("search did not complete a proof-depth sweep")
	ErrAmbiguousSolution = errors.New("solution is not unique")
)

const soundnessMinBudget = 40 * time.Millisecond
const soundnessMinDepth = 1
const maxSoundnessCache = 512

// SoundnessProof is the reproducible result of a uniqueness check.
type SoundnessProof struct {
	PuzzleID           string `json:"puzzleId"`
	ContentHash        string `json:"contentHash"`
	ProfileFingerprint string `json:"profileFingerprint"`
	CompletedDepth     int    `json:"completedDepth"`
	BestMove           string `json:"bestMove"`
	MarginCp           int    `json:"marginCp"`
	Reason             string `json:"reason,omitempty"`
}

type soundnessCacheKey struct {
	content string
	profile string
	budget  int64
}

var (
	soundnessMu     sync.Mutex
	soundnessCache  = make(map[soundnessCacheKey]SoundnessProof)
	soundnessErrors = make(map[soundnessCacheKey]string)
)

func puzzleContentHash(p Puzzle) string {
	h := sha256.New()
	for _, part := range []string{p.ID, p.FEN, p.Theme, strings.Join(p.Solution, ","), p.Variant} {
		_, _ = h.Write([]byte(part))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))
}

func soundnessProfileFingerprint(cfg Profile) string {
	// The whole tunable surface is hashed: a changed weight invalidates every
	// cached verdict instead of silently reusing one from another engine.
	data, _ := json.Marshal(cfg)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])[:16]
}

// VerifyPuzzleSoundness proves that the puzzle has a single best solution at
// a completed search depth. A starved or cancelled budget returns an error.
// It remains the standard-chess wrapper; VerifyPuzzleSoundnessVariant is the
// variant-aware entry point used by the generator.
func VerifyPuzzleSoundness(p Puzzle, budget time.Duration) (SoundnessProof, error) {
	return verifyPuzzleSoundness(p, budget, string(chess.VariantStandard))
}

// VerifyPuzzleSoundnessVariant proves uniqueness for the puzzle's declared
// variant (Puzzle.Variant, or the FEN marker when that field is empty).
func VerifyPuzzleSoundnessVariant(p Puzzle, budget time.Duration) (SoundnessProof, error) {
	variant := chess.NormalizeVariant(p.Variant)
	if p.Variant == "" {
		if pos, err := chess.FromFEN(p.FEN); err == nil {
			variant = chess.NormalizeVariant(pos.Variant)
		}
	}
	return verifyPuzzleSoundness(p, budget, variant)
}

func verifyPuzzleSoundness(p Puzzle, budget time.Duration, variant string) (SoundnessProof, error) {
	if budget < soundnessMinBudget {
		return SoundnessProof{}, ErrSearchStarved
	}
	if len(p.Solution) == 0 {
		return SoundnessProof{}, fmt.Errorf("%s: empty solution", p.ID)
	}
	pos, err := chess.FromFEN(p.FEN)
	if err != nil {
		return SoundnessProof{}, err
	}
	content := puzzleContentHash(p)
	cfg := Analysis
	cfg.UseRootPVS = false
	profile := soundnessProfileFingerprint(cfg)
	key := soundnessCacheKey{content: content, profile: profile + "|" + variant,
		budget: int64(budget / time.Millisecond)}
	soundnessMu.Lock()
	if reason, failed := soundnessErrors[key]; failed {
		soundnessMu.Unlock()
		return SoundnessProof{}, errors.New(reason)
	}
	if proof, ok := soundnessCache[key]; ok {
		soundnessMu.Unlock()
		return proof, nil
	}
	soundnessMu.Unlock()

	result := analyzePositionWithConfig(&pos, cfg, variant, 3, budget, nil)
	proof := SoundnessProof{
		PuzzleID: p.ID, ContentHash: content, ProfileFingerprint: profile,
		CompletedDepth: result.CompletedDepth,
	}
	if result.CompletedDepth < soundnessMinDepth || len(result.Lines) == 0 {
		proof.Reason = ErrSearchIncomplete.Error()
		return cacheSoundnessFailure(key, proof, ErrSearchIncomplete)
	}
	proof.BestMove = result.Lines[0].Move
	if proof.BestMove != p.Solution[0] {
		proof.Reason = "best move " + proof.BestMove + " differs from solution " + p.Solution[0]
		return cacheSoundnessFailure(key, proof, errors.New(proof.Reason))
	}
	if len(result.Lines) < 2 {
		proof.Reason = "no alternative line to prove uniqueness"
		return cacheSoundnessFailure(key, proof, ErrAmbiguousSolution)
	}
	mover := pos.STM
	best := puzzleLineScore(result.Lines[0], mover)
	alt := puzzleLineScore(result.Lines[1], mover)
	proof.MarginCp = int(best - alt)
	if proof.MarginCp < 120 {
		proof.Reason = proof.Reason + fmt.Sprintf(" margin %d", proof.MarginCp)
		return cacheSoundnessFailure(key, proof, ErrAmbiguousSolution)
	}
	if err := VerifyPuzzleSolution(p); err != nil {
		proof.Reason = err.Error()
		return cacheSoundnessFailure(key, proof, err)
	}
	soundnessMu.Lock()
	defer soundnessMu.Unlock()
	if len(soundnessCache) >= maxSoundnessCache {
		soundnessCache = make(map[soundnessCacheKey]SoundnessProof)
		soundnessErrors = make(map[soundnessCacheKey]string)
	}
	soundnessCache[key] = proof
	return proof, nil
}

func cacheSoundnessFailure(key soundnessCacheKey, proof SoundnessProof, err error) (SoundnessProof, error) {
	soundnessMu.Lock()
	defer soundnessMu.Unlock()
	if len(soundnessErrors) >= maxSoundnessCache {
		soundnessCache = make(map[soundnessCacheKey]SoundnessProof)
		soundnessErrors = make(map[soundnessCacheKey]string)
	}
	soundnessErrors[key] = err.Error()
	return proof, err
}

// PuzzleSoundnessCacheEntries reports the bounded cache size for diagnostics.
func PuzzleSoundnessCacheEntries() int {
	soundnessMu.Lock()
	defer soundnessMu.Unlock()
	return len(soundnessCache) + len(soundnessErrors)
}
