package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestEmbeddedManifest(t *testing.T) {
	var m map[string]any
	if err := json.Unmarshal([]byte(manifestJSON), &m); err != nil {
		t.Fatalf("invalid manifest JSON: %v", err)
	}
	if m["display"] != "standalone" || m["theme_color"] == nil || m["background_color"] == nil {
		t.Fatalf("missing PWA fields: %+v", m)
	}
	icons, ok := m["icons"].([]any)
	if !ok || len(icons) == 0 {
		t.Fatal("missing PWA icon")
	}
	icon := icons[0].(map[string]any)
	if !strings.HasPrefix(icon["src"].(string), "data:image/svg+xml,") {
		t.Fatal("icon is not an embedded SVG")
	}
}

func TestEmbeddedServiceWorker(t *testing.T) {
	for _, token := range []string{"install", "activate", "fetch", "/api/", "go-satranc-v11", "url.pathname", "allSettled"} {
		if !strings.Contains(serviceWorkerJS, token) {
			t.Fatalf("service worker missing %q", token)
		}
	}
}
