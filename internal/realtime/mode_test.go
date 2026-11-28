package realtime

import "testing"

func TestModeFromEnvDefault(t *testing.T) {
	if got := ModeFromEnv(""); got != ModeInternal {
		t.Fatalf("default mode = %q, want %q", got, ModeInternal)
	}
	if got := ModeFromEnv("unknown"); got != ModeInternal {
		t.Fatalf("unknown mode = %q, want fail-closed %q", got, ModeInternal)
	}
	if ModeFromEnv("ABLY") != ModeAbly || ModeFromEnv("internal") != ModeInternal {
		t.Fatal("explicit modes must be honoured")
	}
}
