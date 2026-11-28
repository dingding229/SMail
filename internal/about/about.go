// Package about 提供内置版本记录和可选的 GitHub 更新检查。
package about

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"smail/internal/netguard"
	"smail/internal/store"
)

var ErrDisabled = errors.New("版本更新检查已关闭")
var ErrUpstream = errors.New("无法获取版本信息，请稍后重试")
var ErrTimeout = errors.New("版本更新检查超时")
var repoName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,39}/[A-Za-z0-9_.-]{1,100}$`)
var semver = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)
var sha = regexp.MustCompile(`^[a-fA-F0-9]{40}$`)

const preference = "about.updateCheck"

type Section struct {
	Title string   `json:"title"`
	Items []string `json:"items"`
}
type Entry struct {
	Version  string    `json:"version"`
	Date     string    `json:"date"`
	Sections []Section `json:"sections"`
}
type Info struct {
	Version   string  `json:"version"`
	Commit    string  `json:"commit"`
	BuiltAt   string  `json:"builtAt"`
	Changelog []Entry `json:"changelog"`
}
type Update struct {
	CheckedAt       time.Time `json:"checkedAt"`
	LatestVersion   string    `json:"latestVersion,omitempty"`
	LatestCommit    string    `json:"latestCommit,omitempty"`
	UpdateAvailable bool      `json:"updateAvailable"`
	ReleaseURL      string    `json:"releaseUrl,omitempty"`
	Notes           string    `json:"notes,omitempty"`
}
type Service struct {
	Info        Info
	repo        store.SettingsRepository
	repository  string
	hardEnabled bool
	base        string
	client      *http.Client
	now         func() time.Time
	mu          sync.Mutex
	cached      Update
	until       time.Time
	lastErr     error
}

func New(repo store.SettingsRepository, repository string, enabled bool, info Info) (*Service, error) {
	if !repoName.MatchString(repository) || strings.HasSuffix(repository, "/.") || strings.HasSuffix(repository, "/..") {
		return nil, errors.New("SMAIL_UPDATE_REPO 必须是 GitHub 的 owner/repo")
	}
	transport := &http.Transport{DialContext: (netguard.Dialer{}).DialContext, TLSHandshakeTimeout: 3 * time.Second, MaxResponseHeaderBytes: 32 << 10, DisableKeepAlives: true}
	c := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return netguard.ErrBlocked }}
	return &Service{Info: info, repo: repo, repository: repository, hardEnabled: enabled, base: "https://api.github.com", client: c, now: time.Now}, nil
}
func Parse(raw string) []Entry {
	out := make([]Entry, 0)
	var entry *Entry
	var section *Section
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## ["):
			head, tail, ok := strings.Cut(line[4:], "]")
			if !ok || head == "" {
				continue
			}
			date := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(tail), "-"))
			if _, e := time.Parse(time.DateOnly, date); e != nil {
				date = ""
			}
			out = append(out, Entry{head, date, []Section{}})
			entry = &out[len(out)-1]
			section = nil
		case strings.HasPrefix(line, "### ") && entry != nil:
			entry.Sections = append(entry.Sections, Section{strings.TrimSpace(line[4:]), []string{}})
			section = &entry.Sections[len(entry.Sections)-1]
		case strings.HasPrefix(line, "- ") && section != nil:
			section.Items = append(section.Items, strings.TrimSpace(line[2:]))
		}
	}
	return out
}
func (s *Service) Enabled(ctx context.Context) (bool, error) {
	if !s.hardEnabled {
		return false, nil
	}
	raw, err := s.repo.Setting(ctx, preference)
	if errors.Is(err, store.ErrNotFound) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	var enabled bool
	err = json.Unmarshal(raw, &enabled)
	return enabled, err
}
func (s *Service) SetEnabled(ctx context.Context, value bool) (bool, error) {
	err := s.repo.SetSetting(ctx, preference, json.RawMessage(strconv.FormatBool(value)))
	return value && s.hardEnabled, err
}
func (s *Service) Check(ctx context.Context) (Update, error) {
	enabled, err := s.Enabled(ctx)
	if err != nil {
		return Update{}, err
	}
	if !enabled {
		return Update{}, ErrDisabled
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now().UTC()
	if now.Before(s.until) {
		return s.cached, s.lastErr
	}
	deadline, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := s.query(deadline, now)
	if ctx.Err() != nil {
		return Update{}, ctx.Err()
	}
	s.cached, s.lastErr = out, err
	if err != nil {
		s.until = now.Add(time.Minute)
	} else {
		s.until = now.Add(6 * time.Hour)
	}
	return out, err
}
func (s *Service) get(ctx context.Context, path string, dst any) (int, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, s.base+"/repos/"+s.repository+path, nil)
	if err != nil {
		return 0, ErrUpstream
	}
	r.Header.Set("User-Agent", "SMail-Version-Checker")
	r.Header.Set("Accept", "application/vnd.github+json")
	resp, err := s.client.Do(r)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return 0, ErrTimeout
		}
		return 0, ErrUpstream
	}
	defer resp.Body.Close()
	if resp.StatusCode == 404 {
		return 404, nil
	}
	if resp.StatusCode != 200 {
		return resp.StatusCode, ErrUpstream
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (512<<10)+1))
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 0, ErrTimeout
	}
	if err != nil || len(data) > 512<<10 || json.Unmarshal(data, dst) != nil {
		return 0, ErrUpstream
	}
	return 200, nil
}
func (s *Service) query(ctx context.Context, now time.Time) (Update, error) {
	out := Update{CheckedAt: now}
	var rel struct {
		Tag       string    `json:"tag_name"`
		URL       string    `json:"html_url"`
		Notes     string    `json:"body"`
		Published time.Time `json:"published_at"`
	}
	status, err := s.get(ctx, "/releases/latest", &rel)
	if err != nil {
		return out, err
	}
	if status == 200 {
		if strings.TrimSpace(rel.Tag) == "" || len(rel.Tag) > 160 {
			return out, ErrUpstream
		}
		out.LatestVersion = rel.Tag
		if u, e := url.Parse(rel.URL); e == nil && u.Scheme == "https" && strings.EqualFold(u.Host, "github.com") && u.User == nil && strings.HasPrefix(strings.ToLower(u.Path), "/"+strings.ToLower(s.repository)+"/releases/") {
			out.ReleaseURL = u.String()
		}
		notes := []rune(rel.Notes)
		out.Notes = string(notes[:min(8000, len(notes))])
		current, latest := semver.FindStringSubmatch(s.Info.Version), semver.FindStringSubmatch(rel.Tag)
		if current != nil && latest != nil {
			out.UpdateAvailable = compareVersion(current, latest) < 0
		} else if built, e := time.Parse(time.RFC3339, s.Info.BuiltAt); e == nil && !rel.Published.IsZero() {
			out.UpdateAvailable = rel.Published.After(built)
		} else {
			out.UpdateAvailable = s.Info.Version != "dev" && s.Info.Version != rel.Tag
		}
		return out, nil
	}
	var c struct {
		SHA string `json:"sha"`
	}
	status, err = s.get(ctx, "/commits/main", &c)
	if err != nil {
		return out, err
	}
	if status != 200 || !sha.MatchString(c.SHA) {
		return out, ErrUpstream
	}
	out.LatestCommit = c.SHA
	out.UpdateAvailable = sha.MatchString(s.Info.Commit) && !strings.EqualFold(c.SHA, s.Info.Commit)
	return out, nil
}
func numeric(a, b string) int {
	if len(a) != len(b) {
		return len(a) - len(b)
	}
	return strings.Compare(a, b)
}
func compareVersion(a, b []string) int {
	for i := 1; i <= 3; i++ {
		if c := numeric(a[i], b[i]); c != 0 {
			return c
		}
	}
	if a[4] == b[4] {
		return 0
	}
	if a[4] == "" {
		return 1
	}
	if b[4] == "" {
		return -1
	}
	x, y := strings.Split(a[4], "."), strings.Split(b[4], ".")
	for i := 0; i < min(len(x), len(y)); i++ {
		xi, yi := x[i], y[i]
		xd, yd := strings.Trim(xi, "0123456789") == "", strings.Trim(yi, "0123456789") == ""
		switch {
		case xd && yd:
			if c := numeric(xi, yi); c != 0 {
				return c
			}
		case xd:
			return -1
		case yd:
			return 1
		default:
			if c := strings.Compare(xi, yi); c != 0 {
				return c
			}
		}
	}
	return len(x) - len(y)
}
