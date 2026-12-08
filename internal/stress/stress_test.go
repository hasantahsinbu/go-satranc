package stress

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStressShortRun(t *testing.T) {
	dir := t.TempDir()
	cfg := Config{Players: 4, Duration: 1200 * time.Millisecond, Rooms: 1, Seed: 7,
		CPUProfile: filepath.Join(dir, "cpu.pprof"), HeapProfile: filepath.Join(dir, "heap.pprof"),
		GoroutineProfile: filepath.Join(dir, "goroutine.txt"), JSONOut: filepath.Join(dir, "summary.json")}
	var out, errb bytes.Buffer
	sum, err := Run(context.Background(), cfg, &out, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if sum.Requests == 0 || sum.Requests5xx != 0 {
		t.Fatalf("unexpected summary %+v", sum)
	}
	if sum.Games == 0 {
		t.Fatalf("no games created: %+v", sum)
	}
	for _, path := range []string{cfg.CPUProfile, cfg.HeapProfile, cfg.GoroutineProfile, cfg.JSONOut} {
		st, err := os.Stat(path)
		if err != nil || st.Size() == 0 {
			t.Fatalf("missing profile %s: %v", path, err)
		}
		if st.Mode().Perm()&0o077 != 0 {
			t.Fatalf("profile %s is not 0600: %v", path, st.Mode())
		}
	}
	data, _ := os.ReadFile(cfg.JSONOut)
	var decoded Summary
	if err := json.Unmarshal(data, &decoded); err != nil || decoded.Requests != sum.Requests {
		t.Fatalf("summary JSON: %v %+v", err, decoded)
	}
}

func TestStressCLIRejectsBadFlags(t *testing.T) {
	if code := RunCLI(context.Background(), []string{"--stress-players", "0"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
		t.Fatalf("bad players exit %d", code)
	}
	if code := RunCLI(context.Background(), []string{"--stress-duration", "0s"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
		t.Fatalf("bad duration exit %d", code)
	}
}

func TestStressNoProfilesByDefault(t *testing.T) {
	var out, errb bytes.Buffer
	sum, err := Run(context.Background(), Config{Players: 2, Duration: 500 * time.Millisecond, Seed: 1}, &out, &errb)
	if err != nil {
		t.Fatal(err)
	}
	if sum.CPUProfile != "" || sum.HeapProfile != "" {
		t.Fatalf("profiles unexpectedly enabled: %+v", sum)
	}
}
