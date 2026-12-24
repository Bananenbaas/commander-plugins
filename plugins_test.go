package plugins_test

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"
)

type plugin struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Repo        string `json:"repo"`
	Description string `json:"description"`
}

var (
	folderName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	repoPage   = regexp.MustCompile(`^https://github\.com/[A-Za-z0-9-]+/[A-Za-z0-9._-]+$`)
)

func readPlugins(t *testing.T) []plugin {
	t.Helper()
	content, err := os.ReadFile("plugins.json")
	if err != nil {
		t.Fatal(err)
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	var plugins []plugin
	if err := decoder.Decode(&plugins); err != nil {
		t.Fatal(err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		t.Fatalf("text after the list: %v", err)
	}
	if len(plugins) == 0 {
		t.Fatal("no plugins")
	}
	return plugins
}

func TestEveryPluginIsComplete(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range readPlugins(t) {
		if !folderName.MatchString(p.ID) {
			t.Errorf("id %q can't be a plugin's folder in Commander", p.ID)
		}
		if key := strings.ToLower(p.ID); seen[key] {
			t.Errorf("id %q comes twice", p.ID)
		} else {
			seen[key] = true
		}
		if !repoPage.MatchString(p.Repo) {
			t.Errorf("%s: repo %q isn't a page of a repo on GitHub", p.ID, p.Repo)
		}
		if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.Description) == "" {
			t.Errorf("%s: name or description is empty", p.ID)
		}
	}
}

func TestReadmeListsTheSamePlugins(t *testing.T) {
	content, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	rows := map[string]bool{}
	for line := range strings.Lines(string(content)) {
		if strings.HasPrefix(line, "| ") && strings.Contains(line, "](https://github.com/") {
			rows[strings.TrimSpace(line)] = true
		}
	}
	plugins := readPlugins(t)
	if len(rows) != len(plugins) {
		t.Errorf("README.md lists %d plugins, plugins.json %d", len(rows), len(plugins))
	}
	for _, p := range plugins {
		found := false
		for row := range rows {
			if strings.HasPrefix(row, "| "+p.Name+" | "+p.Description) && strings.Contains(row, "]("+p.Repo+") |") {
				found = true
			}
		}
		if !found {
			t.Errorf("README.md has no row with the name, description and repo of %s", p.ID)
		}
	}
}
