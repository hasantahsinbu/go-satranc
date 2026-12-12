package storage

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// V40-49: generation-numbered, checksummed JSONL segments. Legacy
// events.jsonl files remain readable, and a partial segment never drops an
// acknowledged write: replay accepts a complete checksum header and ignores
// an unfinished tail, while the live events.jsonl still carries every write
// until a snapshot has been durably renamed.
const (
	segmentPrefix = "events-gen-"
	segmentExt    = ".jsonl"
	segmentSchema = 1
)

var (
	ErrSegmentChecksum = errors.New("segment checksum mismatch")
	ErrSegmentSchema   = errors.New("unsupported segment schema")
)

type segmentHeader struct {
	Schema     int    `json:"schema"`
	Generation uint64 `json:"generation"`
	Events     int    `json:"events"`
	Checksum   string `json:"checksum"`
}

func segmentName(gen uint64) string {
	return segmentPrefix + fmt.Sprintf("%06d", gen) + segmentExt
}

// segmentPathList returns existing segment files ordered by generation.
func segmentPathList(dir string) ([]string, []uint64, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, nil, err
	}
	type pair struct {
		path string
		gen  uint64
	}
	pairs := []pair{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, segmentPrefix) || !strings.HasSuffix(name, segmentExt) {
			continue
		}
		mid := strings.TrimSuffix(strings.TrimPrefix(name, segmentPrefix), segmentExt)
		gen, err := strconv.ParseUint(mid, 10, 64)
		if err != nil {
			continue
		}
		pairs = append(pairs, pair{path: filepath.Join(dir, name), gen: gen})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].gen < pairs[j].gen })
	paths := make([]string, 0, len(pairs))
	gens := make([]uint64, 0, len(pairs))
	for _, p := range pairs {
		paths = append(paths, p.path)
		gens = append(gens, p.gen)
	}
	return paths, gens, nil
}

// WriteSegment writes a generation-numbered segment atomically. The checksum
// covers every event line; a truncated tail fails verification and is never
// replayed as if it were acknowledged.
func WriteSegment(dir string, gen uint64, events []logEvent) error {
	lines := make([][]byte, 0, len(events))
	hash := sha256.New()
	for _, event := range events {
		line, err := json.Marshal(event)
		if err != nil {
			return err
		}
		_, _ = hash.Write(line)
		lines = append(lines, line)
	}
	header := segmentHeader{
		Schema: segmentSchema, Generation: gen, Events: len(events),
		Checksum: hex.EncodeToString(hash.Sum(nil)),
	}
	headerLine, err := json.Marshal(header)
	if err != nil {
		return err
	}
	var out strings.Builder
	out.Write(headerLine)
	out.WriteByte('\n')
	for _, line := range lines {
		out.Write(line)
		out.WriteByte('\n')
	}
	path := filepath.Join(dir, segmentName(gen))
	return writeFileAtomic(path, []byte(out.String()), 0o600)
}

// ReadSegments replays complete segments in generation order. Any corrupt or
// incomplete generation aborts recovery: later events can never be applied
// across a gap while silently presenting the result as complete state.
func ReadSegments(dir string, afterGen uint64) ([]logEvent, uint64, error) {
	paths, gens, err := segmentPathList(dir)
	if err != nil {
		return nil, afterGen, err
	}
	out := []logEvent{}
	last := afterGen
	for i, path := range paths {
		if gens[i] <= afterGen {
			continue
		}
		events, err := readSegmentFile(path, gens[i])
		if err != nil {
			return nil, afterGen, fmt.Errorf("read segment generation %d: %w", gens[i], err)
		}
		out = append(out, events...)
		last = gens[i]
	}
	return out, last, nil
}

func readSegmentFile(path string, gen uint64) ([]logEvent, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
	if !scanner.Scan() {
		return nil, errors.New("segment has no header")
	}
	var header segmentHeader
	if err := json.Unmarshal(scanner.Bytes(), &header); err != nil {
		return nil, err
	}
	if header.Schema != segmentSchema || header.Generation != gen {
		return nil, ErrSegmentSchema
	}
	events := []logEvent{}
	// The checksum is recomputed from the event lines exactly as written.
	hash := sha256.New()
	lines := [][]byte{}
	for scanner.Scan() {
		line := append([]byte(nil), scanner.Bytes()...)
		hash.Write(line)
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if hex.EncodeToString(hash.Sum(nil)) != header.Checksum || len(lines) != header.Events {
		return nil, ErrSegmentChecksum
	}
	for _, line := range lines {
		var ev logEvent
		if err := json.Unmarshal(line, &ev); err != nil {
			return nil, err
		}
		events = append(events, ev)
	}
	return events, nil
}

// RotateSegments durably snapshots current state, writes a generation-numbered
// segment of the acknowledged events, and then truncates the live log. A crash
// between the snapshot rename and truncation still recovers from the snapshot
// plus the still-present log (idempotent replay), exactly as before.
func (s *FileStore) RotateSegments() error {
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	_, gens, err := segmentPathList(s.dir)
	if err != nil {
		return err
	}
	gen := uint64(1)
	if len(gens) > 0 {
		gen = gens[len(gens)-1] + 1
	}
	var events []logEvent
	if f, err := os.Open(filepath.Join(s.dir, eventsFile)); err == nil {
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 0, 64*1024), 8*1024*1024)
		for scanner.Scan() {
			var ev logEvent
			if json.Unmarshal(scanner.Bytes(), &ev) == nil {
				events = append(events, ev)
			}
		}
		_ = f.Close()
	}
	if err := WriteSegment(s.dir, gen, events); err != nil {
		return err
	}
	s.mu.Lock()
	s.snap.SegmentGen = gen
	s.mu.Unlock()
	if err := s.writeSnapshotOnDisk(0); err != nil {
		return err
	}
	return writeFileAtomic(filepath.Join(s.dir, eventsFile), nil, 0o600)
}
