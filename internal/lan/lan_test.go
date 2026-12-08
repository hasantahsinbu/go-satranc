package lan

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"
)

type fakeConn struct {
	mu     sync.Mutex
	in     chan []byte
	sent   [][]byte
	closed bool
}

func newFakeConn() *fakeConn { return &fakeConn{in: make(chan []byte, 32)} }

func (f *fakeConn) ReadFrom(p []byte) (int, net.Addr, error) {
	b, ok := <-f.in
	if !ok {
		return 0, nil, errors.New("closed")
	}
	n := copy(p, b)
	return n, &net.UDPAddr{IP: net.ParseIP("192.168.1.9"), Port: 47777}, nil
}
func (f *fakeConn) WriteTo(p []byte, _ net.Addr) (int, error) {
	f.mu.Lock()
	f.sent = append(f.sent, append([]byte(nil), p...))
	f.mu.Unlock()
	return len(p), nil
}
func (f *fakeConn) Close() error {
	f.mu.Lock()
	if !f.closed {
		f.closed = true
		close(f.in)
	}
	f.mu.Unlock()
	return nil
}
func (f *fakeConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.ParseIP("192.168.1.2"), Port: 47777}
}
func (f *fakeConn) SetDeadline(time.Time) error      { return nil }
func (f *fakeConn) SetReadDeadline(time.Time) error  { return nil }
func (f *fakeConn) SetWriteDeadline(time.Time) error { return nil }

func testPacket(node string) Packet {
	return Packet{Magic: Magic, Version: Version, NodeID: node, InstanceID: "i1",
		Name: "Telefon", Addr: "192.168.1.23", Port: 8080, Scheme: "http",
		Features: []string{"rooms"}, SentAt: time.Now().UTC().Format(time.RFC3339), Nonce: "n"}
}

func TestPacketCodecMatrix(t *testing.T) {
	p := testPacket("node1")
	raw, err := EncodePacket(p, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePacket(raw, "")
	if err != nil || got.NodeID != "node1" || got.Name != "Telefon" {
		t.Fatalf("round trip: %v %+v", err, got)
	}
	if _, err := DecodePacket(raw, "secret"); err == nil {
		t.Fatal("unsigned packet accepted on signed network")
	}
	signed, err := EncodePacket(p, "secret")
	if err != nil {
		t.Fatal(err)
	}
	got, err = DecodePacket(signed, "secret")
	if err != nil || got.MAC == "" {
		t.Fatalf("signed packet: %v %+v", err, got)
	}
	if _, err := DecodePacket(signed, "wrong"); err == nil {
		t.Fatal("wrong secret accepted")
	}
	// Tamper one byte.
	tampered := append([]byte(nil), signed...)
	tampered[len(tampered)-1] ^= 1
	if _, err := DecodePacket(tampered, "secret"); err == nil {
		t.Fatal("tampered packet accepted")
	}
	for _, bad := range [][]byte{
		{}, []byte("not json"), []byte(`{"magic":"X","version":1}`),
		[]byte(`{"magic":"GSLAN1","version":2}`),
		[]byte(`{"magic":"GSLAN1","version":1,"nodeId":"x","addr":"300.1.1.1"}`),
	} {
		if _, err := DecodePacket(bad, ""); err == nil {
			t.Fatalf("bad packet accepted: %s", bad)
		}
	}
	// Oversized packet.
	big := testPacket("node1")
	for i := 0; i < 16; i++ {
		big.Features = append(big.Features, "feature-"+string(make([]byte, 60)))
	}
	if _, err := EncodePacket(big, ""); err == nil {
		t.Fatal("oversized packet encoded")
	}
}

func TestServicePeerLifecycleAndSelfFilter(t *testing.T) {
	fc := newFakeConn()
	svc, err := New(Config{Name: "Test", Port: 8080, DataDir: t.TempDir(), Conn: fc, AllowLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	p := testPacket("peer1")
	raw, _ := EncodePacket(p, "")
	fc.in <- raw
	deadline := time.Now().Add(2 * time.Second)
	for len(svc.Peers()) == 0 {
		if time.Now().After(deadline) {
			t.Fatal("peer never appeared")
		}
		time.Sleep(5 * time.Millisecond)
	}
	peers := svc.Peers()
	if len(peers) != 1 || peers[0].NodeID != "peer1" || peers[0].Verified {
		t.Fatalf("unexpected peers %+v", peers)
	}
	// Duplicate updates LastSeen but does not create a row.
	fc.in <- raw
	time.Sleep(20 * time.Millisecond)
	if len(svc.Peers()) != 1 {
		t.Fatal("duplicate created a second peer")
	}
	// Self packet is filtered.
	self := testPacket(svc.NodeID())
	self.InstanceID = svc.instance
	selfRaw, _ := EncodePacket(self, "")
	fc.in <- selfRaw
	time.Sleep(20 * time.Millisecond)
	if len(svc.Peers()) != 1 {
		t.Fatal("self packet was not filtered")
	}
	// Expiry is applied on read.
	svc.mu.Lock()
	old := svc.peers["peer1"]
	old.LastSeen = time.Now().Add(-PeerTTL - time.Second)
	svc.peers["peer1"] = old
	svc.mu.Unlock()
	if len(svc.Peers()) != 0 {
		t.Fatal("expired peer retained")
	}
}

func TestServiceRateLimitAndCap(t *testing.T) {
	fc := newFakeConn()
	svc, err := New(Config{Name: "Test", Port: 8080, DataDir: t.TempDir(), Conn: fc, AllowLoopback: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	for i := 0; i < rateLimit+5; i++ {
		p := testPacket(fmt.Sprintf("peer%d", i))
		raw, _ := EncodePacket(p, "")
		fc.in <- raw
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(svc.Peers()) < rateLimit {
		if time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := len(svc.Peers()); got > rateLimit {
		t.Fatalf("rate limit exceeded: %d peers", got)
	}
}

func TestNodeIDPersistence(t *testing.T) {
	dir := t.TempDir()
	a, err := LoadOrCreateNodeID(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadOrCreateNodeID(dir)
	if err != nil || a != b {
		t.Fatalf("node id not stable: %q %q %v", a, b, err)
	}
}

func TestAdvertiseWrites(t *testing.T) {
	fc := newFakeConn()
	svc, err := New(Config{Name: "Advertiser", Port: 8080, DataDir: t.TempDir(), Conn: fc,
		AdvertiseTo: []string{"239.255.77.77:47777"}})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := svc.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer svc.Close()
	deadline := time.Now().Add(time.Second)
	for {
		fc.mu.Lock()
		n := len(fc.sent)
		fc.mu.Unlock()
		if n > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("no advertisement sent")
		}
		time.Sleep(5 * time.Millisecond)
	}
	fc.mu.Lock()
	raw := append([]byte(nil), fc.sent[0]...)
	fc.mu.Unlock()
	pkt, err := DecodePacket(raw, "")
	if err != nil || pkt.NodeID != svc.NodeID() {
		t.Fatalf("advertised packet: %v %+v", err, pkt)
	}
}
