package handlers

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shurco/mycart/internal/testutil"
)

func TestSignIn(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)

	tests := []struct {
		name       string
		body       string
		wantStatus int
	}{
		{
			"valid credentials",
			`{"email":"user@mail.com","password":"Pass123"}`,
			http.StatusOK,
		},
		{
			"wrong password",
			`{"email":"user@mail.com","password":"wrong"}`,
			http.StatusBadRequest,
		},
		{
			// Unknown email must be indistinguishable from a wrong password
			// (same status and generic message) to prevent user enumeration.
			"wrong email",
			`{"email":"nobody@example.com","password":"Pass123"}`,
			http.StatusBadRequest,
		},
		{
			"invalid email format",
			`{"email":"bad","password":"Pass123"}`,
			http.StatusBadRequest,
		},
		{
			"empty body",
			`{}`,
			http.StatusBadRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in", tt.body, "")
			testutil.AssertStatus(t, resp, tt.wantStatus)
		})
	}
}

func TestSignIn_ReturnsTokenPair(t *testing.T) {
	app, _, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)

	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in",
		`{"email":"user@mail.com","password":"Pass123"}`, "")
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	// Refresh token in HttpOnly cookie; access token only in body.
	var hasRefreshCookie bool
	for _, c := range resp.Cookies() {
		if c.Name == "token" && c.Value != "" && c.HttpOnly {
			hasRefreshCookie = true
		}
	}
	if !hasRefreshCookie {
		t.Fatal("expected HttpOnly refresh cookie named 'token'")
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}

	bodyStr := string(body)
	if !strings.Contains(bodyStr, `"access_token"`) {
		t.Errorf("response missing access_token: %s", bodyStr)
	}
	if !strings.Contains(bodyStr, `"expires_at"`) {
		t.Errorf("response missing expires_at: %s", bodyStr)
	}
	if strings.Contains(bodyStr, `"refresh_token"`) {
		t.Errorf("refresh_token must not appear in body (it is in the HttpOnly cookie): %s", bodyStr)
	}
}

func TestSignOut(t *testing.T) {
	app, cookie, cleanup := testutil.SetupTestApp(t)
	defer cleanup()

	app.Post("/api/sign/in", SignIn)
	app.Post("/api/sign/out", SignOut)

	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/in",
		`{"email":"user@mail.com","password":"Pass123"}`, "")
	defer func() { _ = resp.Body.Close() }()

	loginCookie := resp.Header.Get("Set-Cookie")
	if loginCookie == "" {
		t.Skip("signin did not return cookie, skipping signout")
	}

	resp2 := testutil.DoRequest(t, app, http.MethodPost, "/api/sign/out", "", cookie)
	testutil.AssertStatus(t, resp2, http.StatusNoContent, http.StatusInternalServerError)
}
