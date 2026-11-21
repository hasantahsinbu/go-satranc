package server

import "time"

// Operational constants shared by the HTTP layer, janitor and realtime
// transports. Keeping them in one place makes lifetime tuning predictable.
const (
	DefaultListenAddr = ":8080"

	SweepInterval      = 5 * time.Second
	StaleSeatTimeout   = 20 * time.Second
	JanitorInterval    = 30 * time.Second
	ClockTickInterval  = time.Second
	ShutdownTimeout    = 5 * time.Second
	FinishedGrace      = 5 * time.Minute
	EmptyRoomTTL       = 10 * time.Minute
	IdleRoomTTL        = 20 * time.Minute
	FinishedGameTTL    = 30 * time.Minute
	MaxRequestBodySize = 1 << 20 // 1 MiB

	RoomStreamTick    = time.Second
	RoomKeepaliveTick = 15 * time.Second
)
