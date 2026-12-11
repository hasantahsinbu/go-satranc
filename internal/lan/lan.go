// Package lan implements zero-configuration local-network discovery. It sends
// a small signed JSON beacon over UDP multicast/directed broadcast, keeps a
// bounded TTL map of peers and never fetches or executes anything advertised
// by a peer. All display data is sanitized before it reaches the API.
package lan

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Magic and protocol constants are part of the wire contract.
const (
	Magic          = "GSLAN1"
	Version        = 1
	MulticastGroup = "239.255.77.77"
	MulticastPort  = 47777
	MaxPacketBytes = 1024
	MaxPeers       = 256
	PeerTTL        = 20 * time.Second
	AdvertiseEvery = 5 * time.Second
	rateLimit      = 20
)

// Packet is one discovery beacon.
type Packet struct {
	Magic      string   `json:"magic"`
	Version    int      `json:"version"`
	NodeID     string   `json:"nodeId"`
	InstanceID string   `json:"instanceId"`
	Name       string   `json:"name"`
	Addr       string   `json:"addr"`
	Port       int      `json:"port"`
	Scheme     string   `json:"scheme"`
	Features   []string `json:"features,omitempty"`
	Tournament bool     `json:"tournament,omitempty"`
	SentAt     string   `json:"sentAt"`
	Nonce      string   `json:"nonce,omitempty"`
	MAC        string   `json:"mac,omitempty"`
}

// Peer is the sanitized display and navigation record kept for one peer.
type Peer struct {
	NodeID     string    `json:"nodeId"`
	Name       string    `json:"name"`
	Addr       string    `json:"addr"`
	Port       int       `json:"port"`
	Scheme     string    `json:"scheme"`
	Features   []string  `json:"features,omitempty"`
	Tournament bool      `json:"tournament,omitempty"`
	LastSeen   time.Time `json:"lastSeen"`
	Verified   bool      `json:"verified"`
	instanceID string
}

// Status describes local discovery health without leaking a secret.
type Status struct {
	Enabled    bool     `json:"enabled"`
	NodeID     string   `json:"nodeId"`
	Interfaces []string `json:"interfaces"`
	LastError  string   `json:"lastError,omitempty"`
	Peers      int      `json:"peers"`
}

// Config configures a discovery service. Conn is injectable for tests.
type Config struct {
	Name          string
	Port          int
	Scheme        string
	Features      []string
	Tournament    bool
	Secret        string
	DataDir       string
	ListenAddr    string
	Conn          net.PacketConn
	AdvertiseTo   []string
	AllowLoopback bool
}

// Service owns one UDP socket, one advertiser and one reader.
type Service struct {
	cfg       Config
	nodeID    string
	instance  string
	conn      net.PacketConn
	own       bool
	mu        sync.RWMutex
	peers     map[string]Peer
	rates     map[string]int
	rateAt    time.Time
	enabled   bool
	lastErr   string
	closed    bool
	done      chan struct{}
	closeOnce sync.Once
}

// LoadOrCreateNodeID persists a stable random node ID with mode 0600. It never
// derives the ID from a MAC address, hostname, username or serial.
func LoadOrCreateNodeID(dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = os.TempDir()
	}
	path := filepath.Join(dir, "lan-node-id")
	if data, err := os.ReadFile(path); err == nil {
		id := strings.TrimSpace(string(data))
		if len(id) >= 16 && len(id) <= 64 && validToken(id) {
			return id, nil
		}
	}
	var b [24]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	id := "n" + hex.EncodeToString(b[:])
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tmp := path + ".tmp-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	if err := os.WriteFile(tmp, []byte(id), 0o600); err != nil {
		return "", err
	}
	f, err := os.OpenFile(tmp, os.O_RDWR, 0o600)
	if err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	_ = f.Sync()
	_ = f.Close()
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return id, nil
}

func validToken(s string) bool {
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_' {
			continue
		}
		return false
	}
	return true
}

// New validates configuration and creates a stopped service.
func New(cfg Config) (*Service, error) {
	if cfg.Name == "" {
		host, _ := os.Hostname()
		cfg.Name = "go-satranc"
		if host != "" {
			cfg.Name = host
		}
	}
	cfg.Name = sanitizeName(cfg.Name)
	if cfg.Port <= 0 || cfg.Port > 65535 {
		cfg.Port = 8080
	}
	if cfg.Scheme != "https" {
		cfg.Scheme = "http"
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = fmt.Sprintf(":%d", MulticastPort)
	}
	if cfg.DataDir == "" {
		cfg.DataDir = os.TempDir()
	}
	nodeID, err := LoadOrCreateNodeID(cfg.DataDir)
	if err != nil {
		return nil, err
	}
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, err
	}
	return &Service{cfg: cfg, nodeID: nodeID, instance: hex.EncodeToString(b[:]),
		peers: make(map[string]Peer), rates: make(map[string]int), rateAt: time.Now(),
		done: make(chan struct{})}, nil
}

func sanitizeName(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > 64 {
		rs := []rune(s)
		s = string(rs[:64])
	}
	if s == "" {
		s = "go-satranc"
	}
	return s
}

// NodeID returns the stable public node identity.
func (s *Service) NodeID() string { return s.nodeID }

// Start opens the socket when needed and starts reader/advertiser loops.
func (s *Service) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.enabled {
		s.mu.Unlock()
		return nil
	}
	if s.closed {
		s.mu.Unlock()
		return errors.New("service closed")
	}
	s.enabled = true
	s.mu.Unlock()
	if s.cfg.Conn != nil {
		s.conn = s.cfg.Conn
	} else {
		conn, err := net.ListenPacket("udp4", s.cfg.ListenAddr)
		if err != nil {
			s.mu.Lock()
			s.enabled = false
			s.lastErr = err.Error()
			s.mu.Unlock()
			return err
		}
		s.conn = conn
		s.own = true
	}
	go s.readLoop(ctx)
	go s.advertiseLoop(ctx)
	return nil
}

// Close stops both loops and closes an owned socket. Safe to call twice.
func (s *Service) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.enabled = false
		s.mu.Unlock()
		close(s.done)
		if s.own && s.conn != nil {
			_ = s.conn.Close()
		}
	})
	return nil
}

func (s *Service) SetEnabled(v bool) {
	s.mu.Lock()
	s.enabled = v
	s.mu.Unlock()
}

func (s *Service) readLoop(ctx context.Context) {
	buf := make([]byte, 2048)
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		default:
		}
		_ = s.conn.SetReadDeadline(time.Now().Add(time.Second))
		n, src, err := s.conn.ReadFrom(buf)
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-s.done:
				return
			default:
			}
			s.mu.Lock()
			s.lastErr = err.Error()
			s.mu.Unlock()
			continue
		}
		if n <= 0 || n > MaxPacketBytes {
			continue
		}
		s.handlePacket(buf[:n], src)
	}
}

func (s *Service) handlePacket(b []byte, src net.Addr) {
	pkt, err := DecodePacket(b, s.cfg.Secret)
	if err != nil {
		return
	}
	if pkt.NodeID == s.nodeID && pkt.InstanceID == s.instance {
		return
	}
	host := srcHost(src)
	if !s.allowSource(host) {
		return
	}
	ip := net.ParseIP(pkt.Addr)
	if ip != nil && ip.IsLoopback() && !s.cfg.AllowLoopback {
		return
	}
	now := time.Now().UTC()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.peers) >= MaxPeers {
		if _, exists := s.peers[pkt.NodeID]; !exists {
			return
		}
	}
	s.peers[pkt.NodeID] = Peer{NodeID: pkt.NodeID, Name: sanitizeName(pkt.Name), Addr: pkt.Addr,
		Port: pkt.Port, Scheme: pkt.Scheme, Features: append([]string(nil), pkt.Features...),
		Tournament: pkt.Tournament, LastSeen: now, Verified: pkt.MAC != "", instanceID: pkt.InstanceID}
}

func srcHost(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
}

func (s *Service) allowSource(host string) bool {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Sub(s.rateAt) >= time.Second {
		s.rates = make(map[string]int)
		s.rateAt = now
	}
	s.rates[host]++
	return s.rates[host] <= rateLimit
}

func (s *Service) advertiseLoop(ctx context.Context) {
	ticker := time.NewTicker(AdvertiseEvery)
	defer ticker.Stop()
	// Advertise once immediately so peers see us without waiting five seconds.
	s.advertise()
	for {
		select {
		case <-ticker.C:
			s.mu.RLock()
			enabled := s.enabled
			s.mu.RUnlock()
			if enabled {
				s.advertise()
			}
		case <-ctx.Done():
			return
		case <-s.done:
			return
		}
	}
}

func (s *Service) advertise() {
	pkt := Packet{Magic: Magic, Version: Version, NodeID: s.nodeID, InstanceID: s.instance,
		Name: sanitizeName(s.cfg.Name), Addr: s.localAddr(), Port: s.cfg.Port, Scheme: s.cfg.Scheme,
		Features: append([]string(nil), s.cfg.Features...), Tournament: s.cfg.Tournament,
		SentAt: time.Now().UTC().Format(time.RFC3339), Nonce: randomHex(8)}
	data, err := EncodePacket(pkt, s.cfg.Secret)
	if err != nil {
		return
	}
	targets := append([]string(nil), s.cfg.AdvertiseTo...)
	if len(targets) == 0 {
		targets = defaultTargets()
	}
	for _, target := range targets {
		addr, err := net.ResolveUDPAddr("udp4", target)
		if err != nil {
			continue
		}
		if _, err := s.conn.WriteTo(data, addr); err != nil {
			s.mu.Lock()
			s.lastErr = err.Error()
			s.mu.Unlock()
		}
	}
}

func (s *Service) localAddr() string {
	if s.conn != nil {
		if a, ok := s.conn.LocalAddr().(*net.UDPAddr); ok && a.IP != nil && !a.IP.IsUnspecified() {
			return a.IP.String()
		}
	}
	for _, ip := range interfaceIPs() {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	return "127.0.0.1"
}

func defaultTargets() []string {
	out := []string{net.JoinHostPort(MulticastGroup, strconv.Itoa(MulticastPort))}
	for _, ip := range interfaceIPs() {
		if ip.To4() == nil || ip.IsLoopback() {
			continue
		}
		out = append(out, net.JoinHostPort(ip.String(), strconv.Itoa(MulticastPort)))
	}
	return out
}

func interfaceIPs() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	out := []net.IP{}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}
			if ip == nil || ip.To4() == nil || ip.IsLoopback() {
				continue
			}
			out = append(out, ip)
		}
	}
	return out
}

// Peers returns sorted, expiry-filtered copies of the peer map.
func (s *Service) Peers() []Peer {
	now := time.Now().UTC()
	s.mu.Lock()
	out := make([]Peer, 0, len(s.peers))
	for id, p := range s.peers {
		if now.Sub(p.LastSeen) > PeerTTL {
			delete(s.peers, id)
			continue
		}
		out = append(out, p)
	}
	s.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name == out[j].Name {
			return out[i].NodeID < out[j].NodeID
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// Status returns a redacted service snapshot.
func (s *Service) Status() Status {
	s.mu.RLock()
	enabled, lastErr := s.enabled, s.lastErr
	count := len(s.peers)
	s.mu.RUnlock()
	ifaces := []string{}
	for _, ip := range interfaceIPs() {
		ifaces = append(ifaces, ip.String())
	}
	return Status{Enabled: enabled, NodeID: s.nodeID, Interfaces: ifaces, LastError: lastErr, Peers: count}
}

// EncodePacket canonicalizes and optionally signs a packet.
func EncodePacket(p Packet, secret string) ([]byte, error) {
	p.Magic = Magic
	p.Version = Version
	if p.NodeID == "" || p.InstanceID == "" || p.Addr == "" || p.Port <= 0 || p.Port > 65535 {
		return nil, errors.New("incomplete LAN packet")
	}
	if p.Scheme != "http" && p.Scheme != "https" {
		return nil, errors.New("invalid scheme")
	}
	p.Name = sanitizeName(p.Name)
	p.MAC = ""
	if secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		base, err := json.Marshal(p)
		if err != nil {
			return nil, err
		}
		_, _ = mac.Write(base)
		p.MAC = hex.EncodeToString(mac.Sum(nil))
	}
	data, err := json.Marshal(p)
	if err != nil {
		return nil, err
	}
	if len(data) > MaxPacketBytes {
		return nil, errors.New("LAN packet too large")
	}
	return data, nil
}

// DecodePacket validates a beacon and verifies its signature when a secret is
// configured. Unsigned packets decode successfully with MAC empty.
func DecodePacket(b []byte, secret string) (Packet, error) {
	if len(b) == 0 || len(b) > MaxPacketBytes || !utf8.Valid(b) {
		return Packet{}, errors.New("invalid LAN packet size or encoding")
	}
	var p Packet
	dec := json.NewDecoder(strings.NewReader(string(b)))
	if err := dec.Decode(&p); err != nil {
		return Packet{}, err
	}
	if p.Magic != Magic || p.Version != Version {
		return Packet{}, errors.New("unknown LAN protocol")
	}
	if p.NodeID == "" || len(p.NodeID) > 64 || !validToken(p.NodeID) {
		return Packet{}, errors.New("invalid node id")
	}
	if len(p.InstanceID) > 64 || p.InstanceID == "" {
		return Packet{}, errors.New("invalid instance id")
	}
	if utf8.RuneCountInString(p.Name) > 64 {
		return Packet{}, errors.New("peer name too long")
	}
	ip := net.ParseIP(p.Addr)
	if ip == nil || ip.IsUnspecified() || ip.IsMulticast() {
		return Packet{}, errors.New("invalid peer address")
	}
	if p.Port <= 0 || p.Port > 65535 {
		return Packet{}, errors.New("invalid peer port")
	}
	if p.Scheme != "http" && p.Scheme != "https" {
		return Packet{}, errors.New("invalid peer scheme")
	}
	if len(p.Features) > 16 {
		return Packet{}, errors.New("too many features")
	}
	if secret != "" {
		if p.MAC == "" {
			return Packet{}, errors.New("unsigned packet in signed network")
		}
		got := p.MAC
		p.MAC = ""
		base, err := json.Marshal(p)
		if err != nil {
			return Packet{}, err
		}
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = mac.Write(base)
		want := hex.EncodeToString(mac.Sum(nil))
		if !hmac.Equal([]byte(got), []byte(want)) {
			return Packet{}, errors.New("LAN packet signature mismatch")
		}
		p.MAC = got
	}
	p.Name = sanitizeName(p.Name)
	return p, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		panic("lan: crypto/rand failure in randomHex: " + err.Error())
	}
	return hex.EncodeToString(b)
}
