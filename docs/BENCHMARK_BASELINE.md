# Benchmark baseline metadata (V21-45)

- commit: 120aca9f138df8ff48c58d863890e82408174c07
- go: go version go1.26.8 linux/arm64
- node: v22.22.1
- platform: Linux 6.17.0-PRoot-Distro aarch64
- cpus: 8
- command: make bench (CGO_ENABLED=0 go test -run '^$' -bench=. -benchmem -benchtime=100x ./...)
- status: recorded locally; CI archives bench-metadata.txt and bench-results.log as the authoritative artifact
