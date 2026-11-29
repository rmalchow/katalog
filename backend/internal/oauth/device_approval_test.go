package oauth

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

func approvalMux(s *Server, u *identity.User) http.Handler {
	inner := http.NewServeMux()
	MountAPI(inner, s)
	return asUser(u)(s.Authenticate(inner, inner))
}

func TestDeviceApproval(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	h := approvalMux(s, bob)
	dev := func(code, action string) string {
		return "/api/v1/auth/device/" + code + action
	}

	// Lookup ignores format; the answer carries the consent page's wording; successes do not count.
	_, d := startDevice(t, s)
	for range 12 {
		w := bearerDo(h, "GET", dev("%20"+strings.ToLower(formatUserCode(d.UserCode)), ""), "", "")
		bearerWant(t, w, 200, "")
		m := bearerJSON(t, w)
		sc := m["scopes"].([]any)
		cl := m["client"].(map[string]any)
		if m["userCode"] != formatUserCode(d.UserCode) || cl["name"] != "Katalog CLI" || cl["kind"] != "builtin" || cl["clientId"] != "katalog-cli" ||
			m["status"] != "pending" || m["resource"] != "https://www.katalog.test/api" || m["resourceName"] != "Katalog API" ||
			len(sc) != 2 || sc[1].(map[string]any)["description"] != scopeDescription(ScopeGitWrite) ||
			m["requestedAt"] == nil || m["expiresAt"] == nil {
			t.Fatalf("body %v", m)
		}
	}

	// Approve binds the user; polling then yields tokens; a second decision conflicts.
	if pollError(t, s, "") == "" { // sanity: helper works with a bogus code
		t.Fatal("pollError")
	}
	b, d2 := startDevice(t, s)
	code := formatUserCode(d2.UserCode)
	if e := pollError(t, s, b["device_code"].(string)); e != "authorization_pending" {
		t.Fatalf("before approve: %s", e)
	}
	bearerWant(t, bearerDo(h, "POST", dev(code, "/approve"), "", ""), 204, "")
	var row DeviceAuthorization
	s.DB.First(&row, "id = ?", d2.ID)
	if row.Status != DeviceApproved || row.UserID == nil || *row.UserID != bob.ID || row.DecidedAt == nil {
		t.Fatalf("row %+v", row)
	}
	setDevice(t, s, d2, map[string]any{"last_polled_at": time.Now().Add(-time.Minute)})
	if p := pollDevice(s, "katalog-cli", b["device_code"].(string)); p["status"] != 200 {
		t.Fatalf("poll after approve: %v", p)
	}
	bearerWant(t, bearerDo(h, "POST", dev(code, "/deny"), "", ""), 409, "already_decided")

	// Deny then poll.
	b3, d3 := startDevice(t, s)
	bearerWant(t, bearerDo(h, "POST", dev(formatUserCode(d3.UserCode), "/deny"), "", ""), 204, "")
	if e := pollError(t, s, b3["device_code"].(string)); e != "access_denied" {
		t.Fatalf("after deny: %s", e)
	}
	bearerWant(t, bearerDo(h, "POST", dev(formatUserCode(d3.UserCode), "/approve"), "", ""), 409, "already_decided")
	if w := bearerDo(h, "GET", dev(formatUserCode(d3.UserCode), ""), "", ""); bearerJSON(t, w)["status"] != "denied" {
		t.Fatal("GET after deny should show status denied")
	}

	// Expired.
	_, d4 := startDevice(t, s)
	setDevice(t, s, d4, map[string]any{"expires_at": time.Now().Add(-time.Second)})
	bearerWant(t, bearerDo(h, "GET", dev(d4.UserCode, ""), "", ""), 410, "expired_user_code")
	bearerWant(t, bearerDo(h, "POST", dev(d4.UserCode, "/approve"), "", ""), 410, "expired_user_code")
}

func TestDeviceLookupLimit(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob, eve := createUser(t, s, "bob"), createUser(t, s, "eve")
	h := approvalMux(s, eve)
	_, d := startDevice(t, s)
	for i := range 10 {
		code := "BBBB-BBBB"
		if i == 9 {
			code = "nope" // malformed counts too
		}
		bearerWant(t, bearerDo(h, "GET", "/api/v1/auth/device/"+code, "", ""), 404, "invalid_user_code")
	}
	// Even a correct code is refused now, for GET and decisions; another user is unaffected.
	bearerWant(t, bearerDo(h, "GET", "/api/v1/auth/device/"+d.UserCode, "", ""), 429, "too_many_attempts")
	bearerWant(t, bearerDo(h, "POST", "/api/v1/auth/device/"+d.UserCode+"/approve", "", ""), 429, "too_many_attempts")
	bearerWant(t, bearerDo(approvalMux(s, bob), "GET", "/api/v1/auth/device/"+d.UserCode, "", ""), 200, "")

	// The window passes.
	deviceLookups.mu.Lock()
	for i := range deviceLookups.fails[eve.ID] {
		deviceLookups.fails[eve.ID][i] = time.Now().Add(-lookupFailWindow - time.Second)
	}
	deviceLookups.mu.Unlock()
	bearerWant(t, bearerDo(h, "GET", "/api/v1/auth/device/"+d.UserCode, "", ""), 200, "")
}

func TestTokenCannotApproveDevices(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	u := createUser(t, s, "bob")
	_, access, _ := bearerGrant(t, s, u, nil, ScopeKatalog)
	_, d := startDevice(t, s)
	h := approvalMux(s, nil)
	for _, rq := range [][2]string{{"POST", "/approve"}, {"POST", "/deny"}, {"GET", ""}} {
		bearerWant(t, bearerDo(h, rq[0], "/api/v1/auth/device/"+formatUserCode(d.UserCode)+rq[1], "Bearer "+access, ""), 403, "session_required")
	}
	var row DeviceAuthorization
	s.DB.First(&row, "id = ?", d.ID)
	if row.Status != DevicePending {
		t.Fatal("bearer request decided the device")
	}
}
