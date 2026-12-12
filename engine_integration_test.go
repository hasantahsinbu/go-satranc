//go:build engine

package main

// MINIPRO-10: real-process UCI engine test (build tag `engine`).
//
// Unlike the in-process RunUCI tests, this builds the actual binary
// and drives it as a subprocess the way an external GUI would:
// handshake, a depth search, then quit — and the process must exit
// (cmd.Wait reaps it; a leftover child would be a zombie). Runs in CI
// (`-tags=engine` job); skipped from the default suite because building
// a binary per test run is too slow for the phone workflow.

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMinipro10EngineBinarySubprocessLifecycle(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "go-satranc-engine")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Stdout = os.Stderr
	build.Stderr = os.Stderr
	if err := build.Run(); err != nil {
		t.Skipf("engine binary build unavailable in this environment: %v", err)
	}

	cmd := exec.Command(bin, "--uci")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill() // test cleanup only; normal path quits first
		}
	})

	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 0, 4096), 1<<20)
		for sc.Scan() {
			lines <- sc.Text()
		}
	}()
	waitLine := func(what string, pred func(string) bool) []string {
		t.Helper()
		var seen []string
		timer := time.NewTimer(60 * time.Second)
		defer timer.Stop()
		for {
			select {
			case line, ok := <-lines:
				if !ok {
					t.Fatalf("engine stdout closed waiting for %s; seen %q", what, seen)
				}
				seen = append(seen, line)
				if pred(line) {
					return seen
				}
			case <-timer.C:
				t.Fatalf("timeout waiting for %s; seen %q", what, seen)
			}
		}
	}
	send := func(line string) {
		t.Helper()
		if _, err := stdin.Write([]byte(line + "\n")); err != nil {
			t.Fatalf("send %q: %v", line, err)
		}
	}

	send("uci")
	send("isready")
	hs := waitLine("readyok", func(l string) bool { return l == "readyok" })
	joined := strings.Join(hs, "\n")
	for _, want := range []string{"id name go-satranc", "uciok"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("subprocess handshake missing %q: %q", want, joined)
		}
	}

	send("position startpos moves e2e4 e7e5")
	send("go depth 2")
	got := waitLine("bestmove", func(l string) bool { return strings.HasPrefix(l, "bestmove ") })
	best := ""
	for _, l := range got {
		if strings.HasPrefix(l, "bestmove ") {
			best = strings.Fields(l)[1]
		}
	}
	if best == "" || best == "0000" {
		t.Fatalf("subprocess bestmove = %q", best)
	}

	send("quit")
	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	select {
	case err := <-waitDone:
		if err != nil {
			t.Fatalf("engine process exit: %v", err)
		}
	case <-time.After(15 * time.Second):
		t.Fatal("engine process did not exit after quit (zombie risk)")
	}
}
