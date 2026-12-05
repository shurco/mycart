package waf

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/pkg/logging"
)

// fetchTimeout bounds one synchronous download made on behalf of a request.
const fetchTimeout = 30 * time.Second

func (m *Manager) srcPath(kind, id string) string {
	return filepath.Join(m.dir, "lists", "src", kind, id+".txt")
}

func listOf(l *models.WAFIPLists, kind string) (*[]models.WAFIPSource, error) {
	switch kind {
	case KindAllow:
		return &l.Allow, nil
	case KindBlock:
		return &l.Block, nil
	}
	return nil, ErrInvalidKind
}

// IPLists returns the configured sources and the state of their last downloads.
func (m *Manager) IPLists(ctx context.Context) (*models.WAFIPLists, error) {
	return m.store.GetWAFIPLists(ctx)
}

// AddSource adds a list URL, downloads it at once so the operator sees the
// result, and rebuilds the merged list. A failed first download is an error and
// nothing is stored. clientIP is the requester; a block list that would block it
// is refused unless the allow list covers it.
func (m *Manager) AddSource(ctx context.Context, kind, rawURL, clientIP string) (*models.WAFIPSource, error) {
	rawURL, err := ValidateURL(rawURL)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return nil, err
	}
	sources, err := listOf(lists, kind)
	if err != nil {
		return nil, err
	}
	id := SourceID(rawURL)
	for _, s := range *sources {
		if s.ID == id {
			return nil, ErrSourceExists
		}
	}

	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()
	entries, err := m.fetcher.Fetch(fctx, rawURL)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrDownload, rawURL, err)
	}

	if kind == KindBlock && clientIP != "" && Contains(entries, clientIP) {
		allowed, _ := m.mergedEntries(lists.Allow, KindAllow)
		if !Contains(allowed, clientIP) {
			return nil, ErrWouldLockOut
		}
	}

	if err := writeAtomic(m.srcPath(kind, id), []byte(strings.Join(entries, "\n")+"\n")); err != nil {
		return nil, err
	}
	src := models.WAFIPSource{
		ID: id, URL: rawURL, Entries: len(entries),
		LastOK: time.Now().Unix(), LastTry: time.Now().Unix(),
	}
	*sources = append(*sources, src)
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		_ = os.Remove(m.srcPath(kind, id))
		return nil, err
	}

	if err := m.compileAndApply(ctx, lists); err != nil {
		return &src, err
	}
	return &src, nil
}

// RemoveSource removes a list URL and its downloaded file.
func (m *Manager) RemoveSource(ctx context.Context, kind, id, clientIP string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		return err
	}
	sources, err := listOf(lists, kind)
	if err != nil {
		return err
	}
	idx := -1
	for i, s := range *sources {
		if s.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrSourceNotFound
	}

	// If removing from whitelist and clientIP is in that source, check if blocklist would block them
	if kind == KindAllow && clientIP != "" {
		b, _ := os.ReadFile(m.srcPath(kind, id))
		removing := strings.Split(string(b), "\n")
		if Contains(removing, clientIP) {
			blocked, _ := m.mergedEntries(lists.Block, KindBlock)
			if Contains(blocked, clientIP) {
				return ErrWouldLockOut
			}
		}
	}

	*sources = append((*sources)[:idx], (*sources)[idx+1:]...)
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		return err
	}
	_ = os.Remove(m.srcPath(kind, id))
	return m.compileAndApply(ctx, lists)
}

// Refresh downloads the sources of kind ("" for both) again, then rebuilds the
// merged lists. Download and rebuild are separate steps: a source that fails
// keeps its previous file and only records the error, and the rebuild reloads
// the engine only when the merged result actually changed. With force false only
// sources whose interval has elapsed are fetched.
//
// Downloads happen outside the lock so that Apply, SaveConfig and the WAF
// toggle are not blocked for the duration of potentially slow network fetches.
func (m *Manager) Refresh(ctx context.Context, kind string, force bool) error {
	if kind != "" && kind != KindAllow && kind != KindBlock {
		return ErrInvalidKind
	}

	// Phase 1: snapshot what needs fetching (brief lock).
	m.mu.Lock()
	s, err := m.settings(ctx)
	if err != nil {
		m.mu.Unlock()
		return err
	}
	lists, err := m.store.GetWAFIPLists(ctx)
	if err != nil {
		m.mu.Unlock()
		return err
	}

	type fetchJob struct {
		kind string
		url  string
		id   string
	}
	var jobs []fetchJob
	interval := time.Duration(s.RefreshHours) * time.Hour
	now := time.Now()
	for _, k := range []string{KindAllow, KindBlock} {
		if kind != "" && kind != k {
			continue
		}
		sources, _ := listOf(lists, k)
		for _, src := range *sources {
			if !force && now.Sub(time.Unix(src.LastTry, 0)) < interval {
				continue
			}
			jobs = append(jobs, fetchJob{k, src.URL, src.ID})
		}
	}
	m.mu.Unlock()

	if len(jobs) == 0 {
		return nil
	}

	// Phase 2: download without the lock.
	type fetchResult struct {
		kind    string
		url     string
		entries []string
		err     error
		lastTry int64
	}
	results := make([]fetchResult, len(jobs))
	log := logging.New()
	for i, j := range jobs {
		fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
		entries, ferr := m.fetcher.Fetch(fctx, j.url)
		cancel()
		results[i] = fetchResult{j.kind, j.url, entries, ferr, time.Now().Unix()}
		if ferr != nil {
			log.Warn().Str("url", j.url).Err(ferr).Msg("waf iplist refresh failed")
		}
	}

	// Phase 3: apply results (re-acquire lock).
	m.mu.Lock()
	defer m.mu.Unlock()

	// Re-read in case sources changed while downloading.
	lists, err = m.store.GetWAFIPLists(ctx)
	if err != nil {
		return err
	}

	touched := false
	for _, res := range results {
		sources, _ := listOf(lists, res.kind)
		idx := -1
		for i, src := range *sources {
			if src.URL == res.url {
				idx = i
				break
			}
		}
		if idx < 0 {
			continue // source removed while downloading
		}
		src := &(*sources)[idx]
		src.LastTry = res.lastTry
		if res.err == nil {
			if err := writeAtomic(m.srcPath(res.kind, src.ID), []byte(strings.Join(res.entries, "\n")+"\n")); err != nil {
				src.LastError = err.Error()
			} else {
				src.LastError = ""
				src.LastOK = res.lastTry
				src.Entries = len(res.entries)
			}
		} else {
			src.LastError = res.err.Error()
		}
		touched = true
	}
	if !touched {
		return nil
	}
	if err := m.store.SetWAFIPLists(ctx, lists); err != nil {
		return err
	}
	return m.compileAndApply(ctx, lists)
}

// fetchInto downloads one source and records the outcome on it.
func (m *Manager) fetchInto(ctx context.Context, kind string, src *models.WAFIPSource) {
	fctx, cancel := context.WithTimeout(ctx, fetchTimeout)
	defer cancel()

	src.LastTry = time.Now().Unix()
	entries, err := m.fetcher.Fetch(fctx, src.URL)
	if err == nil {
		err = writeAtomic(m.srcPath(kind, src.ID), []byte(strings.Join(entries, "\n")+"\n"))
	}
	if err != nil {
		src.LastError = err.Error()
		return
	}
	src.LastError = ""
	src.LastOK = src.LastTry
	src.Entries = len(entries)
}

// mergedEntries reads the downloaded files of sources and merges them.
func (m *Manager) mergedEntries(sources []models.WAFIPSource, kind string) ([]string, error) {
	seen := map[string]struct{}{}
	for _, s := range sources {
		b, err := os.ReadFile(m.srcPath(kind, s.ID))
		if err != nil {
			continue // never downloaded successfully: contributes nothing
		}
		for _, l := range strings.Split(string(b), "\n") {
			if l = strings.TrimSpace(l); l != "" {
				seen[l] = struct{}{}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for e := range seen {
		out = append(out, e)
	}
	sort.Strings(out)
	return out, nil
}

// compileAndApply rewrites the merged lists/allow.txt and lists/block.txt and,
// if either changed, reloads the engine. The caller holds m.mu.
func (m *Manager) compileAndApply(ctx context.Context, lists *models.WAFIPLists) error {
	if err := m.ensureFiles(); err != nil {
		return err
	}
	changed := false
	for kind, sources := range map[string][]models.WAFIPSource{KindAllow: lists.Allow, KindBlock: lists.Block} {
		entries, _ := m.mergedEntries(sources, kind)
		data := ""
		if len(entries) > 0 {
			data = strings.Join(entries, "\n") + "\n"
		}
		path := filepath.Join(m.dir, "lists", kind+".txt")
		if old, err := os.ReadFile(path); err == nil && string(old) == data {
			continue
		}
		if err := writeAtomic(path, []byte(data)); err != nil {
			return err
		}
		changed = true
	}
	if !changed {
		return nil
	}
	return m.applyLocked(ctx)
}

// Run refreshes due sources periodically until ctx is done.
func (m *Manager) Run(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if !m.active.Load() {
				continue
			}
			if err := m.Refresh(ctx, "", false); err != nil {
				logging.New().Error().Err(err).Msg("waf iplist refresh")
			}
		}
	}
}
