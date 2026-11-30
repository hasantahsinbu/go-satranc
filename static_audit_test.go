package main

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// knownDynamicIDs covers ids created at runtime or referenced by dead chains
// that V21-31 removes. Any new unresolved id fails the gate.
var knownDynamicIDs = map[string]bool{
	"accountBadge": true, "statusPill": true, "analysisChart": true,
	"analysisFen": true, "analysisMoves": true, "analysisPgn": true,
	"analysisSummary": true, "connDot": true, "connPill": true,
	"connText": true, "lobbyList": true, "mobileMenuBtn": true,
	"mobileNav": true, "onlineControls": true, "openingBadge": true,
	"toast": true,
	"analysisPostBtn": true, "commandPalette": true, "commandPaletteList": true,
	"commandPaletteInput": true,
}

var htmlIDRE = regexp.MustCompile(`\bid\s*=\s*["']([^"']+)["']`)
var jsIDRE = regexp.MustCompile(`(?:\$\(\s*|getElementById\(\s*)["']([A-Za-z][\w-]*)["']`)
var assetRE = regexp.MustCompile(`(?:src|href)\s*=\s*["']([^"']+)["']`)

func TestStaticAudit(t *testing.T) {
	ids := map[string]bool{}
	htmlFiles := []string{}
	if err := filepath.Walk("web", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() || filepath.Ext(path) != ".html" {
			return nil
		}
		htmlFiles = append(htmlFiles, path)
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		localIDs := map[string]bool{}
		for _, id := range htmlIDRE.FindAllStringSubmatch(string(data), -1) {
			if localIDs[id[1]] {
				t.Errorf("duplicate DOM id %q in %s", id[1], path)
			}
			localIDs[id[1]] = true
			ids[id[1]] = true
		}
		for _, ref := range assetRE.FindAllStringSubmatch(string(data), -1) {
			u := ref[1]
			if u == "" || u[0] != '/' || len(u) > 5 && u[:5] == "http" || len(u) > 5 && u[:5] == "data:" {
				continue
			}
			local := filepath.Join("web", u[1:])
			if _, err := os.Stat(local); err != nil {
				if filepath.Ext(u[1:]) == "" {
					continue // application route, not an asset
				}
				t.Errorf("broken asset link %s -> %s", path, u)
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(htmlFiles) == 0 {
		t.Fatal("no HTML files found")
	}
	jsFiles := []string{}
	for _, base := range []string{"web", "scripts"} {
		if err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err == nil && !info.IsDir() && filepath.Ext(path) == ".js" {
				jsFiles = append(jsFiles, path)
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range jsFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		for _, ref := range jsIDRE.FindAllStringSubmatch(string(data), -1) {
			if !ids[ref[1]] && !knownDynamicIDs[ref[1]] {
				t.Errorf("%s references unknown DOM id %q", path, ref[1])
			}
		}
	}
	if len(jsFiles) < 26 {
		t.Fatalf("only %d JS files discovered, want >= 26", len(jsFiles))
	}
}
