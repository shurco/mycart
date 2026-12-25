package handlers

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"

	"github.com/shurco/mycart/internal/middleware"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/testutil"
	"github.com/shurco/mycart/pkg/webutil"
)

// TestRefreshUsesUpsertNotUpdate verifies that the refresh handler uses an
// upsert (AddSession) rather than a plain UPDATE so rotation still works after
// the session row expires.  We simulate an expired-and-swept row by deleting
// it between sign-in and refresh.
func TestRefreshUsesUpsertNotUpdate(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)
	app.Post("/api/sign/refresh", Refresh)
	app.Get("/api/protected", middleware.JWTProtected(), func(c fiber.Ctx) error {
		return webutil.StatusOK(c, "ok", nil)
	})

	// Sign in and extract the refresh cookie.
	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in",
		`{"email":"user@mail.com","password":"Pass123"}`, "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("sign-in failed: %d", resp.StatusCode)
	}
	var signInBody struct {
		Result struct {
			AccessToken string `json:"access_token"`
		} `json:"result"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&signInBody)
	_ = resp.Body.Close()

	var refreshCookie string
	for _, c := range resp.Cookies() {
		if c.Name == "token" {
			refreshCookie = "token=" + c.Value
		}
	}
	if refreshCookie == "" {
		t.Fatal("sign-in did not set refresh cookie")
	}

	// Delete the session row to simulate an expired-and-swept session.
	parsed, _, _ := new(jwt.Parser).ParseUnverified(signInBody.Result.AccessToken, jwt.MapClaims{})
	sessionID, _ := parsed.Claims.(jwt.MapClaims)["jti"].(string)
	if err := queries.DB().DeleteSession(t.Context(), sessionID); err != nil {
		t.Fatalf("delete session: %v", err)
	}

	// Refresh must succeed even though the session row is gone.
	refreshResp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/refresh", "", refreshCookie)
	testutil.AssertStatusCode(t, refreshResp.StatusCode, http.StatusOK)

	var refreshBody struct {
		Result struct {
			AccessToken string `json:"access_token"`
		} `json:"result"`
	}
	_ = json.NewDecoder(refreshResp.Body).Decode(&refreshBody)
	_ = refreshResp.Body.Close()
	if refreshBody.Result.AccessToken == "" {
		t.Fatal("refresh response missing access_token")
	}

	// The new access token must work on a protected endpoint: session row must
	// have been upserted, not just updated (a plain UPDATE is a no-op when the
	// row is gone, so the token would fail the revocation check).
	bearer := "Bearer " + refreshBody.Result.AccessToken
	protectedResp := testutil.DoRequest(t, app, http.MethodGet, "/api/protected", "", bearer)
	testutil.AssertStatus(t, protectedResp, http.StatusOK)
}

func TestSignIn_MalformedJSON(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)
	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in", "{not json", "")
	testutil.AssertStatus(t, resp, http.StatusBadRequest)
}

func TestSignOut_WithoutMiddlewareReturns500(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	// SignOut mounted alone (no JWTProtected middleware) → Locals never set → 500.
	app.Post("/api/sign/out", SignOut)
	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/out", "", "")
	testutil.AssertStatus(t, resp, http.StatusInternalServerError)
}

func TestSignOutRevokesSession(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)
	app.Post("/api/sign/out", middleware.JWTProtected(), SignOut)
	app.Get("/api/protected", middleware.JWTProtected(), func(c fiber.Ctx) error {
		return webutil.StatusOK(c, "ok", nil)
	})

	// Sign in and extract access token from body.
	signInResp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in",
		`{"email":"user@mail.com","password":"Pass123"}`, "")
	if signInResp.StatusCode != http.StatusOK {
		t.Fatalf("sign in failed: status %d", signInResp.StatusCode)
	}
	var signInBody struct {
		Result struct {
			AccessToken string `json:"access_token"`
		} `json:"result"`
	}
	if err := json.NewDecoder(signInResp.Body).Decode(&signInBody); err != nil {
		t.Fatalf("decode signin body: %v", err)
	}
	_ = signInResp.Body.Close()
	bearer := "Bearer " + signInBody.Result.AccessToken

	// Protected endpoint must work before sign-out.
	resp := testutil.DoRequest(t, app, http.MethodGet, "/api/protected", "", bearer)
	testutil.AssertStatus(t, resp, http.StatusOK)

	// Sign out using Bearer token (cookie is scoped to /api/sign/refresh).
	outResp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/out", "", bearer)
	testutil.AssertStatus(t, outResp, http.StatusNoContent)

	// Same access token must be rejected after sign-out.
	resp = testutil.DoRequest(t, app, http.MethodGet, "/api/protected", "", bearer)
	testutil.AssertStatus(t, resp, http.StatusUnauthorized)
}
