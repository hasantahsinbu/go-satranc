package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTurkishStrings guards the Turkish-first UI while leaving PGN SAN in
// standard English notation.
func TestTurkishStrings(t *testing.T) {
	deny := []string{
		"New game", "Start game vs AI", "Play with Friend (Online)", "Board theme",
		"White Wins", "Black Wins", "Checkmate", "Arrows: On/Off",
		"Skip to content", "Connecting", "Game Over",
	}
	for _, base := range []string{"web"} {
		err := filepath.Walk(base, func(path string, info os.FileInfo, err error) error {
			if err != nil || info.IsDir() {
				return err
			}
			ext := filepath.Ext(path)
			if ext != ".html" && ext != ".js" {
				return nil
			}
			data, err := os.ReadFile(path) // #nosec G122 -- test-only string audit over checked-in tree
			if err != nil {
				return err
			}
			for _, word := range deny {
				if strings.Contains(string(data), word) {
					t.Errorf("%s still contains English UI literal %q", path, word)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	dom, err := os.ReadFile("web/core/dom.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, mapping := range []string{"K:'Ş'", "Q:'V'", "R:'K'", "B:'F'", "N:'A'"} {
		if !strings.Contains(string(dom), mapping) {
			t.Errorf("Turkish SAN mapping %q missing", mapping)
		}
	}
}
