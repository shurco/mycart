package waf

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
)

type fakeStore struct {
	mu    sync.Mutex
	waf   models.WAF
	lists models.WAFIPLists
}

func (f *fakeStore) GetSettingByGroup(_ context.Context, s any) (any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*(s.(*models.WAF)) = f.waf
	return s, nil
}

func (f *fakeStore) GetWAFIPLists(context.Context) (*models.WAFIPLists, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := models.WAFIPLists{
		Allow: append([]models.WAFIPSource{}, f.lists.Allow...),
		Block: append([]models.WAFIPSource{}, f.lists.Block...),
	}
	return &out, nil
}

func (f *fakeStore) SetWAFIPLists(_ context.Context, l *models.WAFIPLists) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists = *l
	return nil
}

func newManager(t *testing.T, s models.WAF) (*Manager, *fakeStore, *fiber.App) {
	t.Helper()
	st := &fakeStore{waf: s}
	m := New(t.TempDir(), st, NewFetcher(true))
	app := fiber.New(fiber.Config{ProxyHeader: fiber.HeaderXForwardedFor, TrustProxy: true, TrustProxyConfig: fiber.TrustProxyConfig{Proxies: []string{"0.0.0.0"}, Loopback: true}})
	app.Use(m.Middleware())
	app.All("/*", func(c fiber.Ctx) error { return c.SendString("ok") })
	return m, st, app
}

func get(t *testing.T, app *fiber.App, path, xff string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if xff != "" {
		req.Header.Set("X-Forwarded-For", xff)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

const attack = "/?id=1%27%20OR%201%3D1--"

func TestParseList(t *testing.T) {
	t.Parallel()
	good := "# c\n1.2.3.4 ; note\n10.0.0.1/8\n\n2001:db8::1\n1.2.3.4\n::ffff:5.6.7.8\n"
	got, err := ParseList(strings.NewReader(good))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"1.2.3.4", "10.0.0.0/8", "2001:db8::1", "5.6.7.8"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("got %v want %v", got, want)
	}

	for name, in := range map[string]string{
		"empty":   "",
		"html":    "<html>\n<body>oops</body>\n</html>\n",
		"slash0":  "0.0.0.0/0\n",
		"garbage": "a\nb\nc\n1.1.1.1\n",
	} {
		if _, err := ParseList(strings.NewReader(in)); !errors.Is(err, ErrInvalidList) {
			t.Errorf("%s: want ErrInvalidList, got %v", name, err)
		}
	}
}

func TestContains(t *testing.T) {
	t.Parallel()
	l := []string{"10.0.0.0/8", "1.2.3.4"}
	for ip, want := range map[string]bool{"10.9.9.9": true, "1.2.3.4": true, "1.2.3.5": false, "bad": false} {
		if Contains(l, ip) != want {
			t.Errorf("Contains(%s) != %v", ip, want)
		}
	}
}

func TestValidateURL(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"https://example.com/l.txt", "http://1.2.3.4/x"} {
		if _, err := ValidateURL(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "ftp://x/y", "file:///etc/passwd", "https://u:p@x/y", "https://", "nonsense"} {
		if _, err := ValidateURL(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestValidateCustom(t *testing.T) {
	t.Parallel()
	if err := validateCustom(defaultCustomConfig); err != nil {
		t.Fatalf("default config refused: %v", err)
	}
	for _, bad := range []string{
		"SecRuleEngine Off",
		"secauditlog /tmp/x",
		"SecDebugLog /tmp/x",
		"Include /etc/passwd",
		"Include custom.conf",
		"SecRule ARGS x \"id:1,phase:1,exec:/bin/sh\"",
		"SecAuditLog \\\n /tmp/x",
	} {
		if err := validateCustom(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if err := validateCustom("Include @owasp_plugins/x.conf"); err != nil {
		t.Errorf("@ include refused: %v", err)
	}
}

func TestBuildMain(t *testing.T) {
	t.Parallel()
	got := buildMain(models.WAF{Enabled: true, Mode: models.WAFModeBlock, CRS: models.WAFCRSLTS, Paranoia: 2}, true, true, nil)
	for _, want := range []string{
		"SecRuleEngine On", "@owasp_crs_lts/*.conf", "@crs-setup-lts.conf.example",
		"SecAuditLog /dev/stderr", "SecAuditLogParts ABFHZ", "ctl:ruleEngine=Off", "blocking_paranoia_level=2",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Index(got, "ctl:ruleEngine=Off") > strings.Index(got, "@owasp_crs_lts") {
		t.Error("allow rule must come before the CRS")
	}
	off := buildMain(models.WAF{}, false, false, nil)
	if !strings.Contains(off, "DetectionOnly") || strings.Contains(off, "ipMatchFromFile") {
		t.Errorf("unexpected defaults:\n%s", off)
	}
}

func TestSettingsValidate(t *testing.T) {
	t.Parallel()
	if err := (models.WAF{}).Validate(); err != nil {
		t.Errorf("zero value: %v", err)
	}
	for _, bad := range []models.WAF{{Mode: "x"}, {CRS: "x"}, {Paranoia: 5}, {RefreshHours: 721}} {
		if bad.Validate() == nil {
			t.Errorf("%+v accepted", bad)
		}
	}
}

func TestMiddlewareInactivePassesThrough(t *testing.T) {
	t.Parallel()
	m, _, app := newManager(t, models.WAF{})
	if err := m.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, attack, ""); got != 200 {
		t.Errorf("disabled WAF answered %d", got)
	}
}

func TestEngineModes(t *testing.T) {
	t.Parallel()
	for _, crs := range []string{models.WAFCRSLatest, models.WAFCRSLTS} {
		t.Run(crs, func(t *testing.T) {
			t.Parallel()
			m, st, app := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock, CRS: crs})
			if err := m.Apply(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := get(t, app, "/?q=hello", ""); got != 200 {
				t.Errorf("harmless request: %d", got)
			}
			if got := get(t, app, attack, ""); got != 403 {
				t.Errorf("attack in block mode: %d", got)
			}

			st.mu.Lock()
			st.waf.Mode = models.WAFModeDetection
			st.mu.Unlock()
			if err := m.Apply(t.Context()); err != nil {
				t.Fatal(err)
			}
			if got := get(t, app, attack, ""); got != 200 {
				t.Errorf("attack in detection mode: %d", got)
			}
		})
	}
}

func TestEnvSwitchDisables(t *testing.T) {
	t.Setenv(DisableEnv, "off")
	m, _, app := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock})
	if err := m.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, attack, ""); got != 200 {
		t.Errorf("env switch ignored: %d", got)
	}
	if !m.Status().Disabled || m.Status().Active {
		t.Errorf("status: %+v", m.Status())
	}
}

func TestSaveConfig(t *testing.T) {
	t.Parallel()
	m, _, app := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock})
	ctx := t.Context()
	if err := m.Apply(ctx); err != nil {
		t.Fatal(err)
	}

	cfg, err := m.Config()
	if err != nil || !strings.Contains(cfg, "Custom Coraza directives") {
		t.Fatalf("seed: %q %v", cfg, err)
	}

	// A broken file is refused and changes nothing.
	for _, bad := range []string{"NotADirective x", "SecRuleEngine Off"} {
		if err := m.SaveConfig(ctx, bad); !errors.Is(err, ErrInvalidConfig) {
			t.Errorf("%q: want ErrInvalidConfig, got %v", bad, err)
		}
	}
	if got, _ := m.Config(); got != cfg {
		t.Error("refused config was written")
	}
	if got := get(t, app, attack, ""); got != 403 {
		t.Errorf("engine changed by a refused config: %d", got)
	}

	// A path exemption takes effect at once.
	exempt := `SecRule REQUEST_URI "@beginsWith /exempt" "id:1100001,phase:1,pass,nolog,ctl:ruleEngine=Off"` + "\n"
	if err := m.SaveConfig(ctx, exempt); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, "/exempt"+attack[1:], ""); got != 200 {
		t.Errorf("exempt path: %d", got)
	}
	if got := get(t, app, attack, ""); got != 403 {
		t.Errorf("non-exempt path: %d", got)
	}
}

func TestConfigPathNeverInspected(t *testing.T) {
	t.Parallel()
	m, _, app := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock})
	if err := m.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	paths := []string{SettingsPrefix, SettingsPrefix + "/config", SettingsPrefix + "/iplists", SettingsPrefix + "/pathrules"}
	for _, path := range paths {
		if got := get(t, app, path+"?"+attack[2:], ""); got != 200 {
			t.Errorf("%s inspected: %d", path, got)
		}
	}
}

func listServer(t *testing.T, body string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestIPListsAllowOverridesBlock(t *testing.T) {
	t.Parallel()
	m, _, app := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock})
	ctx := t.Context()
	if err := m.Apply(ctx); err != nil {
		t.Fatal(err)
	}

	block := listServer(t, "# blocklist\n10.0.0.0/8\n")
	allow := listServer(t, "10.1.1.1\n")

	if _, err := m.AddSource(ctx, KindBlock, block.URL, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, "/?q=hi", "10.2.2.2"); got != 403 {
		t.Errorf("blocked ip: %d", got)
	}
	if got := get(t, app, "/?q=hi", "9.9.9.9"); got != 200 {
		t.Errorf("other ip: %d", got)
	}

	if _, err := m.AddSource(ctx, KindAllow, allow.URL, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, attack, "10.1.1.1"); got != 200 {
		t.Errorf("allowed ip must bypass block list and CRS: %d", got)
	}
	if got := get(t, app, "/?q=hi", "10.2.2.2"); got != 403 {
		t.Errorf("still blocked: %d", got)
	}

	// Removing the block source unblocks.
	lists, _ := m.IPLists(ctx)
	if err := m.RemoveSource(ctx, KindBlock, lists.Block[0].ID, ""); err != nil {
		t.Fatal(err)
	}
	if got := get(t, app, "/?q=hi", "10.2.2.2"); got != 200 {
		t.Errorf("after removal: %d", got)
	}
	if err := m.RemoveSource(ctx, KindBlock, "nope", ""); !errors.Is(err, ErrSourceNotFound) {
		t.Errorf("want ErrSourceNotFound, got %v", err)
	}
}

func TestAddSourceErrors(t *testing.T) {
	t.Parallel()
	m, _, _ := newManager(t, models.WAF{Enabled: true})
	ctx := t.Context()

	good := listServer(t, "10.0.0.0/8\n")
	if _, err := m.AddSource(ctx, "bogus", good.URL, ""); !errors.Is(err, ErrInvalidKind) {
		t.Errorf("kind: %v", err)
	}
	if _, err := m.AddSource(ctx, KindBlock, "ftp://x/y", ""); err == nil {
		t.Error("bad url accepted")
	}
	if _, err := m.AddSource(ctx, KindBlock, listServer(t, "<html>").URL, ""); !errors.Is(err, ErrInvalidList) {
		t.Errorf("html list: %v", err)
	}
	if _, err := m.AddSource(ctx, KindBlock, good.URL, "10.5.5.5"); !errors.Is(err, ErrWouldLockOut) {
		t.Errorf("lock-out: %v", err)
	}
	if _, err := m.AddSource(ctx, KindBlock, good.URL, "203.0.113.9"); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddSource(ctx, KindBlock, good.URL, "203.0.113.9"); !errors.Is(err, ErrSourceExists) {
		t.Errorf("duplicate: %v", err)
	}
	if lists, _ := m.IPLists(ctx); len(lists.Block) != 1 {
		t.Errorf("failed adds were stored: %+v", lists)
	}
}

func TestLockOutAllowedWhenWhitelisted(t *testing.T) {
	t.Parallel()
	m, _, _ := newManager(t, models.WAF{Enabled: true})
	ctx := t.Context()
	if _, err := m.AddSource(ctx, KindAllow, listServer(t, "10.5.5.5\n").URL, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := m.AddSource(ctx, KindBlock, listServer(t, "10.0.0.0/8\n").URL, "10.5.5.5"); err != nil {
		t.Errorf("whitelisted requester refused: %v", err)
	}
}

func TestRefreshKeepsOldFileOnFailure(t *testing.T) {
	t.Parallel()
	m, _, _ := newManager(t, models.WAF{Enabled: true})
	ctx := t.Context()

	var mu sync.Mutex
	body, status := "1.1.1.1\n", http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	if _, err := m.AddSource(ctx, KindBlock, srv.URL, ""); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	if err := m.Refresh(ctx, KindBlock, true); err != nil {
		t.Fatal(err)
	}
	lists, _ := m.IPLists(ctx)
	if lists.Block[0].LastError == "" || lists.Block[0].Entries != 1 {
		t.Errorf("failure not recorded or entries lost: %+v", lists.Block[0])
	}
	if st := m.Status(); st.BlockSize != 1 {
		t.Errorf("merged list changed on failure: %+v", st)
	}

	mu.Lock()
	status, body = http.StatusOK, "1.1.1.1\n2.2.2.2\n"
	mu.Unlock()
	if err := m.Refresh(ctx, "", true); err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.BlockSize != 2 {
		t.Errorf("refresh not applied: %+v", st)
	}
	if lists, _ = m.IPLists(ctx); lists.Block[0].LastError != "" {
		t.Errorf("error not cleared: %+v", lists.Block[0])
	}

	// Not forced and not due: nothing is fetched.
	mu.Lock()
	status = http.StatusInternalServerError
	mu.Unlock()
	if err := m.Refresh(ctx, "", false); err != nil {
		t.Fatal(err)
	}
	if lists, _ = m.IPLists(ctx); lists.Block[0].LastError != "" {
		t.Error("source fetched before its interval elapsed")
	}
	if err := m.Refresh(ctx, "bogus", false); !errors.Is(err, ErrInvalidKind) {
		t.Errorf("kind: %v", err)
	}
}

func TestReview(t *testing.T) {
	t.Parallel()
	m, _, _ := newManager(t, models.WAF{Enabled: true, Mode: models.WAFModeBlock})
	if err := m.Apply(t.Context()); err != nil {
		t.Fatal(err)
	}
	d, err := m.Review(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if !d.Status.Active {
		t.Error("review: status.Active should be true")
	}
	if !strings.Contains(d.MainConf, "SecRuleEngine On") {
		t.Errorf("main_conf missing SecRuleEngine On: %s", d.MainConf)
	}
	if d.Settings.Mode != models.WAFModeBlock {
		t.Errorf("settings.mode: %q", d.Settings.Mode)
	}
	if d.IPLists == nil {
		t.Error("ip_lists should not be nil")
	}
	// No sources added, so list files are empty.
	if d.AllowListContent != "" {
		t.Errorf("allow_list_content should be empty: %q", d.AllowListContent)
	}
}

func TestFetcherRefusesPrivateTargets(t *testing.T) {
	t.Parallel()
	srv := listServer(t, "1.1.1.1\n") // listens on loopback
	if _, err := NewFetcher(false).Fetch(t.Context(), srv.URL); err == nil {
		t.Error("loopback target was fetched")
	}
	if _, err := NewFetcher(true).Fetch(t.Context(), srv.URL); err != nil {
		t.Errorf("allowPrivate: %v", err)
	}
}
