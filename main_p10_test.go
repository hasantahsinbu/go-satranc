package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/ai/cluster"
)

func TestStripModeArg(t *testing.T) {
	got := stripModeArg([]string{"--gen-tb5", "--tb5-dir", "x"}, "--gen-tb5")
	if len(got) != 2 || got[0] != "--tb5-dir" {
		t.Fatalf("unexpected args %v", got)
	}
}

func TestParseMasterFlags(t *testing.T) {
	if _, err := parseMasterFlags([]string{"--master-listen"}); err == nil {
		t.Fatal("missing listen address accepted")
	}
	if _, err := parseMasterFlags([]string{"--unknown"}); err == nil {
		t.Fatal("unknown flag accepted")
	}
	if _, err := parseMasterFlags([]string{"server"}); err == nil {
		t.Fatal("unexpected positional argument accepted")
	}
	cfg, err := parseMasterFlags([]string{"--master-listen", "127.0.0.1:9191", "--master-max-workers", "4", "--master-job-timeout", "3s"})
	if err != nil || cfg == nil || cfg.ListenAddr != "127.0.0.1:9191" || cfg.MaxWorkers != 4 || cfg.JobTimeout != 3*time.Second {
		t.Fatalf("parse: %+v %v", cfg, err)
	}
	cfgNoToken, err := parseMasterFlags([]string{"--master-listen", "0.0.0.0:9191"})
	if err == nil {
		if _, err := cluster.NewMaster(*cfgNoToken); err == nil {
			t.Fatal("non-loopback master without token accepted")
		}
	}
	t.Setenv("GO_SATRANC_CLUSTER_TOKEN", "env-token")
	cfg, err = parseMasterFlags([]string{"--master-listen", "0.0.0.0:9191"})
	if err != nil || cfg.Token != "env-token" {
		t.Fatalf("env token: %+v %v", cfg, err)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "token")
	if err := os.WriteFile(path, []byte("file-token\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = parseMasterFlags([]string{"--master-listen", "127.0.0.1:9191", "--master-token-file", path})
	if err != nil || cfg.Token != "file-token" {
		t.Fatalf("file token: %+v %v", cfg, err)
	}
}

func TestRunWorkerModeUsageErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--master"},
		{"--worker-threads", "0"},
		{"--bogus"},
	} {
		if code := runWorkerMode(args, &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Fatalf("args %v exit %d", args, code)
		}
	}
	if code := runWorkerMode([]string{"--master", "http://not-host-port"}, &bytes.Buffer{}, &bytes.Buffer{}); code != 1 {
		t.Fatalf("invalid master exit %d", code)
	}
}

func TestRunModeErrors(t *testing.T) {
	for _, args := range [][]string{
		{"--gen-tb5", "--tb5-endgames", "BAD"},
		{"--stress", "--stress-players", "0"},
		{"--worker"},
		{"--master-listen"},
	} {
		if code := run(args, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); code != 2 {
			t.Fatalf("args %v exit %d", args, code)
		}
	}
	if code := run([]string{"--help"}, strings.NewReader(""), &bytes.Buffer{}, &bytes.Buffer{}); code != 0 {
		t.Fatalf("help exit %d", code)
	}
	for _, args := range [][]string{
		{"--uci", "--gen-tb5"},
		{"--stress", "--worker"},
		{"--help", "--uci"},
	} {
		var stderr bytes.Buffer
		if code := run(args, strings.NewReader(""), &bytes.Buffer{}, &stderr); code != 2 {
			t.Fatalf("conflicting modes %v exit %d (%s)", args, code, stderr.String())
		}
	}
}

func TestRunServerLifecycleAndLANOff(t *testing.T) {
	t.Setenv("ADDR", "127.0.0.1:0")
	t.Setenv("GO_SATRANC_DATA_DIR", t.TempDir())
	t.Setenv("GO_SATRANC_LAN", "0")
	t.Setenv("TRANSPORT_MODE", "internal")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- runServer(ctx, nil, &bytes.Buffer{}, &bytes.Buffer{}) }()
	time.Sleep(350 * time.Millisecond)
	cancel()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("server lifecycle exit %d", code)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server lifecycle did not stop")
	}
	if startLAN(context.Background(), nil, "127.0.0.1:0") != nil {
		t.Fatal("LAN started while GO_SATRANC_LAN=0")
	}
}

func TestStartLANWithInvalidAddressDoesNotPanic(t *testing.T) {
	t.Setenv("GO_SATRANC_LAN", "")
	t.Setenv("GO_SATRANC_DATA_DIR", t.TempDir())
	svc := startLAN(context.Background(), nil, "not-an-address")
	if svc != nil {
		_ = svc.Close()
	}
	// No assertion on success: Termux/Android may restrict UDP. The contract
	// is non-fatal startup and no panic.
	_ = cluster.ProtocolVersion
}
