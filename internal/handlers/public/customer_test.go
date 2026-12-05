package handlers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/shurco/mycart/internal/digitalfiles"
	"github.com/shurco/mycart/internal/middleware"
	"github.com/shurco/mycart/internal/models"
	"github.com/shurco/mycart/internal/queries"
	"github.com/shurco/mycart/internal/testutil"
	"github.com/shurco/mycart/pkg/jwtutil"
)

// cabinetApp wires the cabinet the way routes.ApiPublicRoutes does, minus the
// rate limiter: the limiter is shared and per-IP, and a test that signs in
// repeatedly would trip it. The gate and the auth middleware are part of what
// is under test, so they are mounted here rather than left out.
func cabinetApp() *fiber.App {
	app := fiber.New()

	customer := app.Group("/api/customer", middleware.AccountEnabled())
	customer.Post("/signup", CustomerSignUp)
	customer.Post("/signin", CustomerSignIn)
	customer.Post("/signout", middleware.CustomerJWTProtected(), CustomerSignOut)
	customer.Post("/refresh", CustomerRefresh)
	customer.Get("/me", middleware.CustomerJWTProtected(), CustomerMe)
	customer.Get("/purchases", middleware.CustomerJWTProtected(), CustomerPurchases)
	customer.Get("/purchases/:file_id<len(15)>/download", middleware.CustomerJWTProtected(), CustomerDownload)

	return app
}

// enableCabinet turns the cabinet on for the test.
func enableCabinet(t *testing.T) {
	t.Helper()

	if err := queries.DB().UpdateSettingByGroup(t.Context(), &models.Account{Enabled: true, ExpireHours: 24}); err != nil {
		t.Fatalf("enable cabinet: %v", err)
	}
}

// cabinetBearer extracts the access_token from a sign-in response body and
// returns it in "Bearer <token>" form for use with testutil.DoRequest.
func cabinetBearer(t *testing.T, resp *http.Response) string {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()

	var payload struct {
		Result struct {
			AccessToken string `json:"access_token"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode signin response: %v", err)
	}
	if payload.Result.AccessToken == "" {
		t.Fatal("signin response missing access_token")
	}
	return "Bearer " + payload.Result.AccessToken
}

// TestCustomerCabinetDisabled is the off switch: a shop that does not want a
// cabinet must not present one, and must not admit that it could.
func TestCustomerCabinetDisabled(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	app := cabinetApp()

	requests := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/customer/signup", `{"email":"buyer@example.com","password":"Passw0rd!"}`},
		{http.MethodPost, "/api/customer/signin", `{"email":"buyer@example.com","password":"Passw0rd!"}`},
		{http.MethodPost, "/api/customer/signout", ""},
		{http.MethodGet, "/api/customer/me", ""},
		{http.MethodGet, "/api/customer/purchases", ""},
		{http.MethodGet, "/api/customer/purchases/" + cabinetFileID + "/download", ""},
	}

	for _, r := range requests {
		resp := testutil.DoRequest(t, app, r.method, r.path, r.body, "")
		testutil.AssertStatus(t, resp, http.StatusNotFound)
	}
}

func TestCustomerSignUpAndIn(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	t.Run("rejects a malformed payload", func(t *testing.T) {
		for _, body := range []string{
			`{"email":"not-an-email","password":"Passw0rd!"}`,
			`{"email":"buyer@example.com","password":"short"}`,
			`{"email":"","password":""}`,
		} {
			resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup", body, "")
			testutil.AssertStatus(t, resp, http.StatusBadRequest)
		}
	})

	t.Run("creates the account", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup",
			`{"email":"buyer@example.com","password":"Passw0rd!","name":"Ada"}`, "")
		testutil.AssertStatus(t, resp, http.StatusOK)
	})

	t.Run("refuses a duplicate address", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup",
			`{"email":"BUYER@example.com","password":"Passw0rd!"}`, "")
		testutil.AssertStatus(t, resp, http.StatusBadRequest)
	})

	t.Run("refuses a wrong password without saying why", func(t *testing.T) {
		status, body := readResponse(t, testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin",
			`{"email":"buyer@example.com","password":"Wrong123!"}`, ""))
		testutil.AssertStatusCode(t, status, http.StatusBadRequest)

		// An unknown address must be answered with the same status and the same
		// words, so the endpoint cannot be used to discover who has an account.
		unknownStatus, unknownBody := readResponse(t, testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin",
			`{"email":"nobody@example.com","password":"Wrong123!"}`, ""))
		testutil.AssertStatusCode(t, unknownStatus, http.StatusBadRequest)

		if got, want := messageOf(t, unknownBody), messageOf(t, body); got != want {
			t.Errorf("unknown address answered %q, wrong password answered %q", got, want)
		}
	})

	var cookie string

	t.Run("signs in, sets HttpOnly refresh cookie, returns access_token in body", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin",
			`{"email":"buyer@example.com","password":"Passw0rd!"}`, "")

		testutil.AssertStatusCode(t, resp.StatusCode, http.StatusOK)

		var hasRefreshCookie bool
		for _, c := range resp.Cookies() {
			if c.Name == middleware.CookieCustomerToken && c.Value != "" && c.HttpOnly {
				hasRefreshCookie = true
			}
		}
		if !hasRefreshCookie {
			t.Fatal("expected HttpOnly refresh cookie")
		}

		cookie = cabinetBearer(t, resp)
	})

	t.Run("serves the signed-in customer", func(t *testing.T) {
		status, got := readResponse(t, testutil.DoRequest(t, app, http.MethodGet, "/api/customer/me", "", cookie))
		testutil.AssertStatusCode(t, status, http.StatusOK)

		// The response carries what the cabinet needs and nothing more: the
		// account model holds a password hash, and it must not reach the wire.
		if !strings.Contains(got, "buyer@example.com") || strings.Contains(got, "password") {
			t.Errorf("unexpected body: %s", got)
		}
	})

	t.Run("refuses a request with no session", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodGet, "/api/customer/me", "", "")
		testutil.AssertStatus(t, resp, http.StatusUnauthorized)
	})

	t.Run("signs out and invalidates the session", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signout", "", cookie)
		testutil.AssertStatus(t, resp, http.StatusNoContent)

		// The row is gone, so the token that was just retired — and any copy of
		// it — must stop working before its TTL would have expired.
		resp = testutil.DoRequest(t, app, http.MethodGet, "/api/customer/me", "", cookie)
		testutil.AssertStatus(t, resp, http.StatusUnauthorized)
	})
}

// TestCustomerCabinetRejectsAnAdminSession proves the wiring end to end: the
// admin cookie is a perfectly valid token for the admin surface, backed by a
// real session row, and it must still not open the cabinet.
func TestCustomerCabinetRejectsAnAdminSession(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	sessionID := uuid.NewString()
	expires := time.Now().Add(time.Hour).Unix()
	if err := queries.DB().AddSession(t.Context(), sessionID,
		queries.SessionValue(queries.SessionRoleAdmin, ""), expires); err != nil {
		t.Fatalf("add admin session: %v", err)
	}

	token, err := jwtutil.GenerateNewToken(testutil.FixtureJWTSecret, sessionID, expires, nil)
	if err != nil {
		t.Fatalf("generate admin token: %v", err)
	}

	resp := testutil.DoRequest(t, app, http.MethodGet, "/api/customer/me", "",
		middleware.CookieCustomerToken+"="+token)
	testutil.AssertStatus(t, resp, http.StatusUnauthorized)
}

// cabinetFileID is a digital file the fixtures give the paid buyer
// (secret_image_1.png of the first product in their order).
const cabinetFileID = "QLYUrC7p3XuXRFC"

// signUpAndIn creates an account and returns a Bearer token for use with
// testutil.DoRequest. The two calls are kept together because every test below
// needs both and the cabinet never signs a new account in by itself.
func signUpAndIn(t *testing.T, app *fiber.App, email, password string) string {
	t.Helper()

	body := fmt.Sprintf(`{"email":%q,"password":%q}`, email, password)

	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup", body, "")
	testutil.AssertStatus(t, resp, http.StatusOK)

	resp = testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin", body, "")
	testutil.AssertStatusCode(t, resp.StatusCode, http.StatusOK)
	return cabinetBearer(t, resp)
}

// digitalFileName returns the stored name of a digital file, which is the part
// of its path on disk.
func digitalFileName(t *testing.T, fileID string) string {
	t.Helper()

	var name string
	err := queries.DB().ProductQueries.DB.QueryRowContext(t.Context(),
		`SELECT name FROM digital_file WHERE id = ?`, fileID).Scan(&name)
	if err != nil {
		t.Fatalf("load digital file name: %v", err)
	}
	return name
}

// writeDigitalFile puts a file's bytes where the download endpoint looks for
// them. The test suite runs in a temporary directory, so this leaves nothing
// behind in the tree.
func writeDigitalFile(t *testing.T, fileID, ext string, payload []byte) {
	t.Helper()

	if err := os.MkdirAll(digitalfiles.Dir, 0o775); err != nil {
		t.Fatalf("mkdir digitals: %v", err)
	}
	if err := os.WriteFile(digitalfiles.Path(digitalFileName(t, fileID), ext), payload, 0o644); err != nil {
		t.Fatalf("write digital file: %v", err)
	}
}

// cabinetPurchases is the part of the purchases response the tests read.
type cabinetPurchases struct {
	Success bool `json:"success"`
	Result  struct {
		Purchases []cabinetPurchase `json:"purchases"`
	} `json:"result"`
}

// cabinetPurchase is one order in the cabinet's list.
type cabinetPurchase struct {
	ID          string                `json:"id"`
	Created     int64                 `json:"created"`
	AmountTotal int                   `json:"amount_total"`
	Currency    string                `json:"currency"`
	Items       []cabinetPurchaseItem `json:"items"`
}

// cabinetPurchaseItem is one line of an order, with whatever it hands over.
type cabinetPurchaseItem struct {
	ProductID string                `json:"product_id"`
	Name      string                `json:"name"`
	Slug      string                `json:"slug"`
	Quantity  int                   `json:"quantity"`
	Digital   string                `json:"digital"`
	Files     []cabinetPurchaseFile `json:"files"`
	Codes     []string              `json:"codes"`
}

// cabinetPurchaseFile is a file the buyer may download.
type cabinetPurchaseFile struct {
	ID       string `json:"id"`
	OrigName string `json:"orig_name"`
}

// TestCustomerPurchasesEndpoint is the cabinet's own list: what a buyer sees
// after signing in, and what a buyer who has bought nothing sees.
func TestCustomerPurchasesEndpoint(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	t.Run("refuses an anonymous request", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodGet, "/api/customer/purchases", "", "")
		testutil.AssertStatus(t, resp, http.StatusUnauthorized)
	})

	// The fixtures leave a paid order against this address, with two products
	// sold in the two ways that deliver something: files to download, and a key
	// claimed for the cart.
	cookie := signUpAndIn(t, app, "user@gmail.com", "Passw0rd!")

	t.Run("lists the paid order and what it hands over", func(t *testing.T) {
		assertPaidOrderListed(t, app, cookie)
	})

	t.Run("shows an empty list to a buyer with no orders", func(t *testing.T) {
		assertNoOrdersListed(t, app)
	})
}

// assertPaidOrderListed checks the order the fixtures give a signed-in buyer:
// the one order, its header, what each line hands over, and what the payload
// leaves out.
func assertPaidOrderListed(t *testing.T, app *fiber.App, cookie string) {
	t.Helper()

	body, got := listPurchasesAs(t, app, cookie)

	if len(got.Result.Purchases) != 1 {
		t.Fatalf("purchases = %d, want 1: %s", len(got.Result.Purchases), body)
	}
	purchase := got.Result.Purchases[0]
	if purchase.ID != "iodz4ibf5h5zmov" || purchase.AmountTotal != 6300 || purchase.Currency != "USD" {
		t.Errorf("purchase = %+v", purchase)
	}
	if purchase.Created == 0 {
		t.Error("purchase carries no created timestamp")
	}

	assertOrderedItems(t, purchase.Items)

	// The list is the buyer's own, so it does not need to name them — and the
	// address they typed at checkout is not part of it.
	if strings.Contains(body, "user@gmail.com") {
		t.Errorf("the response carries the buyer's address: %s", body)
	}
}

// assertOrderedItems checks the three lines of the order, each found by the
// product it was sold as.
func assertOrderedItems(t *testing.T, items []cabinetPurchaseItem) {
	t.Helper()

	if len(items) != 3 {
		t.Fatalf("items = %d, want 3: %+v", len(items), items)
	}

	byProduct := map[string]int{}
	for i, item := range items {
		byProduct[item.ProductID] = i
		if item.Name == "" || item.Slug == "" || item.Quantity != 1 {
			t.Errorf("item = %+v", item)
		}
	}

	assertFileItem(t, items[byProduct["fv6c9s9cqzf36sc"]])
	assertKeyItem(t, items[byProduct["xrtb1b919t2nuj9"]])
	assertExternalItem(t, items[byProduct["7mweb67t8xv9pzx"]])
}

// assertFileItem checks the line that is downloaded: both uploads, each labelled
// with the name the buyer will see.
func assertFileItem(t *testing.T, item cabinetPurchaseItem) {
	t.Helper()

	if item.Digital != "file" {
		t.Errorf("digital = %q, want file", item.Digital)
	}
	wantFiles := []string{"secret_image_1.png", "secret_image_2.png"}
	if len(item.Files) != len(wantFiles) {
		t.Fatalf("files = %+v, want %v", item.Files, wantFiles)
	}
	for i, name := range wantFiles {
		if item.Files[i].OrigName != name || item.Files[i].ID == "" {
			t.Errorf("file %d = %+v, want %q", i, item.Files[i], name)
		}
	}
}

// assertKeyItem checks the line that hands over a key. The key this order
// claimed, and only it: the product holds four more, still unclaimed, and
// printing them here would hand this buyer the shop's stock.
func assertKeyItem(t *testing.T, item cabinetPurchaseItem) {
	t.Helper()

	if item.Digital != "data" {
		t.Errorf("digital = %q, want data", item.Digital)
	}
	if len(item.Codes) != 1 || item.Codes[0] != "ff0b48d1-0a75-4d67-a0ac-e6243cfd6cec" {
		t.Errorf("codes = %+v, want the one claimed key", item.Codes)
	}
}

// assertExternalItem checks that an order delivered by an external API has
// nothing to hand over.
func assertExternalItem(t *testing.T, item cabinetPurchaseItem) {
	t.Helper()

	if len(item.Files) != 0 || len(item.Codes) != 0 {
		t.Errorf("api item carries deliverables: %+v", item)
	}
}

// assertNoOrdersListed checks that a buyer who has bought nothing gets an empty
// list, while another address's paid order sits in the same table.
func assertNoOrdersListed(t *testing.T, app *fiber.App) {
	t.Helper()

	other := signUpAndIn(t, app, "nobody@example.com", "Passw0rd!")

	_, got := listPurchasesAs(t, app, other)
	if len(got.Result.Purchases) != 0 {
		t.Errorf("purchases = %+v, want none", got.Result.Purchases)
	}
}

// listPurchasesAs calls the cabinet's list as one buyer and returns the raw
// body along with the decoded payload.
func listPurchasesAs(t *testing.T, app *fiber.App, cookie string) (string, cabinetPurchases) {
	t.Helper()

	status, body := readResponse(t, testutil.DoRequest(t, app, http.MethodGet,
		"/api/customer/purchases", "", cookie))
	testutil.AssertStatusCode(t, status, http.StatusOK)

	var got cabinetPurchases
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return body, got
}

// TestCustomerDownload covers the download endpoint: what a buyer who paid may
// take away, and the ways a request may fail to be entitled to it.
func TestCustomerDownload(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	payload := []byte("%PDF-1.4 a guide the buyer paid for")
	writeDigitalFile(t, cabinetFileID, "png", payload)

	// A file of a product this buyer never bought, so the endpoint has one it
	// must refuse even though the file exists.
	unbought, err := queries.DB().AddDigitalFile(t.Context(), "k4pkxqhn4p0xhoc",
		"99999999-9999-4999-8999-999999999999", "pdf", "somebody-elses.pdf")
	if err != nil {
		t.Fatalf("add unbought digital file: %v", err)
	}
	writeDigitalFile(t, unbought.ID, "pdf", []byte("not yours"))

	cookie := signUpAndIn(t, app, "user@gmail.com", "Passw0rd!")
	stranger := signUpAndIn(t, app, "stranger@example.com", "Passw0rd!")

	t.Run("streams a file the buyer paid for", func(t *testing.T) {
		resp := testutil.DoRequest(t, app, http.MethodGet,
			"/api/customer/purchases/"+cabinetFileID+"/download", "", cookie)

		// Read before asserting: AssertStatus closes the body.
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		_ = resp.Body.Close()
		testutil.AssertStatus(t, resp, http.StatusOK)

		if !bytes.Equal(body, payload) {
			t.Errorf("body = %q, want the stored bytes", body)
		}
		if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "secret_image_1.png") {
			t.Errorf("Content-Disposition = %q, want the upload name", cd)
		}
		if ct := resp.Header.Get("Content-Type"); ct != "application/octet-stream" {
			t.Errorf("Content-Type = %q", ct)
		}
		if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", nosniff)
		}
	})

	// Every refusal below has to look the same from outside. A response that
	// told "no such file" from "not yours" would turn the endpoint into a way
	// to walk the shop's catalogue of guides by id.
	refusals := []struct {
		name   string
		fileID string
		cookie string
		status int
	}{
		{"signed out", cabinetFileID, "", http.StatusUnauthorized},
		{"signed in but bought nothing", cabinetFileID, stranger, http.StatusNotFound},
		{"a file of a product the buyer never bought", unbought.ID, cookie, http.StatusNotFound},
		{"no such file", "abcdefghijklmno", cookie, http.StatusNotFound},
	}

	for _, tt := range refusals {
		t.Run(tt.name, func(t *testing.T) {
			resp := testutil.DoRequest(t, app, http.MethodGet,
				"/api/customer/purchases/"+tt.fileID+"/download", "", tt.cookie)
			testutil.AssertStatus(t, resp, tt.status)
		})
	}

	t.Run("serves nothing when the file is missing on disk", func(t *testing.T) {
		// A file of a product the buyer did pay for, whose bytes were never
		// written: the row is theirs and the file is still unreachable, and the
		// buyer can tell nothing from the answer.
		orphan, err := queries.DB().AddDigitalFile(t.Context(), "fv6c9s9cqzf36sc",
			"88888888-8888-4888-8888-888888888888", "pdf", "gone.pdf")
		if err != nil {
			t.Fatalf("add orphan file: %v", err)
		}

		resp := testutil.DoRequest(t, app, http.MethodGet,
			"/api/customer/purchases/"+orphan.ID+"/download", "", cookie)
		testutil.AssertStatus(t, resp, http.StatusNotFound)
	})
}

// TestCustomerSessionStoredWithRefreshExpiry verifies that the session row
// written on sign-in has the refresh token's expiry (7 days), not the access
// token's (15 minutes). Without this fix CustomerRefresh would fail for any
// customer idle longer than 15 minutes.
func TestCustomerSessionStoredWithRefreshExpiry(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	email, password := "buyer-t5@example.com", "Passw0rd!"
	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
	testutil.AssertStatus(t, resp, http.StatusOK)

	resp = testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
	testutil.AssertStatusCode(t, resp.StatusCode, http.StatusOK)

	// Extract session ID from the access token to look up the session row.
	var body struct {
		Result struct {
			AccessToken string `json:"access_token"`
		} `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode signin body: %v", err)
	}
	_ = resp.Body.Close()

	parsed, _, err := new(jwt.Parser).ParseUnverified(body.Result.AccessToken, jwt.MapClaims{})
	if err != nil {
		t.Fatalf("parse access token: %v", err)
	}
	claims := parsed.Claims.(jwt.MapClaims)
	sessionID, _ := claims["jti"].(string)

	var expires int64
	err = queries.DB().SettingQueries.DB.QueryRowContext(t.Context(),
		`SELECT expires FROM session WHERE key = ?`, sessionID).Scan(&expires)
	if err != nil {
		t.Fatalf("lookup session row: %v", err)
	}

	// Session must outlive the access token's 15-minute window by a wide margin.
	minExpected := time.Now().Add(time.Hour).Unix()
	if expires < minExpected {
		t.Errorf("session expires at %d (in ~%d s), want at least 1 h out — was stored with access expiry instead of refresh expiry",
			expires, expires-time.Now().Unix())
	}
}

// TestCustomerRefreshBlockedAccount verifies that a blocked customer cannot
// get a new access token even when the refresh cookie is still valid.
func TestCustomerRefreshBlockedAccount(t *testing.T) {
	cleanup := testutil.SetupTestDB(t)
	defer cleanup()

	enableCabinet(t)
	app := cabinetApp()

	email, password := "buyer-t6@example.com", "Passw0rd!"
	resp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signup",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
	testutil.AssertStatus(t, resp, http.StatusOK)

	resp = testutil.DoRequest(t, app, http.MethodPost, "/api/customer/signin",
		fmt.Sprintf(`{"email":%q,"password":%q}`, email, password), "")
	testutil.AssertStatusCode(t, resp.StatusCode, http.StatusOK)

	// Grab the customer ID from the signup response isn't available here;
	// look it up from the DB instead.
	var customerID string
	err := queries.DB().SettingQueries.DB.QueryRowContext(t.Context(),
		`SELECT id FROM customer WHERE email = ?`, email).Scan(&customerID)
	if err != nil {
		t.Fatalf("lookup customer: %v", err)
	}

	// Extract the refresh cookie from sign-in.
	var refreshCookie string
	for _, c := range resp.Cookies() {
		if c.Name == middleware.CookieCustomerToken {
			refreshCookie = c.Name + "=" + c.Value
		}
	}
	_ = resp.Body.Close()
	if refreshCookie == "" {
		t.Fatal("sign-in did not set refresh cookie")
	}

	// Block the customer account.
	if err := queries.DB().SetCustomerActive(t.Context(), customerID, false); err != nil {
		t.Fatalf("block customer: %v", err)
	}

	// Refresh must be rejected now that the account is blocked.
	refreshResp := testutil.DoRequest(t, app, http.MethodPost, "/api/customer/refresh", "", refreshCookie)
	testutil.AssertStatus(t, refreshResp, http.StatusBadRequest, http.StatusUnauthorized)
}

// readResponse consumes a response and returns its status and body. Reading
// before asserting keeps the two orderings from mattering: testutil.AssertStatus
// closes the body.
func readResponse(t *testing.T, resp *http.Response) (int, string) {
	t.Helper()
	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, string(body)
}

// messageOf returns the `message` field of an HTTPResponse, for comparing the
// wording of two failures.
func messageOf(t *testing.T, body string) string {
	t.Helper()

	var payload struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal([]byte(body), &payload); err != nil {
		t.Fatalf("decode response %q: %v", body, err)
	}
	return payload.Message
}
