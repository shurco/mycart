package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v3"

	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/testutil"
	"github.com/shurco/mycart/internal/waf"
)

func wafApp(t *testing.T) (*fiber.App, string) {
	t.Helper()
	app, cookie, cleanup := testutil.SetupTestApp(t)
	t.Cleanup(cleanup)

	f, err := waf.NewFetcher(true)
	if err != nil {
		t.Fatal(err)
	}
	waf.SetDefault(waf.New(t.TempDir(), queries.DB(), f))
	t.Cleanup(func() { waf.SetDefault(nil) })

	s := app.Group("/api/_/settings")
	s.Patch("/waf", UpdateWAFSettings)
	s.Get("/waf/status", WAFStatus)
	s.Get("/waf/config", WAFConfig)
	s.Put("/waf/config", SaveWAFConfig)
	s.Get("/waf/iplists", WAFIPLists)
	s.Post("/waf/iplists/refresh", RefreshWAFIPLists)
	s.Post("/waf/iplists/:kind", AddWAFIPSource)
	s.Delete("/waf/iplists/:kind/:id", DeleteWAFIPSource)
	s.Get("/waf/review", WAFReview)
	s.Get("/:setting_key", GetSetting)
	s.Patch("/:setting_key", UpdateSetting)
	return app, cookie
}

func do(t *testing.T, app *fiber.App, cookie, method, path, body string, want int) map[string]any {
	t.Helper()
	resp := testutil.DoRequest(t, app, method, path, body, cookie)
	defer func() { _ = resp.Body.Close() }()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != want {
		t.Fatalf("%s %s = %d, want %d: %s", method, path, resp.StatusCode, want, raw)
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func TestWAF_NoManager(t *testing.T) {
	app, cookie, cleanup := testutil.SetupTestApp(t)
	defer cleanup()
	waf.SetDefault(nil)
	app.Get("/s", WAFStatus)
	do(t, app, cookie, http.MethodGet, "/s", "", http.StatusServiceUnavailable)
}

func TestWAF_Settings(t *testing.T) {
	app, cookie := wafApp(t)

	do(t, app, cookie, http.MethodGet, "/api/_/settings/waf", "", http.StatusOK)
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{"mode":"nope"}`, http.StatusBadRequest)
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{"paranoia":9}`, http.StatusBadRequest)
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{bad`, http.StatusBadRequest)

	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf",
		`{"enabled":true,"mode":"detection","crs":"lts","paranoia":2,"refresh_hours":12}`, http.StatusOK)
	res := do(t, app, cookie, http.MethodGet, "/api/_/settings/waf", "", http.StatusOK)
	got, _ := res["result"].(map[string]any)
	if got["enabled"] != true || got["crs"] != "lts" || got["paranoia"] != float64(2) {
		t.Errorf("stored settings: %v", got)
	}
	st := do(t, app, cookie, http.MethodGet, "/api/_/settings/waf/status", "", http.StatusOK)
	if r, _ := st["result"].(map[string]any); r["active"] != true {
		t.Errorf("status after enabling: %v", r)
	}

	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{"enabled":false}`, http.StatusOK)
	st = do(t, app, cookie, http.MethodGet, "/api/_/settings/waf/status", "", http.StatusOK)
	if r, _ := st["result"].(map[string]any); r["active"] != false {
		t.Errorf("status after disabling: %v", r)
	}

	// The list sources can only be written through their own endpoints.
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf_iplists", `{"value":"{}"}`, http.StatusBadRequest)
}

func TestWAF_Config(t *testing.T) {
	app, cookie := wafApp(t)
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{"enabled":true}`, http.StatusOK)

	res := do(t, app, cookie, http.MethodGet, "/api/_/settings/waf/config", "", http.StatusOK)
	if r, _ := res["result"].(map[string]any); !strings.Contains(r["config"].(string), "Custom Coraza") {
		t.Errorf("seed missing: %v", r)
	}

	body, _ := json.Marshal(map[string]string{"config": "NotADirective x"})
	do(t, app, cookie, http.MethodPut, "/api/_/settings/waf/config", string(body), http.StatusUnprocessableEntity)
	body, _ = json.Marshal(map[string]string{"config": "SecRuleEngine Off"})
	do(t, app, cookie, http.MethodPut, "/api/_/settings/waf/config", string(body), http.StatusUnprocessableEntity)
	do(t, app, cookie, http.MethodPut, "/api/_/settings/waf/config", `{bad`, http.StatusBadRequest)

	good := `SecRule REQUEST_URI "@beginsWith /x" "id:1100001,phase:1,pass,nolog"`
	body, _ = json.Marshal(map[string]string{"config": good})
	do(t, app, cookie, http.MethodPut, "/api/_/settings/waf/config", string(body), http.StatusOK)
	res = do(t, app, cookie, http.MethodGet, "/api/_/settings/waf/config", "", http.StatusOK)
	if r, _ := res["result"].(map[string]any); r["config"] != good {
		t.Errorf("config not stored: %v", r)
	}
}

func TestWAF_IPLists(t *testing.T) {
	app, cookie := wafApp(t)
	do(t, app, cookie, http.MethodPatch, "/api/_/settings/waf", `{"enabled":true}`, http.StatusOK)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/bad" {
			_, _ = w.Write([]byte("<html>nope</html>"))
			return
		}
		_, _ = w.Write([]byte("203.0.113.0/24\n198.51.100.7\n"))
	}))
	t.Cleanup(srv.Close)

	add := func(kind, u string, want int) map[string]any {
		b, _ := json.Marshal(map[string]string{"url": u})
		return do(t, app, cookie, http.MethodPost, "/api/_/settings/waf/iplists/"+kind, string(b), want)
	}

	add("nonsense", srv.URL, http.StatusBadRequest)
	add("block", "ftp://x/y", http.StatusBadRequest)
	add("block", srv.URL+"/bad", http.StatusUnprocessableEntity)
	add("block", "http://127.0.0.1:1/none", http.StatusUnprocessableEntity)

	res := add("block", srv.URL+"/ok", http.StatusOK)
	r, _ := res["result"].(map[string]any)
	if r["entries"] != float64(2) {
		t.Errorf("entries: %v", r)
	}
	id, _ := r["id"].(string)
	add("block", srv.URL+"/ok", http.StatusConflict)

	res = do(t, app, cookie, http.MethodGet, "/api/_/settings/waf/iplists", "", http.StatusOK)
	lists, _ := res["result"].(map[string]any)
	if b, _ := lists["block"].([]any); len(b) != 1 {
		t.Errorf("lists: %v", lists)
	}
	if a, _ := lists["allow"].([]any); a == nil || len(a) != 0 {
		t.Errorf("allow must be an empty array: %v", lists["allow"])
	}

	do(t, app, cookie, http.MethodPost, "/api/_/settings/waf/iplists/refresh", "", http.StatusOK)
	do(t, app, cookie, http.MethodPost, "/api/_/settings/waf/iplists/refresh?kind=zzz", "", http.StatusBadRequest)

	do(t, app, cookie, http.MethodDelete, "/api/_/settings/waf/iplists/block/nope", "", http.StatusNotFound)
	do(t, app, cookie, http.MethodDelete, "/api/_/settings/waf/iplists/zzz/"+id, "", http.StatusBadRequest)
	do(t, app, cookie, http.MethodDelete, "/api/_/settings/waf/iplists/block/"+id, "", http.StatusOK)
}

func TestWAFBlocksAttackAndLogs(t *testing.T) {
	adminApp, cookie := wafApp(t)

	// Enable WAF in block mode via the admin API.
	do(t, adminApp, cookie, http.MethodPatch, "/api/_/settings/waf",
		`{"enabled":true,"mode":"block","crs":"latest","paranoia":1,"refresh_hours":24}`, http.StatusOK)

	// Build a minimal app with the WAF middleware to test actual request blocking.
	m := waf.Default()
	if m == nil {
		t.Fatal("waf manager not set")
	}
	trafficApp := fiber.New()
	trafficApp.Use(m.Middleware())
	trafficApp.All("/*", func(c fiber.Ctx) error { return c.SendString("ok") })

	// Harmless request must pass.
	req := httptest.NewRequest(http.MethodGet, "/?q=hello", nil)
	resp, err := trafficApp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("harmless request: got %d, want 200", resp.StatusCode)
	}

	// SQL injection attack must be blocked.
	req = httptest.NewRequest(http.MethodGet, "/?id=1%27%20OR%201%3D1--", nil)
	resp, err = trafficApp.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Errorf("attack not blocked: got %d, want 403", resp.StatusCode)
	}

	// Status must show active, no load error.
	st := do(t, adminApp, cookie, http.MethodGet, "/api/_/settings/waf/status", "", http.StatusOK)
	r, _ := st["result"].(map[string]any)
	if r["active"] != true {
		t.Errorf("status.active: %v", r["active"])
	}
	if r["error"] != nil && r["error"] != "" {
		t.Errorf("status.error: %v", r["error"])
	}

	// Review must reflect block mode in generated main.conf.
	rv := do(t, adminApp, cookie, http.MethodGet, "/api/_/settings/waf/review", "", http.StatusOK)
	res, _ := rv["result"].(map[string]any)
	mainConf, _ := res["main_conf"].(string)
	if !strings.Contains(mainConf, "SecRuleEngine On") {
		t.Errorf("review.main_conf missing SecRuleEngine On: %s", mainConf)
	}
}

func TestWAFSettingsModelStored(t *testing.T) {
	_, _ = wafApp(t)
	got, err := queries.GetSettingByGroup[models.WAF](t.Context(), queries.DB())
	if err != nil {
		t.Fatal(err)
	}
	if got.Enabled {
		t.Error("fixtures must leave the WAF off")
	}
}
