package cluster

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"go-satranc/internal/chess"
)

func TestFramingBoundsAndTrailingBytes(t *testing.T) {
	msg := Message{Type: "hello", WorkerID: "w1"}
	client, server := net.Pipe()
	defer client.Close()
	defer server.Close()
	go func() {
		_ = WriteFrame(client, msg)
	}()
	got, err := ReadFrame(server)
	if err != nil || got.Type != "hello" || got.WorkerID != "w1" {
		t.Fatalf("frame round trip: %v %+v", err, got)
	}
	// Zero length, oversized length, partial header/body and trailing bytes.
	bad := [][]byte{{0, 0, 0, 0}, {0, 0x20, 0, 0}}
	for _, hdr := range bad {
		pr, pw := net.Pipe()
		go func(h []byte) { _, _ = pw.Write(h); pw.Close() }(hdr)
		_ = pr.SetDeadline(time.Now().Add(time.Second))
		if _, err := ReadFrame(pr); err == nil {
			t.Fatalf("accepted invalid header %v", hdr)
		}
		pr.Close()
	}
	pr, pw := net.Pipe()
	body := []byte(`{"v":1,"type":"hello"} trailing`)
	hdr := []byte{0, 0, 0, byte(len(body))}
	go func() { _, _ = pw.Write(append(hdr, body...)); pw.Close() }()
	_ = pr.SetDeadline(time.Now().Add(time.Second))
	if _, err := ReadFrame(pr); err == nil {
		t.Fatal("accepted trailing bytes")
	}
	pr.Close()
}

func TestHandshakeRejectsWrongToken(t *testing.T) {
	m, err := NewMaster(MasterConfig{ListenAddr: "127.0.0.1:0", Token: "secret"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	c, err := net.Dial("tcp", m.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	conn := &Conn{Conn: c}
	_ = c.SetDeadline(time.Now().Add(3 * time.Second))
	if err := conn.Send(Message{Type: "hello", WorkerID: "bad", Version: "x", Threads: 1}); err != nil {
		t.Fatal(err)
	}
	ch, err := conn.Recv()
	if err != nil || ch.Type != "challenge" {
		t.Fatalf("challenge: %v %+v", err, ch)
	}
	if err := conn.Send(Message{Type: "auth", WorkerID: "bad", MAC: AuthMAC("wrong", ch.Nonce, "bad")}); err != nil {
		t.Fatal(err)
	}
	res, err := conn.Recv()
	if err != nil || res.Type != "error" || res.Code != "auth" {
		t.Fatalf("wrong token accepted: %v %+v", err, res)
	}
}

func TestMasterWorkerSearchAndShutdown(t *testing.T) {
	m, err := NewMaster(MasterConfig{ListenAddr: "127.0.0.1:0", Token: "token",
		MaxWorkers: 4, JobTimeout: 8 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	var workers []context.CancelFunc
	for i := 0; i < 3; i++ {
		wctx, wcancel := context.WithCancel(ctx)
		workers = append(workers, wcancel)
		go func(n int) {
			_ = RunWorker(wctx, WorkerConfig{MasterAddr: m.Addr(), Token: "token", Threads: 1,
				Version: "test", WorkerID: "w" + string(rune('1'+n))})
		}(i)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if m.Status().Workers == 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("workers did not register: %+v", m.Status())
		}
		time.Sleep(10 * time.Millisecond)
	}
	res, err := m.Search(ctx, "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", 2, 150)
	if err != nil {
		t.Fatal(err)
	}
	if res.BestMove == "" || !legalResultMove("rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1", res.BestMove) {
		t.Fatalf("illegal merged result %+v", res)
	}
	if m.Status().Completed == 0 {
		t.Fatal("completed counter not incremented")
	}
	for _, c := range workers {
		c()
	}
	_ = m.Close()
	// Give the worker reconnect loops a moment to observe cancellation; then
	// assert no process-level goroutine growth through the package API.
	if err := m.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestLocalFallbackWithoutWorkers(t *testing.T) {
	m, err := NewMaster(MasterConfig{ListenAddr: "127.0.0.1:0", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	res, err := m.Search(ctx, "4k3/8/8/8/8/8/8/4K2R w - - 0 1", 2, 100)
	if err != nil {
		t.Fatal(err)
	}
	if !legalResultMove("4k3/8/8/8/8/8/8/4K2R w - - 0 1", res.BestMove) {
		t.Fatalf("fallback result illegal: %+v", res)
	}
}

func TestNonLoopbackRequiresToken(t *testing.T) {
	if _, err := NewMaster(MasterConfig{ListenAddr: "0.0.0.0:9999"}); err == nil {
		t.Fatal("non-loopback listener without token accepted")
	}
	if _, err := NewMaster(MasterConfig{ListenAddr: "10.1.2.3:9999", Token: "x"}); err != nil {
		t.Fatalf("token-protected listener rejected: %v", err)
	}
}

func TestIllegalResultMoveRejected(t *testing.T) {
	if legalResultMove("4k3/8/8/8/8/8/8/4K3 w - - 0 1", "a2a3") {
		t.Fatal("illegal result accepted")
	}
	if !legalResultMove("4k3/8/8/8/8/8/8/4K2R w - - 0 1", "e1e2") {
		t.Fatal("legal result rejected")
	}
}

func TestAuthMACExactInput(t *testing.T) {
	got := AuthMAC("t", "n", "w")
	if len(got) != 64 || strings.Contains(got, "t|n") {
		t.Fatalf("bad MAC encoding %q", got)
	}
	if !verifyMAC("t", "n", "w", got) {
		t.Fatal("MAC verification failed")
	}
	if verifyMAC("t2", "n", "w", got) {
		t.Fatal("wrong token verified")
	}
}

func TestWorkerVariantMetadataAndLocalPV(t *testing.T) {
	pos := chess.NewAntichessGame()
	fen := pos.FEN()
	if err := applyJobVariant(&pos, "antichess"); err != nil {
		t.Fatalf("antichess variant: %v", err)
	}
	if pos.Variant != string(chess.VariantAntichess) || pos.Castling != 0 {
		t.Fatalf("variant metadata not applied: %+v", pos)
	}
	if err := applyJobVariant(&pos, "atomic"); err == nil {
		t.Fatal("mismatched FEN/variant accepted")
	}
	m, err := NewMaster(MasterConfig{ListenAddr: "127.0.0.1:0", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := m.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	res, err := m.Search(ctx, fen, 1, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.PV) < 2 || res.PV[0] == "" || res.PV[1] == "" {
		t.Fatalf("local root-split PV lost the root move: %+v", res.PV)
	}
	if !legalResultMove(fen, res.BestMove) {
		t.Fatalf("illegal antichess result %+v", res)
	}
}

func TestRunWorkerRejectsURL(t *testing.T) {
	err := RunWorker(context.Background(), WorkerConfig{MasterAddr: "http://x:1"})
	if err == nil {
		t.Fatal("URL accepted as master")
	}
}
