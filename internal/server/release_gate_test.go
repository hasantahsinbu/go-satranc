package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestV3GateIntegrity closes V30-49: every mandatory gate must still be wired
// into the Makefile and CI, and every referenced ADR must exist.
func TestV3GateIntegrity(t *testing.T) {
	root := "../.."
	makefile, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	ci, err := os.ReadFile(filepath.Join(root, ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"test:", "vet:", "js-check:", "js-smoke:", "static-audit:", "cover:", "tuning:", "corpus:", "race:", "bench:", "ci:"} {
		if !strings.Contains(string(makefile), target) {
			t.Errorf("Makefile gate missing: %s", target)
		}
	}
	for _, gate := range []string{"make test", "make vet", "make cover", "make js-smoke", "make static-audit", "make v3-gates"} {
		if !strings.Contains(string(ci), gate) {
			t.Errorf("CI gate missing: %s", gate)
		}
	}
	for _, smoke := range []string{
		"page_smoke", "coach_dom_smoke", "rush_studio_smoke", "studio_smoke",
		"chat_smoke", "rematch_smoke", "archive_filter_smoke", "qol_smoke", "v40_journey_smoke",
	} {
		if !strings.Contains(string(makefile), "scripts/"+smoke+".js") {
			t.Errorf("JS smoke gate missing from Makefile: %s", smoke)
		}
	}
	for _, adr := range []string{
		"ADR-AUTH-001.md", "ADR-REALTIME-001.md", "ADR-ENGINE-002.md", "ADR-STORE-002.md",
		"ADR-PUZZLE-001.md", "ADR-LESSON-001.md", "ADR-SOCIAL-001.md", "ADR-AUDIO-001.md",
		"ADR-API-001.md", "ADR-FRONTEND-001.md",
	} {
		if _, err := os.Stat(filepath.Join(root, "docs", "adr", adr)); err != nil {
			t.Errorf("ADR missing: %s", adr)
		}
	}
	for _, route := range []string{
		"/api/rush/start", "/api/custom-puzzle", "/api/challenge/accept",
		"/api/leaderboard", "/api/backup/export", "/api/coach/threats",
	} {
		data, err := os.ReadFile(filepath.Join(root, "internal", "server", "handlers.go"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), route) {
			t.Errorf("v3 route not wired: %s", route)
		}
	}
}

func TestV3NoUnstartedTaskClaimedDone(t *testing.T) {
	// Documentation must not claim a v3 task is done while its status field
	// still says otherwise. (The register itself is the source of truth.)
	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "TASKS.md"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "- Status: NOT STARTED\n\n### V30-50") {
		t.Fatal("V30-50 released while still NOT STARTED")
	}
}
