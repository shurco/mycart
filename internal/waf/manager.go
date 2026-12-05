// Package waf runs the Coraza web application firewall in front of the whole
// application and owns everything the panel can change about it: the settings,
// the operator's own rules, and the downloaded IP allow and block lists.
//
// The OWASP Core Rule Set (both the latest and the LTS line) and the Coraza
// recommended configuration are compiled into the binary, so there is nothing
// to install or update at runtime.
package waf

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing/fstest"
	"time"

	corazaconf "github.com/corazawaf/coraza-coreruleset/coraza/v3"
	crs "github.com/corazawaf/coraza-coreruleset/crs/v4"
	lts "github.com/corazawaf/coraza-coreruleset/lts/v4"
	"github.com/corazawaf/coraza-coreruleset/plugins"
	"github.com/corazawaf/coraza/v3"
	corazafiber "github.com/gofiber/contrib/v3/coraza"
	"github.com/gofiber/fiber/v3"
	"github.com/jcchavezs/mergefs"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/pkg/logging"
)

// DisableEnv, when set to "off", keeps the WAF off whatever the settings say.
// It is the way back in for an operator whose rules lock the panel out.
const DisableEnv = "MYCART_WAF"

// SettingsPrefix is the admin API path prefix for WAF settings. These paths are
// never inspected: the CRS would block rule text and IP list updates and lock
// the operator out.
const SettingsPrefix = "/api/_/settings/waf"

// Source kinds.
const (
	KindAllow = "allow"
	KindBlock = "block"
)

var (
	// ErrInvalidConfig is returned when custom.conf does not compile or uses a
	// refused directive.
	ErrInvalidConfig = errors.New("invalid WAF configuration")
	// ErrInvalidKind is returned for a list kind other than allow or block.
	ErrInvalidKind = errors.New("kind must be allow or block")
	// ErrDownload is returned when a list could not be fetched.
	ErrDownload = errors.New("download failed")
	// ErrSourceNotFound is returned when removing a source that is not there.
	ErrSourceNotFound = errors.New("source not found")
	// ErrSourceExists is returned when adding a URL the list already has.
	ErrSourceExists = errors.New("source already added")
	// ErrWouldLockOut is returned when a blocklist would block the requester.
	ErrWouldLockOut = errors.New("the list contains your own IP address")
	// ErrPathLockOut is returned when a path rule would lock the operator out.
	ErrPathLockOut = errors.New("path rule would lock you out of the admin panel")
)

// Store is the persistence the manager needs; queries.Base provides it.
type Store interface {
	GetSettingByGroup(ctx context.Context, settings any) (any, error)
	GetWAFIPLists(ctx context.Context) (*models.WAFIPLists, error)
	SetWAFIPLists(ctx context.Context, lists *models.WAFIPLists) error
}

// Status is a snapshot for the panel.
type Status struct {
	// Active is true while requests are being inspected.
	Active bool `json:"active"`
	// Error is the last failure to load the rules, empty when the last load worked.
	Error     string `json:"error,omitempty"`
	LoadedAt  int64  `json:"loaded_at"`
	CRS       string `json:"crs_version"`
	CRSLTS    string `json:"crs_lts_version"`
	Disabled  bool   `json:"disabled_by_env"`
	AllowSize int    `json:"allow_entries"`
	BlockSize int    `json:"block_entries"`
}

// Manager is the WAF. Create it with New, call Apply once settings are
// available, and mount Middleware.
type Manager struct {
	dir     string
	store   Store
	fetcher *Fetcher

	// mu serialises everything that changes files or the engine.
	mu     sync.Mutex
	engine *corazafiber.Engine

	mw       atomic.Pointer[fiber.Handler]
	active   atomic.Bool
	loadedAt atomic.Int64
	lastErr  atomic.Pointer[string]
}

// New returns a Manager keeping its files in dir.
func New(dir string, store Store, fetcher *Fetcher) *Manager {
	if fetcher == nil {
		f, err := NewFetcher(false)
		if err != nil {
			panic("waf: " + err.Error())
		}
		fetcher = f
	}
	return &Manager{dir: dir, store: store, fetcher: fetcher}
}

// Middleware inspects requests while the WAF is active and is a pass-through
// otherwise. It is safe to mount before the WAF has ever been applied.
func (m *Manager) Middleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if !m.active.Load() || strings.HasPrefix(c.Path(), SettingsPrefix) {
			return c.Next()
		}
		h := m.mw.Load()
		if h == nil {
			return c.Next()
		}
		return (*h)(c)
	}
}

func disabledByEnv() bool { return strings.EqualFold(os.Getenv(DisableEnv), "off") }

// Apply loads the settings and brings the engine in line with them: it starts,
// reloads or stops the WAF. A failure leaves the previous rules running and is
// returned (and kept for Status).
func (m *Manager) Apply(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.applyLocked(ctx)
}

func (m *Manager) settings(ctx context.Context) (models.WAF, error) {
	s := &models.WAF{}
	if _, err := m.store.GetSettingByGroup(ctx, s); err != nil {
		return models.WAF{}, fmt.Errorf("load waf settings: %w", err)
	}
	return s.Normalized(), nil
}

func (m *Manager) applyLocked(ctx context.Context) error {
	s, err := m.settings(ctx)
	if err != nil {
		return err
	}
	if !s.Enabled || disabledByEnv() {
		m.active.Store(false)
		return nil
	}

	if err := m.ensureFiles(); err != nil {
		return m.fail(err)
	}
	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return m.fail(err)
	}
	hasAllow, hasBlock := m.nonEmpty(allowList), m.nonEmpty(blockList)
	if err := writeAtomic(filepath.Join(m.dir, mainFile), []byte(buildMain(s, hasAllow, hasBlock, lists.PathRules))); err != nil {
		return m.fail(err)
	}

	cfg := corazafiber.Config{
		DirectivesFile:    []string{mainFile},
		RootFS:            m.rootFS(nil),
		RequestBodyAccess: true,
	}
	if m.engine == nil {
		e, err := corazafiber.NewEngine(cfg)
		if err != nil {
			return m.fail(err)
		}
		m.engine = e
		h := e.Middleware()
		m.mw.Store(&h)
	} else if err := m.engine.Init(cfg); err != nil {
		// Init keeps the last working rules in place.
		return m.fail(err)
	}

	m.lastErr.Store(nil)
	m.loadedAt.Store(time.Now().Unix())
	m.active.Store(true)
	logging.New().Info().Str("mode", s.Mode).Str("crs", s.CRS).Int("paranoia", s.Paranoia).Msg("waf loaded")
	return nil
}

func (m *Manager) fail(err error) error {
	msg := err.Error()
	m.lastErr.Store(&msg)
	logging.New().Error().Err(err).Msg("waf load failed")
	return err
}

// rootFS is what the engine resolves Include and list file names against: the
// compiled-in bundles first, then the WAF directory. overlay, when set, shadows
// files of the directory (used to trial-compile a candidate custom.conf).
func (m *Manager) rootFS(overlay fs.FS) fs.FS {
	fsys := []fs.FS{}
	if overlay != nil {
		fsys = append(fsys, overlay)
	}
	fsys = append(fsys, crs.FS, lts.FS, plugins.FS, corazaconf.FS, os.DirFS(m.dir))
	return mergefs.Merge(fsys...)
}

// ensureFiles creates the directory layout and seeds the files the generated
// config includes, so that an include of a missing file never fails the load.
func (m *Manager) ensureFiles() error {
	if err := os.MkdirAll(filepath.Join(m.dir, "lists", "src", KindAllow), 0o775); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(m.dir, "lists", "src", KindBlock), 0o775); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(m.dir, customFile)); errors.Is(err, fs.ErrNotExist) {
		return writeAtomic(filepath.Join(m.dir, customFile), []byte(defaultCustomConfig))
	} else if err != nil {
		return err
	}
	return nil
}

func (m *Manager) nonEmpty(rel string) bool {
	st, err := os.Stat(filepath.Join(m.dir, rel))
	return err == nil && st.Size() > 0
}

// Config returns the operator's rules (custom.conf).
func (m *Manager) Config() (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.ensureFiles(); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(m.dir, customFile))
	return string(b), err
}

// SaveConfig replaces custom.conf. The candidate is compiled together with the
// current settings first, and nothing is written or reloaded unless it is valid.
func (m *Manager) SaveConfig(ctx context.Context, text string) error {
	if err := validateCustom(text); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	s, err := m.settings(ctx)
	if err != nil {
		return err
	}
	if err := m.ensureFiles(); err != nil {
		return err
	}
	overlay := fstest.MapFS{customFile: {Data: []byte(text)}}
	trial := buildMain(s, m.nonEmpty(allowList), m.nonEmpty(blockList), nil)
	waf, err := coraza.NewWAF(coraza.NewWAFConfig().
		WithRootFS(m.rootFS(overlay)).
		WithDirectives(trial))
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	_ = closeWAF(waf)

	path := filepath.Join(m.dir, customFile)
	old, _ := os.ReadFile(path)
	if err := writeAtomic(path, []byte(text)); err != nil {
		return err
	}
	if err := m.applyLocked(ctx); err != nil {
		// Cannot happen after a good trial, but never leave a file the engine
		// cannot load behind.
		_ = writeAtomic(path, old)
		return fmt.Errorf("%w: %v", ErrInvalidConfig, err)
	}
	return nil
}

// closeWAF releases a throwaway WAF when the library supports it.
func closeWAF(w coraza.WAF) error {
	if c, ok := w.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

// Status reports the current state.
func (m *Manager) Status() Status {
	st := Status{
		Active:   m.active.Load(),
		LoadedAt: m.loadedAt.Load(),
		CRS:      crs.Version,
		CRSLTS:   lts.Version,
		Disabled: disabledByEnv(),
	}
	if e := m.lastErr.Load(); e != nil {
		st.Error = *e
	}
	st.AllowSize = m.countLines(allowList)
	st.BlockSize = m.countLines(blockList)
	return st
}

func (m *Manager) countLines(rel string) int {
	b, err := os.ReadFile(filepath.Join(m.dir, rel))
	if err != nil {
		return 0
	}
	return strings.Count(string(b), "\n")
}

// ReviewData is the full audit snapshot returned by the review endpoint.
type ReviewData struct {
	Status           Status             `json:"status"`
	Settings         models.WAF         `json:"settings"`
	MainConf         string             `json:"main_conf"`
	IPLists          *models.WAFIPLists `json:"ip_lists"`
	AllowListContent string             `json:"allow_list_content"`
	BlockListContent string             `json:"block_list_content"`
	CorazaConf       string             `json:"coraza_conf"`
	CRSSetup         string             `json:"crs_setup"`
	CustomConf       string             `json:"custom_conf"`
	CRSFiles         []string           `json:"crs_files"`
}

// Review returns a full audit snapshot: running status, persisted settings,
// the generated main.conf, IP list sources, and merged list file contents.
func (m *Manager) Review(ctx context.Context) (ReviewData, error) {
	s, err := m.settings(ctx)
	if err != nil {
		return ReviewData{}, err
	}
	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return ReviewData{}, err
	}
	hasAllow := m.nonEmpty(allowList)
	hasBlock := m.nonEmpty(blockList)
	mainConf := buildMain(s, hasAllow, hasBlock, lists.PathRules)

	readList := func(rel string) string {
		b, err := os.ReadFile(filepath.Join(m.dir, rel))
		if err != nil {
			return ""
		}
		return string(b)
	}

	root := m.rootFS(nil)
	readBundle := func(name string) string {
		b, err := fs.ReadFile(root, name)
		if err != nil {
			return ""
		}
		return string(b)
	}
	listDir := func(dir string) []string {
		entries, err := fs.ReadDir(root, dir)
		if err != nil {
			return nil
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			if !e.IsDir() {
				names = append(names, e.Name())
			}
		}
		return names
	}

	setupFile, crsDir := "@crs-setup.conf.example", "@owasp_crs"
	if s.CRS == models.WAFCRSLTS {
		setupFile, crsDir = "@crs-setup-lts.conf.example", "@owasp_crs_lts"
	}

	return ReviewData{
		Status:           m.Status(),
		Settings:         s,
		MainConf:         mainConf,
		IPLists:          lists,
		AllowListContent: readList(allowList),
		BlockListContent: readList(blockList),
		CorazaConf:       readBundle("@coraza.conf-recommended"),
		CRSSetup:         readBundle(setupFile),
		CustomConf:       readList(customFile),
		CRSFiles:         listDir(crsDir),
	}, nil
}

// pathFile returns the absolute path of a path rule's downloaded IP list.
func (m *Manager) pathFile(ruleID int) string {
	return filepath.Join(m.dir, pathListFile(ruleID))
}

// nextPathRuleID returns the next available Coraza rule ID in the 1010–1099 range.
func nextPathRuleID(rules []models.WAFPathRule) (int, error) {
	max := rulePathBase - 1
	for _, r := range rules {
		if r.RuleID > max {
			max = r.RuleID
		}
	}
	next := max + 1
	if next >= 1100 {
		return 0, errors.New("path rule limit reached (max 90 rules)")
	}
	return next, nil
}

// AddPathRule adds a path-scoped IP allowlist rule, downloads it immediately,
// and rebuilds main.conf.
func (m *Manager) AddPathRule(ctx context.Context, path, rawURL, msg, clientIP string) (*models.WAFPathRule, error) {
	rawURL, err := ValidateURL(rawURL)
	if err != nil {
		return nil, err
	}
	// Validate before the lock so failures are cheap.
	if err := validatePathRule(path, msg); err != nil {
		return nil, fmt.Errorf("invalid path rule: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return nil, err
	}
	// Reject any duplicate URL regardless of path: same URL on different paths
	// would produce identical SourceIDs and break RemovePathRule.
	for _, r := range lists.PathRules {
		if r.URL == rawURL {
			return nil, ErrSourceExists
		}
	}
	ruleID, err := nextPathRuleID(lists.PathRules)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(m.pathFile(ruleID)), 0o775); err != nil {
		return nil, err
	}

	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	entries, err := m.fetcher.Fetch(fctx, rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDownload, rawURL, err)
	}
	if err := writeAtomic(m.pathFile(ruleID), []byte(strings.Join(entries, "\n")+"\n")); err != nil {
		return nil, err
	}

	// If path rule restricts admin panel and clientIP is not in the list, reject
	adminPaths := []string{"/api/_/", "/_/"}
	for _, prefix := range adminPaths {
		if strings.HasPrefix(path, prefix) || strings.HasPrefix(prefix, path) {
			if clientIP != "" && !Contains(entries, clientIP) {
				_ = os.Remove(m.pathFile(ruleID))
				return nil, ErrPathLockOut
			}
			break
		}
	}

	// Use the unique Coraza RuleID as the public identifier so RemovePathRule
	// always targets the correct rule.
	rule := models.WAFPathRule{
		ID: strconv.Itoa(ruleID), Path: strings.ToLower(path), URL: rawURL, RuleID: ruleID, Message: msg,
		Entries: len(entries), LastOK: time.Now().Unix(), LastTry: time.Now().Unix(),
	}
	originalLists := *lists
	lists.PathRules = append(lists.PathRules, rule)
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		_ = os.Remove(m.pathFile(ruleID))
		return nil, err
	}
	if err := m.applyLocked(ctx); err != nil {
		// Roll back: the config could not compile, so the rule must not persist.
		_ = os.Remove(m.pathFile(ruleID))
		_ = m.store.SetWAFIPLists(ctx, &originalLists)
		return nil, err
	}
	return &rule, nil
}

// RemovePathRule removes a path-scoped IP rule by ID and rebuilds main.conf.
func (m *Manager) RemovePathRule(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return err
	}
	idx := -1
	for i, r := range lists.PathRules {
		if r.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrSourceNotFound
	}
	ruleID := lists.PathRules[idx].RuleID
	lists.PathRules = append(lists.PathRules[:idx], lists.PathRules[idx+1:]...)
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		return err
	}
	_ = os.Remove(m.pathFile(ruleID))
	return m.applyLocked(ctx)
}

// RefreshPathRules re-downloads all path rule IP lists and rebuilds main.conf.
func (m *Manager) RefreshPathRules(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return err
	}
	log := logging.New()
	for i := range lists.PathRules {
		r := &lists.PathRules[i]
		r.LastTry = time.Now().Unix()
		fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
		entries, ferr := m.fetcher.Fetch(fctx, r.URL)
		cancel()
		if ferr == nil {
			ferr = writeAtomic(m.pathFile(r.RuleID), []byte(strings.Join(entries, "\n")+"\n"))
		}
		if ferr != nil {
			r.LastError = ferr.Error()
			log.Warn().Str("url", r.URL).Str("error", r.LastError).Msg("waf path rule refresh failed")
			continue
		}
		r.LastError = ""
		r.LastOK = r.LastTry
		r.Entries = len(entries)
	}
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		return err
	}
	return m.applyLocked(ctx)
}

// writeAtomic writes via a temporary file and a rename, so a reader (the engine
// loading rules) never sees a half-written file.
func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o775); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		_ = os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

var current atomic.Pointer[Manager]

// SetDefault installs the process-wide manager the admin handlers use.
func SetDefault(m *Manager) { current.Store(m) }

// Default returns the process-wide manager, or nil before NewApp installed one.
func Default() *Manager { return current.Load() }
