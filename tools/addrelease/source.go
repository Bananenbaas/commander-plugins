package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Bananenbaas/commander-plugins/internal/list"
)

const (
	infoFile = "plugin-release.json"
	sumsFile = "SHA256SUMS.txt"

	maxText      = 64 << 10
	maxAnswer    = 4 << 20
	maxRedirects = 5

	github = "https://github.com/"
	api    = "https://api.github.com/repos/"
)

var sumLine = regexp.MustCompile(`\A([0-9a-f]{64}) [ *]([A-Za-z0-9_.-]+)\z`)

type source struct {
	client *http.Client
	token  string
}

func newSource(transport http.RoundTripper, token string) source {
	return source{client: &http.Client{Transport: transport, CheckRedirect: checkRedirect}, token: token}
}

func checkRedirect(next *http.Request, earlier []*http.Request) error {
	if len(earlier) > maxRedirects {
		return errors.New("too many redirects")
	}
	if !isGitHub(next.URL) {
		return fmt.Errorf("%q is not a page of GitHub", next.URL.Scheme+"://"+next.URL.Host)
	}
	return nil
}

func isGitHub(page *url.URL) bool {
	return page.Scheme == "https" &&
		(page.Host == "github.com" || page.Host == "api.github.com" || strings.HasSuffix(page.Host, ".githubusercontent.com"))
}

func (s source) release(ctx context.Context, id, repo, tag string) (list.Release, error) {
	if err := list.CheckVersion(tag); err != nil {
		return list.Release{}, err
	}
	date, err := s.published(ctx, repo, tag)
	if err != nil {
		return list.Release{}, err
	}
	files := repo + "/releases/download/" + tag + "/"
	sums, err := s.checksums(ctx, files+sumsFile)
	if err != nil {
		return list.Release{}, err
	}
	info, err := s.info(ctx, files+infoFile, sums)
	if err != nil {
		return list.Release{}, err
	}
	if info.ID != id {
		return list.Release{}, fmt.Errorf("%s: the id is %q, not %q", infoFile, info.ID, id)
	}
	if info.Version != tag {
		return list.Release{}, fmt.Errorf("%s: the version is %q, not %q", infoFile, info.Version, tag)
	}
	if !list.IsZipName(info.Zip) {
		return list.Release{}, fmt.Errorf("%s: zip: %q is not the plain name of a ZIP file", infoFile, info.Zip)
	}
	size, sum, err := s.measure(ctx, files+info.Zip)
	if err != nil {
		return list.Release{}, err
	}
	if err := sums.check(info.Zip, sum); err != nil {
		return list.Release{}, err
	}
	r := list.Release{
		Version: tag, MinCommander: info.MinCommander, Date: date,
		Zip: info.Zip, Size: size, SHA256: sum, Changes: []string{},
	}
	return r, r.Check()
}

func (s source) published(ctx context.Context, repo, tag string) (string, error) {
	text, err := s.text(ctx, api+strings.TrimPrefix(repo, github)+"/releases/tags/"+tag, maxAnswer)
	if err != nil {
		return "", err
	}
	var answer struct {
		Tag       string    `json:"tag_name"`
		Draft     bool      `json:"draft"`
		Published time.Time `json:"published_at"`
	}
	if err := json.Unmarshal(text, &answer); err != nil {
		return "", fmt.Errorf("the answer of GitHub: %w", err)
	}
	if answer.Tag != tag {
		return "", fmt.Errorf("the release has the tag %q, not %q", answer.Tag, tag)
	}
	if answer.Draft || answer.Published.IsZero() {
		return "", fmt.Errorf("the release %s isn't published", tag)
	}
	return answer.Published.UTC().Format(time.DateOnly), nil
}

type checksums map[string]string

func (s source) checksums(ctx context.Context, page string) (checksums, error) {
	text, err := s.text(ctx, page, maxText)
	if err != nil {
		return nil, err
	}
	sums := checksums{}
	for line := range strings.Lines(string(text)) {
		found := sumLine.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		if found == nil {
			return nil, fmt.Errorf("%s: %q is not a checksum with a name", sumsFile, line)
		}
		if sums[found[2]] != "" {
			return nil, fmt.Errorf("%s: %s is in it twice", sumsFile, found[2])
		}
		sums[found[2]] = found[1]
	}
	return sums, nil
}

func (c checksums) check(name, sum string) error {
	switch c[name] {
	case sum:
		return nil
	case "":
		return fmt.Errorf("%s has no line for %s", sumsFile, name)
	}
	return fmt.Errorf("%s doesn't match its checksum in %s", name, sumsFile)
}

type releaseInfo struct {
	ID           string `json:"id"`
	Version      string `json:"version"`
	MinCommander string `json:"min_commander"`
	Zip          string `json:"zip"`
}

func (s source) info(ctx context.Context, page string, sums checksums) (releaseInfo, error) {
	text, err := s.text(ctx, page, maxText)
	if err != nil {
		return releaseInfo{}, err
	}
	sum := sha256.Sum256(text)
	if err := sums.check(infoFile, hex.EncodeToString(sum[:])); err != nil {
		return releaseInfo{}, err
	}
	var info releaseInfo
	if err := json.Unmarshal(text, &info); err != nil {
		return releaseInfo{}, fmt.Errorf("%s: %w", infoFile, err)
	}
	return info, nil
}

func (s source) text(ctx context.Context, page string, most int64) ([]byte, error) {
	body, err := s.open(ctx, page)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	text, err := io.ReadAll(io.LimitReader(body, most+1))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", page, err)
	}
	if int64(len(text)) > most {
		return nil, fmt.Errorf("%s is bigger than %d bytes", page, most)
	}
	return text, nil
}

func (s source) measure(ctx context.Context, page string) (int64, string, error) {
	body, err := s.open(ctx, page)
	if err != nil {
		return 0, "", err
	}
	defer body.Close()
	hash := sha256.New()
	size, err := io.Copy(hash, io.LimitReader(body, list.MaxZipSize+1))
	if err != nil {
		return 0, "", fmt.Errorf("%s: %w", page, err)
	}
	if size > list.MaxZipSize {
		return 0, "", fmt.Errorf("%s is bigger than %d bytes", page, list.MaxZipSize)
	}
	return size, hex.EncodeToString(hash.Sum(nil)), nil
}

func (s source) open(ctx context.Context, page string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, page, nil)
	if err != nil {
		return nil, err
	}
	if s.token != "" && strings.HasPrefix(page, api) {
		request.Header.Set("Authorization", "Bearer "+s.token)
	}
	answer, err := s.client.Do(request)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode != http.StatusOK {
		answer.Body.Close()
		return nil, fmt.Errorf("%s: GitHub answers %d", page, answer.StatusCode)
	}
	return answer.Body, nil
}
