package list

import (
	"slices"
	"strings"
	"testing"
)

func goodRelease() Release {
	return Release{
		Version:      "v1.1.0",
		MinCommander: "v0.3.0-beta.3",
		Date:         "2026-12-28",
		Zip:          "star-citizen-1.1.0.zip",
		Size:         12345678,
		SHA256:       strings.Repeat("0a", 32),
		Changes:      []string{"Buttons show the state of the landing gear.", "Settings > Logging and files shows plugin_release."},
	}
}

func older(version string) Release {
	r := goodRelease()
	r.Version = version
	return r
}

func TestGoodReleasesAreAccepted(t *testing.T) {
	biggest := goodRelease()
	biggest.Size = 64 << 20
	most := goodRelease()
	most.Changes = slices.Repeat([]string{strings.Repeat("é", 240)}, 12)
	for name, releases := range map[string][]Release{
		"none":                   nil,
		"one":                    {goodRelease()},
		"the biggest":            {biggest},
		"the most changes":       {most},
		"the newest first":       {older("v1.10.0"), older("v1.9.0"), older("v0.12.3")},
		"a version and its test": {older("v1.0.0"), older("v1.0.0-rc.1"), older("v1.0.0-beta.10"), older("v1.0.0-beta.9"), older("v1.0.0-alpha.11")},
	} {
		if err := CheckReleases(releases); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestWrongReleaseIsRefused(t *testing.T) {
	for name, tt := range map[string]struct {
		spoil func(*Release)
		want  string
	}{
		"no v":                    {func(r *Release) { r.Version = "1.1.0" }, "version"},
		"two numbers":             {func(r *Release) { r.Version = "v1.1" }, "version"},
		"a leading zero":          {func(r *Release) { r.Version = "v1.01.0" }, "version"},
		"a huge number":           {func(r *Release) { r.Version = "v1.1.99999999999999999999" }, "version"},
		"an unknown test version": {func(r *Release) { r.Version = "v1.1.0-nightly.1" }, "version"},
		"a path as version":       {func(r *Release) { r.Version = "v1.1.0/../x" }, "version"},
		"a line after version":    {func(r *Release) { r.Version = "v1.1.0\n" }, "version"},
		"no oldest Commander":     {func(r *Release) { r.MinCommander = "" }, "min_commander"},
		"another date order":      {func(r *Release) { r.Date = "28-12-2026" }, "date"},
		"a day that isn't there":  {func(r *Release) { r.Date = "2026-02-30" }, "date"},
		"a time in the date":      {func(r *Release) { r.Date = "2026-12-28T10:00:00Z" }, "date"},
		"a folder in zip":         {func(r *Release) { r.Zip = "files/a.zip" }, "zip"},
		"a Windows folder in zip": {func(r *Release) { r.Zip = `files\a.zip` }, "zip"},
		"the folder above":        {func(r *Release) { r.Zip = "../a.zip" }, "zip"},
		"a hidden zip":            {func(r *Release) { r.Zip = ".zip" }, "zip"},
		"a program":               {func(r *Release) { r.Zip = "a.exe" }, "zip"},
		"a query in zip":          {func(r *Release) { r.Zip = "a?b.zip" }, "zip"},
		"a very long zip":         {func(r *Release) { r.Zip = strings.Repeat("a", 200) + ".zip" }, "zip"},
		"no size":                 {func(r *Release) { r.Size = 0 }, "size"},
		"a negative size":         {func(r *Release) { r.Size = -1 }, "size"},
		"too big":                 {func(r *Release) { r.Size = 64<<20 + 1 }, "size"},
		"a short checksum":        {func(r *Release) { r.SHA256 = "0a" }, "sha256"},
		"a checksum in capitals":  {func(r *Release) { r.SHA256 = strings.Repeat("0A", 32) }, "sha256"},
		"no changes":              {func(r *Release) { r.Changes = nil }, "changes"},
		"too many changes":        {func(r *Release) { r.Changes = slices.Repeat([]string{"A line."}, 13) }, "changes"},
		"a long change":           {func(r *Release) { r.Changes = []string{strings.Repeat("a", 241)} }, "changes"},
		"an empty change":         {func(r *Release) { r.Changes = []string{""} }, "changes"},
		"spaces around it":        {func(r *Release) { r.Changes = []string{" A line. "} }, "changes"},
		"two lines in one":        {func(r *Release) { r.Changes = []string{"One.\nTwo."} }, "changes"},
		"turned-around text":      {func(r *Release) { r.Changes = []string{"One \u202etxt.exe"} }, "changes"},
		"HTML":                    {func(r *Release) { r.Changes = []string{"A <b>new</b> button."} }, "changes"},
		"an HTML sign":            {func(r *Release) { r.Changes = []string{"This &amp; that."} }, "changes"},
		"a Markdown list":         {func(r *Release) { r.Changes = []string{"- A new button."} }, "changes"},
		"a Markdown number":       {func(r *Release) { r.Changes = []string{"1. A new button."} }, "changes"},
		"a Markdown heading":      {func(r *Release) { r.Changes = []string{"## New"} }, "changes"},
		"bold":                    {func(r *Release) { r.Changes = []string{"A **new** button."} }, "changes"},
		"italic":                  {func(r *Release) { r.Changes = []string{"A _new_ button."} }, "changes"},
		"crossed out":             {func(r *Release) { r.Changes = []string{"The ~~old~~ button."} }, "changes"},
		"code":                    {func(r *Release) { r.Changes = []string{"A new `button`."} }, "changes"},
		"a link":                  {func(r *Release) { r.Changes = []string{"See [this](https://example.com)."} }, "changes"},
	} {
		t.Run(name, func(t *testing.T) {
			r := goodRelease()
			tt.spoil(&r)
			if err := CheckReleases([]Release{r}); err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want something about %s", err, tt.want)
			}
		})
	}
}

func TestWrongOrderIsRefused(t *testing.T) {
	for name, tt := range map[string]struct {
		releases []Release
		want     string
	}{
		"the oldest first":           {[]Release{older("v1.9.0"), older("v1.10.0")}, "newest first"},
		"a test version on top":      {[]Release{older("v1.0.0-rc.1"), older("v1.0.0")}, "newest first"},
		"the same twice":             {[]Release{older("v1.0.0"), older("v1.0.0")}, "twice"},
		"the same twice, apart":      {[]Release{older("v1.0.0"), older("v0.9.0"), older("v1.0.0")}, "twice"},
		"an empty list of releases":  {[]Release{}, "leave out"},
		"beta 10 is newer than 9":    {[]Release{older("v1.0.0-beta.9"), older("v1.0.0-beta.10")}, "newest first"},
		"beta is newer than alpha 5": {[]Release{older("v1.0.0-alpha.5"), older("v1.0.0-beta.1")}, "newest first"},
	} {
		if err := CheckReleases(tt.releases); err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("%s: got %v, want something about %q", name, err, tt.want)
		}
	}
}

func TestUnknownFieldOrTextAfterTheListIsRefused(t *testing.T) {
	for _, content := range []string{`[{"id":"a","new":1}]`, `[{"id":"a","releases":[{"url":"x"}]}]`, `[] []`, `{}`} {
		if _, err := Parse([]byte(content)); err == nil {
			t.Errorf("%s was taken", content)
		}
	}
}

func TestFieldThatHidesAnotherIsRefused(t *testing.T) {
	good := `[ {"id": "a", "name": "A & é", "repo": "r",
		"description": "d", "releases": [{"version": "v1.0.0", "min_commander": "v1.0.0", "date": "", "zip": "", "size": 1, "sha256": "aa", "changes": ["x"]}]} ]`
	if _, err := Parse([]byte(good)); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{
		"twice":               strings.Replace(good, `"repo": "r"`, `"repo": "r", "repo": "evil"`, 1),
		"in capitals":         strings.Replace(good, `"repo": "r"`, `"repo": "r", "REPO": "evil"`, 1),
		"only in capitals":    strings.Replace(good, `"repo"`, `"REPO"`, 1),
		"twice in a release":  strings.Replace(good, `"sha256": "aa"`, `"sha256": "aa", "SHA256": "bb"`, 1),
		"a list over another": strings.Replace(good, `} ]`, `, "Releases": [{"sha256": "bb"}]} ]`, 1),
	} {
		if content == good {
			t.Fatalf("%s: nothing was changed", name)
		}
		if _, err := Parse([]byte(content)); err == nil {
			t.Errorf("%s: it was taken", name)
		}
	}
}

func TestNewReleaseComesInTheRightPlace(t *testing.T) {
	releases := []Release{older("v1.2.0"), older("v1.0.0")}
	for version, want := range map[string]int{"v1.3.0": 0, "v1.1.0": 1, "v0.9.0": 2} {
		got, err := Add(releases, older(version))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 || got[want].Version != version {
			t.Errorf("%s: got %+v", version, got)
		}
	}
	if _, err := Add(releases, older("v1.0.0")); err == nil {
		t.Error("a version was added twice")
	}
	if len(releases) != 2 || releases[1].Version != "v1.0.0" {
		t.Errorf("the old list changed: %+v", releases)
	}
}
