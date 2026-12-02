package realtime

import (
	"encoding/json"
	"testing"
)

func TestAuditClientCapabilitiesCannotPublishAuthoritativeState(t *testing.T) {
	legacy, err := CreateTokenRequest("app.key:secret", "player")
	if err != nil {
		t.Fatal(err)
	}
	player, err := CreateScopedTokenRequest("app.key:secret", "player", "room1", "player")
	if err != nil {
		t.Fatal(err)
	}
	for name, token := range map[string]TokenRequest{"legacy": legacy, "player": player} {
		var capability map[string][]string
		if err := json.Unmarshal([]byte(token.Capability), &capability); err != nil {
			t.Fatalf("%s capability: %v", name, err)
		}
		if len(capability) == 0 {
			t.Fatalf("%s has no channel capability", name)
		}
		for channel, permissions := range capability {
			for _, permission := range permissions {
				if permission == "publish" {
					t.Fatalf("%s can publish on %s: %s", name, channel, token.Capability)
				}
			}
		}
	}

	spectator, err := CreateScopedTokenRequest("app.key:secret", "spectator", "room1", "spectator")
	if err != nil {
		t.Fatal(err)
	}
	var capability map[string][]string
	if err := json.Unmarshal([]byte(spectator.Capability), &capability); err != nil {
		t.Fatal(err)
	}
	permissions := capability["room:room1"]
	if len(permissions) != 1 || permissions[0] != "subscribe" {
		t.Fatalf("spectator capability = %s, want subscribe-only", spectator.Capability)
	}
}
