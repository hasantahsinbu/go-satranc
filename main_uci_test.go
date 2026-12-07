package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestRunUCIEntrypoint exercises the exact command-mode branch used by
// `./go-satranc --uci` without opening storage or the HTTP server.
func TestRunUCIEntrypoint(t *testing.T) {
	var stdout, stderr bytes.Buffer
	status := run([]string{"--uci"}, strings.NewReader(
		"uci\nisready\nposition startpos\ngo depth 2\nstop\nquit\n"), &stdout, &stderr)
	if status != 0 {
		t.Fatalf("run --uci status = %d, stderr=%q", status, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"id name go-satranc", "uciok", "readyok"} {
		if !strings.Contains(out, want) {
			t.Fatalf("UCI stdout missing %q: %s", want, out)
		}
	}
	if strings.Count(out, "bestmove ") != 1 {
		t.Fatalf("UCI emitted %d bestmove lines: %s", strings.Count(out, "bestmove "), out)
	}
	if stderr.Len() != 0 {
		t.Fatalf("UCI wrote diagnostics to stderr: %q", stderr.String())
	}
}

func TestRunHelpDoesNotStartServer(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if status := run([]string{"--help"}, strings.NewReader(""), &stdout, &stderr); status != 0 {
		t.Fatalf("run --help status = %d", status)
	}
	if stdout.Len() != 0 {
		t.Fatalf("help wrote to stdout: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "Usage:") || !strings.Contains(stderr.String(), "--uci") {
		t.Fatalf("help text incomplete: %q", stderr.String())
	}
}
