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

// ConfigPath is the request path that saves custom.conf. It is never inspected:
// the CRS would block the very rule text being saved and so lock the operator
// out of fixing the rules.
const ConfigPath = "/api/_/settings/waf/config"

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
		fetcher = NewFetcher(false)
	}
	return &Manager{dir: dir, store: store, fetcher: fetcher}
}

// Middleware inspects requests while the WAF is active and is a pass-through
// otherwise. It is safe to mount before the WAF has ever been applied.
func (m *Manager) Middleware() fiber.Handler {
	return func(c fiber.Ctx) error {
		if !m.active.Load() || c.Path() == ConfigPath {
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
	hasAllow, hasBlock := m.nonEmpty(allowList), m.nonEmpty(blockList)
	if err := writeAtomic(filepath.Join(m.dir, mainFile), []byte(buildMain(s, hasAllow, hasBlock))); err != nil {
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
	trial := buildMain(s, m.nonEmpty(allowList), m.nonEmpty(blockList))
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
