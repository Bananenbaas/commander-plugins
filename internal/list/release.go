package list

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	MaxZipSize = 64 << 20

	maxChanges = 12
	maxChange  = 240
	maxZipName = 100
)

var (
	zipName        = regexp.MustCompile(`\A[A-Za-z0-9][A-Za-z0-9_.-]*\.zip\z`)
	checksum       = regexp.MustCompile(`\A[0-9a-f]{64}\z`)
	markdownOrHTML = regexp.MustCompile("[`*<\\[\\]]|__|~~|(?:\\A|\\s)_\\S|\\A(#|>|[-+] |[0-9]+[.)] )|&#?[A-Za-z0-9]+;")
)

func (r Release) Check() error {
	if err := CheckVersion(r.Version); err != nil {
		return fmt.Errorf("version: %w", err)
	}
	if err := CheckVersion(r.MinCommander); err != nil {
		return fmt.Errorf("min_commander: %w", err)
	}
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return fmt.Errorf("date: %q is not a date such as 2026-12-28", r.Date)
	}
	if !IsZipName(r.Zip) {
		return fmt.Errorf("zip: %q is not the plain name of a ZIP file", r.Zip)
	}
	if r.Size <= 0 || r.Size > MaxZipSize {
		return fmt.Errorf("size: %d is not between 1 and %d bytes", r.Size, MaxZipSize)
	}
	if !checksum.MatchString(r.SHA256) {
		return fmt.Errorf("sha256: %q is not 64 lowercase hexadecimal characters", r.SHA256)
	}
	return nil
}

func IsZipName(name string) bool {
	return len(name) <= maxZipName && zipName.MatchString(name)
}

func CheckReleases(releases []Release) error {
	if releases != nil && len(releases) == 0 {
		return errors.New("releases is empty: leave out the field until there is a release")
	}
	seen := map[string]bool{}
	for i, r := range releases {
		if err := r.Check(); err != nil {
			return fmt.Errorf("release %d: %w", i+1, err)
		}
		if err := checkChanges(r.Changes); err != nil {
			return fmt.Errorf("%s: changes: %w", r.Version, err)
		}
		if seen[r.Version] {
			return fmt.Errorf("%s is in the list twice", r.Version)
		}
		seen[r.Version] = true
		if i > 0 && compareVersions(releases[i-1].Version, r.Version) < 0 {
			return fmt.Errorf("%s comes after %s: put the newest first", r.Version, releases[i-1].Version)
		}
	}
	return nil
}

func checkChanges(changes []string) error {
	if len(changes) == 0 || len(changes) > maxChanges {
		return fmt.Errorf("there are %d lines, not 1 to %d", len(changes), maxChanges)
	}
	for _, line := range changes {
		switch {
		case line == "" || line != strings.TrimSpace(line):
			return fmt.Errorf("%q is empty or has spaces around it", line)
		case utf8.RuneCountInString(line) > maxChange:
			return fmt.Errorf("%q has more than %d characters", line, maxChange)
		case strings.ContainsFunc(line, isHidden):
			return fmt.Errorf("%q holds a line break or a hidden character", line)
		case markdownOrHTML.MatchString(line):
			return fmt.Errorf("%q holds Markdown or HTML", line)
		}
	}
	return nil
}

func isHidden(r rune) bool {
	return r == utf8.RuneError || unicode.In(r, unicode.Cc, unicode.Cf, unicode.Zl, unicode.Zp)
}

func Add(releases []Release, r Release) ([]Release, error) {
	at := len(releases)
	for i, old := range releases {
		switch order := compareVersions(r.Version, old.Version); {
		case order == 0:
			return nil, fmt.Errorf("%s is in the list already", r.Version)
		case order > 0 && at == len(releases):
			at = i
		}
	}
	return slices.Insert(slices.Clone(releases), at, r), nil
}
