package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestReleaseHygieneGitignore(t *testing.T) {
	data, err := os.ReadFile(".gitignore")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(data), "\n")
	want := map[string]bool{
		"satranc": false, "/data/": false,
		"promt*.txt": false, "prompt*.txt": false,
		"*.db": false, "*.db-shm": false, "*.db-wal": false, "*.sqlite*": false,
	}
	for _, line := range lines {
		clean := strings.TrimSpace(line)
		if _, ok := want[clean]; ok {
			want[clean] = true
		}
	}
	for entry, found := range want {
		if !found {
			t.Errorf(".gitignore missing %q", entry)
		}
	}
}

func TestReleaseHygieneNoHardcodedSecrets(t *testing.T) {
	patterns := []*regexp.Regexp{
		regexp.MustCompile(`AIza[0-9A-Za-z_-]{20,}`),
		regexp.MustCompile(`sk-[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`ghp_[A-Za-z0-9]{20,}`),
		regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`),
		regexp.MustCompile(`AKIA[0-9A-Z]{16}`),
		regexp.MustCompile(`-----BEGIN (RSA |EC |OPENSSH )?PRIVATE KEY-----`),
	}
	root := "."
	err := filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			switch info.Name() {
			case ".git", "data":
				return filepath.SkipDir
			}
			return nil
		}
		name := filepath.Base(path)
		if strings.HasSuffix(name, "_test.go") || name == "release_hygiene_test.go" ||
			name == "BENCHMARKS.md" || name == "ROADMAP.md" || name == "TASKS.md" ||
			strings.HasSuffix(name, ".sum") {
			return nil
		}
		ext := filepath.Ext(name)
		if ext == ".go" || ext == ".js" || ext == ".html" || ext == ".md" || ext == ".yml" {
			body, err := os.ReadFile(path) // #nosec G122 -- test-only hygiene walk over checked-in tree
			if err != nil {
				return err
			}
			for _, pattern := range patterns {
				if loc := pattern.Find(body); loc != nil {
					t.Errorf("possible hardcoded secret in %s: %s", path, loc)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestReadmeCoversReleaseTopics(t *testing.T) {
	body, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatalf("README.md missing: %v", err)
	}
	for _, section := range []string{
		"# go-satranc", "## Features", "## Architecture", "## Build", "## Test", "## Run",
		"GO_SATRANC_DATA_DIR", "/healthz", "/api/metrics", "CGO_ENABLED=0",
	} {
		if !strings.Contains(string(body), section) {
			t.Errorf("README.md missing %q", section)
		}
	}
}
