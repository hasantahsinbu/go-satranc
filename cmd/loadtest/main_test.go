package main

import (
	"sort"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	lat := make([]time.Duration, 0, 100)
	for i := 1; i <= 100; i++ {
		lat = append(lat, time.Duration(i)*time.Millisecond)
	}
	sort.Slice(lat, func(i, j int) bool { return lat[i] < lat[j] })
	cases := []struct {
		p    float64
		want time.Duration
	}{
		{50, 50 * time.Millisecond},
		{95, 95 * time.Millisecond},
		{99, 99 * time.Millisecond},
		{100, 100 * time.Millisecond},
	}
	for _, tc := range cases {
		if got := percentile(lat, tc.p); got != tc.want {
			t.Fatalf("percentile(%.0f) = %v, want %v", tc.p, got, tc.want)
		}
	}
	if got := percentile(nil, 95); got != 0 {
		t.Fatalf("percentile(nil) = %v, want 0", got)
	}
}

func TestSourceIPForUniqueLoopback(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 500; i++ {
		ip := sourceIPFor(i)
		if !ip.IsLoopback() {
			t.Fatalf("index %d: %s is not loopback", i, ip)
		}
		if seen[ip.String()] {
			t.Fatalf("index %d: duplicate source IP %s", i, ip)
		}
		seen[ip.String()] = true
	}
	if got := sourceIPFor(0).String(); got != "127.0.0.1" {
		t.Fatalf("sourceIPFor(0) = %s, want 127.0.0.1", got)
	}
}

func TestIsBrokenConn(t *testing.T) {
	if !isBrokenConn(errFake("read: connection reset by peer")) {
		t.Fatal("reset connection not classified broken")
	}
	if isBrokenConn(nil) {
		t.Fatal("nil error classified broken")
	}
}

type errFake string

func (e errFake) Error() string { return string(e) }
