# Baseline Benchmarks

Recorded: 2026-11-26T11:57:56Z

Commit: 91dce0e

Go: go version go1.26.8 linux/arm64

Platform: Linux 6.17.0-PRoot-Distro aarch64

Command: `CGO_ENABLED=0 go test -bench=. -benchmem ./...`

```text
PASS
ok  	go-satranc	0.015s
goos: linux
goarch: arm64
pkg: go-satranc/internal/ai
BenchmarkIterativeDeepeningTT-8   	       1	2005079635 ns/op	395963440 B/op	  845010 allocs/op
BenchmarkEvaluatePosition-8       	  535399	      2395 ns/op	     256 B/op	       3 allocs/op
BenchmarkTTProbeStore-8           	21217402	        57.15 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/ai	5.969s
goos: linux
goarch: arm64
pkg: go-satranc/internal/chess
BenchmarkGenerateLegalMoves-8   	  163719	      7374 ns/op	    2688 B/op	       2 allocs/op
BenchmarkFromFEN-8              	  603811	      1691 ns/op	     194 B/op	      13 allocs/op
BenchmarkComputeHash-8          	 6539292	       171.4 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/chess	3.801s
goos: linux
goarch: arm64
pkg: go-satranc/internal/realtime
BenchmarkHubPublishFanout-8   	 1983813	       597.0 ns/op	       0 B/op	       0 allocs/op
PASS
ok  	go-satranc/internal/realtime	1.890s
goos: linux
goarch: arm64
pkg: go-satranc/internal/server
BenchmarkGameStateJSON-8      	  126696	      8026 ns/op	    3023 B/op	       5 allocs/op
BenchmarkAPIHandlerConfig-8   	  180146	      6556 ns/op	    6150 B/op	      19 allocs/op
BenchmarkLegalMoveScan-8      	  350145	      3800 ns/op	    2016 B/op	       2 allocs/op
PASS
ok  	go-satranc/internal/server	11.083s
```

## Rate-limit capacity and abuse load (P7-01)

Recorded: 2026-11-26T20:49:49Z

Commit at measurement: 8599a95

Go: go version go1.26.8 linux/arm64

Commands:

- `CGO_ENABLED=0 go test ./internal/server/ -run 'TestRateLimitBurst|TestRateLimitStrictAndNormal' -count=1`
- `CGO_ENABLED=0 go test ./internal/server/ -run '^$' -bench BenchmarkRateLimiterConcurrent -benchtime=200x -benchmem -count=1`

```text
--- PASS: TestRateLimitBurstPerIPEnforcesStrictBudget
--- PASS: TestRateLimitBurstIsolatesDistinctIPsAndCredentials
--- PASS: TestRateLimitStrictAndNormalBudgetsDiffer
PASS

goos: linux
goarch: arm64
pkg: go-satranc/internal/server
BenchmarkRateLimiterConcurrent-8   	     200	      1914 ns/op	      64 B/op	       2 allocs/op
```

Interpretation:

- Strict endpoints (`/api/new`, `/api/analyze*`, `/api/auth/*`, `/api/tournaments*`, ...) allow exactly 30 requests per minute per IP and per credential; a 200-request concurrent burst from one IP yielded 30 accepted and 170 HTTP 429 responses with a JSON `{"ok":false,"error":"rate limit exceeded"}` body and `Retry-After: 60`.
- Twenty independent IPs each completed a full 30-request burst without a false positive; a single credential spread across ten IPs was capped at 30 with 10 rejections.
- Normal endpoints accepted 35/35 requests in the same window, confirming the strict/normal budget split.
- Limiter lock cost under 8-way parallel contention: 1914 ns/op, 64 B/op, 2 allocs/op (200 iterations; small sample, indicative only).
