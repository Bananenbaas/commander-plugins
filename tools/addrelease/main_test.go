package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	page    = "https://github.com/Someone/a-plugin"
	apiPage = "https://api.github.com/repos/Someone/a-plugin/releases/tags/v1.1.0"
	files   = page + "/releases/download/v1.1.0/"
	zipText = "not even a ZIP file: nothing opens it"
	before  = `[
  {
    "id": "a-plugin",
    "name": "A plugin",
    "repo": "https://github.com/Someone/a-plugin",
    "description": "Shows this & that."
  }
]
`
)

type web map[string]string

type visit struct{ url, token string }

type visits struct {
	pages web
	seen  []visit
}

func (v *visits) RoundTrip(r *http.Request) (*http.Response, error) {
	v.seen = append(v.seen, visit{r.URL.String(), r.Header.Get("Authorization")})
	answer := &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r}
	text, found := v.pages[r.URL.String()]
	if !found {
		answer.StatusCode = http.StatusNotFound
	}
	if to, moved := strings.CutPrefix(text, "moved to "); moved {
		answer.StatusCode, text = http.StatusFound, ""
		answer.Header.Set("Location", to)
	}
	answer.Body = io.NopCloser(strings.NewReader(text))
	return answer, nil
}

func sumOf(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func (w web) sign() {
	w[files+"SHA256SUMS.txt"] = sumOf(w[files+"a-plugin-1.1.0.zip"]) + "  a-plugin-1.1.0.zip\n" +
		sumOf(w[files+"plugin-release.json"]) + "  plugin-release.json\n"
}

func goodWeb() web {
	w := web{
		apiPage:                      `{"tag_name":"v1.1.0","draft":false,"published_at":"2026-12-28T23:30:00Z","body":"ignored"}`,
		files + "a-plugin-1.1.0.zip": zipText,
		files + "plugin-release.json": `{"id":"a-plugin","version":"v1.1.0","min_commander":"v0.3.0-beta.3",` +
			`"zip":"a-plugin-1.1.0.zip","later":"unknown fields are fine"}`,
	}
	w.sign()
	return w
}

func addTo(t *testing.T, content, id, tag string, v *visits) (string, string, error) {
	t.Helper()
	folder := t.TempDir()
	path, text := filepath.Join(folder, "plugins.json"), filepath.Join(folder, "text.md")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	err := add(t.Context(), newSource(v, "secret"), path, text, id, tag)
	after, readErr := os.ReadFile(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	body, _ := os.ReadFile(text)
	return string(after), string(body), err
}

func TestReleaseIsAdded(t *testing.T) {
	v := &visits{pages: goodWeb()}
	after, body, err := addTo(t, before, "a-plugin", "v1.1.0", v)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(before, "this & that.\"\n", `this & that.",
    "releases": [
      {
        "version": "v1.1.0",
        "min_commander": "v0.3.0-beta.3",
        "date": "2026-12-28",
        "zip": "a-plugin-1.1.0.zip",
        "size": `+fmt.Sprint(len(zipText))+`,
        "sha256": "`+sumOf(zipText)+`",
        "changes": []
      }
    ]
`, 1)
	if after != want {
		t.Errorf("plugins.json:\n%s\nwant:\n%s", after, want)
	}
	for _, part := range []string{"a-plugin", "v1.1.0", sumOf(zipText), page + "/releases/tag/v1.1.0", "changes"} {
		if !strings.Contains(body, part) {
			t.Errorf("the text of the pull request doesn't hold %q:\n%s", part, body)
		}
	}
}

func TestTokenGoesOnlyToTheAPI(t *testing.T) {
	v := &visits{pages: goodWeb()}
	const elsewhere = "https://release-assets.githubusercontent.com/file"
	v.pages[elsewhere] = zipText
	v.pages[files+"a-plugin-1.1.0.zip"] = "moved to " + elsewhere
	if _, _, err := addTo(t, before, "a-plugin", "v1.1.0", v); err != nil {
		t.Fatal(err)
	}
	if len(v.seen) != 5 {
		t.Errorf("%d requests, want 5", len(v.seen))
	}
	for _, seen := range v.seen {
		if (seen.token != "") != (seen.url == apiPage) {
			t.Errorf("%s got the token %q", seen.url, seen.token)
		}
	}
}

func TestWrongReleaseIsNotAdded(t *testing.T) {
	info := func(from, to string) func(web) {
		return func(w web) {
			w[files+"plugin-release.json"] = strings.Replace(w[files+"plugin-release.json"], from, to, 1)
			w.sign()
		}
	}
	for name, tt := range map[string]struct {
		id, tag string
		spoil   func(web)
		want    string
	}{
		"a plugin that isn't listed": {"another", "v1.1.0", nil, "another"},
		"a tag that is a path":       {"a-plugin", "../../x", nil, "version"},
		"a commit":                   {"a-plugin", "163c11d", nil, "version"},
		"no release":                 {"a-plugin", "v1.1.1", nil, "404"},
		"a draft":                    {spoil: func(w web) { w[apiPage] = strings.Replace(w[apiPage], "false", "true", 1) }, want: "published"},
		"another tag in the answer":  {spoil: func(w web) { w[apiPage] = strings.Replace(w[apiPage], "v1.1.0", "v1.0.0", 1) }, want: "tag"},
		"another plugin":             {spoil: info(`"id":"a-plugin"`, `"id":"star-citizen"`), want: "id"},
		"another version":            {spoil: info(`"version":"v1.1.0"`, `"version":"v1.0.0"`), want: "version"},
		"a folder in the zip name":   {spoil: info(`"zip":"`, `"zip":"../`), want: "zip"},
		"no oldest Commander":        {spoil: info(`v0.3.0-beta.3`, ``), want: "min_commander"},
		"no JSON":                    {spoil: info(`{`, ``), want: "plugin-release.json"},
		"another zip than the sum":   {spoil: func(w web) { w[files+"a-plugin-1.1.0.zip"] += "x" }, want: "checksum"},
		"another info than the sum":  {spoil: func(w web) { w[files+"plugin-release.json"] += " " }, want: "checksum"},
		"no sum of the zip":          {spoil: func(w web) { cutLine(w, "a-plugin-1.1.0.zip") }, want: "SHA256SUMS.txt"},
		"no sum of the info":         {spoil: func(w web) { cutLine(w, "plugin-release.json") }, want: "SHA256SUMS.txt"},
		"a sum twice":                {spoil: func(w web) { w[files+"SHA256SUMS.txt"] += w[files+"SHA256SUMS.txt"] }, want: "twice"},
		"no sums at all":             {spoil: func(w web) { w[files+"SHA256SUMS.txt"] = "::error::hello\n" }, want: "SHA256SUMS.txt"},
		"an empty zip":               {spoil: func(w web) { w[files+"a-plugin-1.1.0.zip"] = ""; w.sign() }, want: "size"},
		"long info":                  {spoil: func(w web) { w[files+"plugin-release.json"] += strings.Repeat(" ", 1<<20); w.sign() }, want: "bigger"},
		"moved to another site":      {spoil: func(w web) { w[files+"a-plugin-1.1.0.zip"] = "moved to https://example.com/a.zip" }, want: "example.com"},
		"moved to a look-alike":      {spoil: func(w web) { w[files+"a-plugin-1.1.0.zip"] = "moved to https://evilgithubusercontent.com/a.zip" }, want: "evilgithub"},
		"moved to no encryption":     {spoil: func(w web) { w[files+"a-plugin-1.1.0.zip"] = "moved to http://github.com/a.zip" }, want: "http"},
	} {
		t.Run(name, func(t *testing.T) {
			if tt.id == "" {
				tt.id, tt.tag = "a-plugin", "v1.1.0"
			}
			v := &visits{pages: goodWeb()}
			if tt.spoil != nil {
				tt.spoil(v.pages)
			}
			after, _, err := addTo(t, before, tt.id, tt.tag, v)
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want something about %q", err, tt.want)
			}
			if err != nil && strings.Contains(err.Error(), "\n") {
				t.Errorf("the error has more than one line: %q", err)
			}
			if after != before {
				t.Error("plugins.json changed")
			}
		})
	}
}

func cutLine(w web, name string) {
	var kept strings.Builder
	for line := range strings.Lines(w[files+"SHA256SUMS.txt"]) {
		if !strings.Contains(line, name) {
			kept.WriteString(line)
		}
	}
	w[files+"SHA256SUMS.txt"] = kept.String()
}

func TestSameVersionIsNotAddedTwice(t *testing.T) {
	v := &visits{pages: goodWeb()}
	once, _, err := addTo(t, before, "a-plugin", "v1.1.0", v)
	if err != nil {
		t.Fatal(err)
	}
	if again, _, err := addTo(t, once, "a-plugin", "v1.1.0", v); err == nil || again != once {
		t.Errorf("got %v", err)
	}
}

func TestTooBigFileStopsTheDownload(t *testing.T) {
	endless := &visits{}
	client := newSource(roundTrip(func(r *http.Request) (*http.Response, error) {
		endless.seen = append(endless.seen, visit{url: r.URL.String()})
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{}, Request: r, Body: io.NopCloser(zeros{})}, nil
	}), "")
	if _, _, err := client.measure(t.Context(), files+"a-plugin-1.1.0.zip"); err == nil || !strings.Contains(err.Error(), "bigger") {
		t.Errorf("got %v", err)
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }
