package oauth

import (
	"bytes"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// startDevice requests a device code for katalog-cli and returns the answer and the stored row.
func startDevice(t *testing.T, s *Server) (map[string]any, *DeviceAuthorization) {
	t.Helper()
	b := tokenBody(t, tokenPost(s, s.DeviceAuthorization, url.Values{"client_id": {"katalog-cli"},
		"scope": {"katalog git:write"}, "resource": {"https://www.katalog.test/api/"}}), 200)
	var d DeviceAuthorization
	if err := s.DB.First(&d, "device_code_hash = ?", hashSecret(b["device_code"].(string))).Error; err != nil {
		t.Fatal(err)
	}
	return b, &d
}

func setDevice(t *testing.T, s *Server, d *DeviceAuthorization, upd map[string]any) {
	t.Helper()
	if err := s.DB.Model(&DeviceAuthorization{}).Where("id = ?", d.ID).Updates(upd).Error; err != nil {
		t.Fatal(err)
	}
}

func pollDevice(s *Server, clientID, code string) map[string]any {
	w := tokenPost(s, s.Token, url.Values{"grant_type": {deviceCodeGrantType}, "client_id": {clientID}, "device_code": {code}})
	return map[string]any{"status": w.Code, "body": w.Body.String()}
}

func pollError(t *testing.T, s *Server, code string) string {
	t.Helper()
	w := tokenPost(s, s.Token, url.Values{"grant_type": {deviceCodeGrantType}, "client_id": {"katalog-cli"}, "device_code": {code}})
	return tokenBody(t, w, 400)["error"].(string)
}

func TestUserCodes(t *testing.T) {
	t.Parallel()
	re := regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{8}$`)
	for range 100 {
		if c := newUserCode(); !re.MatchString(c) {
			t.Fatalf("user code %q", c)
		}
	}
	for in, want := range map[string]string{"wdjb mjht": "WDJBMJHT", "WDJB-MJHT": "WDJBMJHT", "wdjbmjht": "WDJBMJHT",
		"WDJB-MJH0": "", "WDJB-MJHA": "", "WDJBMJHTB": "", "": ""} {
		got, ok := normalizeUserCode(in)
		if got != want || ok != (want != "") {
			t.Errorf("normalizeUserCode(%q) = %q, %v", in, got, ok)
		}
	}
	if f := formatUserCode("WDJBMJHT"); f != "WDJB-MJHT" {
		t.Errorf("format %q", f)
	}
}

func TestDeviceAuthorizationEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	w := tokenPost(s, s.DeviceAuthorization, url.Values{"client_id": {"katalog-cli"}, "scope": {"katalog git:write"}, "resource": {"https://www.katalog.test/api"}})
	b := tokenBody(t, w, 200)
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("headers %v", w.Header())
	}
	uc, _ := b["user_code"].(string)
	dc, _ := b["device_code"].(string)
	if !regexp.MustCompile(`^[BCDFGHJKLMNPQRSTVWXZ]{4}-[BCDFGHJKLMNPQRSTVWXZ]{4}$`).MatchString(uc) || !strings.HasPrefix(dc, prefixDevice) ||
		len(dc) < len(prefixDevice)+43 || b["verification_uri"] != "https://www.katalog.test/device" ||
		b["verification_uri_complete"] != "https://www.katalog.test/device?user_code="+uc || b["expires_in"] != float64(600) || b["interval"] != float64(5) {
		t.Fatalf("body %v", b)
	}
	// Token secrecy: only the hash is stored.
	var d DeviceAuthorization
	if err := s.DB.First(&d, "device_code_hash = ?", hashSecret(dc)).Error; err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(d.DeviceCodeHash, []byte(dc)) || len(d.DeviceCodeHash) != 32 {
		t.Fatal("device code stored in plain text")
	}
	if d.UserCode != strings.ReplaceAll(uc, "-", "") || d.Status != DevicePending || d.IntervalSeconds != 5 ||
		strings.Join(d.Scopes, " ") != "katalog git:write" || d.Resource == nil || *d.Resource != "https://www.katalog.test/api" ||
		d.UserID != nil || d.ExpiresAt.Sub(d.CreatedAt).Round(time.Second) != 600*time.Second {
		t.Fatalf("row %+v", d)
	}

	// Scope normalisation: unknown dropped, empty becomes katalog; resource optional.
	for scope, want := range map[string]string{"": "katalog", "bogus git:read": "git:read"} {
		b := tokenBody(t, tokenPost(s, s.DeviceAuthorization, url.Values{"client_id": {"katalog-cli"}, "scope": {scope}}), 200)
		var d DeviceAuthorization
		s.DB.First(&d, "device_code_hash = ?", hashSecret(b["device_code"].(string)))
		if strings.Join(d.Scopes, " ") != want || d.Resource != nil {
			t.Errorf("scope %q: %v %v", scope, d.Scopes, d.Resource)
		}
	}

	dyn := Client{ClientID: uuid.NewString(), Kind: KindDynamic, Name: "Katalog Security Update", RedirectURIs: []string{"http://127.0.0.1/cb"}}
	if err := s.DB.Create(&dyn).Error; err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		form   url.Values
		status int
		want   string
	}{
		"missing client_id": {url.Values{"scope": {"katalog"}}, 400, "invalid_request"},
		"unknown client":    {url.Values{"client_id": {"nope"}}, 401, "invalid_client"},
		"dynamic client":    {url.Values{"client_id": {dyn.ClientID}}, 400, "unauthorized_client"},
		"foreign resource":  {url.Values{"client_id": {"katalog-cli"}, "resource": {"https://other.example/api"}}, 400, "invalid_target"},
		"two resources":     {url.Values{"client_id": {"katalog-cli"}, "resource": {"https://www.katalog.test/api", "https://www.katalog.test/mcp"}}, 400, "invalid_target"},
	} {
		t.Run(name, func(t *testing.T) {
			if m := tokenBody(t, tokenPost(s, s.DeviceAuthorization, tc.form), tc.status); m["error"] != tc.want {
				t.Fatalf("body %v, want %s", m, tc.want)
			}
		})
	}
}

func TestDeviceUserCodeRetry(t *testing.T) {
	s := newTestServer(t)
	orig := newUserCode
	t.Cleanup(func() { newUserCode = orig })
	seq := []string{"WDJBMJHT", "WDJBMJHT", "WDJBMJHT", "BCDFGHJK"}
	newUserCode = func() string { c := seq[0]; seq = seq[1:]; return c }
	startDevice(t, s)
	if b, _ := startDevice(t, s); b["user_code"] != "BCDF-GHJK" {
		t.Fatalf("retry gave %v", b["user_code"])
	}
	newUserCode = func() string { return "WDJBMJHT" }
	if w := tokenPost(s, s.DeviceAuthorization, url.Values{"client_id": {"katalog-cli"}}); w.Code != 500 {
		t.Fatalf("after 5 collisions: %d %s", w.Code, w.Body)
	}
}

func TestDeviceCodeExchange(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	ago := func(d time.Duration) time.Time { return time.Now().Add(-d) }

	if got := pollError(t, s, "katalog_dc_nonsense"); got != "invalid_grant" {
		t.Errorf("unknown: %s", got)
	}
	if m := tokenBody(t, tokenPost(s, s.Token, url.Values{"grant_type": {deviceCodeGrantType}, "client_id": {"katalog-cli"}}), 400); m["error"] != "invalid_request" {
		t.Errorf("missing device_code: %v", m)
	}

	// Issued to another client.
	b, _ := startDevice(t, s)
	dyn := Client{ClientID: uuid.NewString(), Kind: KindDynamic, Name: "x", RedirectURIs: []string{"http://127.0.0.1/cb"}}
	s.DB.Create(&dyn)
	if m := pollDevice(s, dyn.ClientID, b["device_code"].(string)); m["status"] != 400 || !strings.Contains(m["body"].(string), "invalid_grant") {
		t.Errorf("other client: %v", m)
	}

	// Pending, then too fast (2 s, then 6 s against the raised 10 s interval), then the 60 s cap.
	b, d := startDevice(t, s)
	dc := b["device_code"].(string)
	if got := pollError(t, s, dc); got != "authorization_pending" {
		t.Errorf("first poll: %s", got)
	}
	setDevice(t, s, d, map[string]any{"last_polled_at": ago(5 * time.Second)})
	if got := pollError(t, s, dc); got != "authorization_pending" {
		t.Errorf("after 5 s: %s", got)
	}
	setDevice(t, s, d, map[string]any{"last_polled_at": ago(2 * time.Second)})
	if got := pollError(t, s, dc); got != "slow_down" {
		t.Errorf("after 2 s: %s", got)
	}
	setDevice(t, s, d, map[string]any{"last_polled_at": ago(6 * time.Second)})
	if got := pollError(t, s, dc); got != "slow_down" {
		t.Errorf("after 6 s: %s", got)
	}
	s.DB.First(d, "id = ?", d.ID)
	if d.IntervalSeconds != 15 || d.LastPolledAt == nil || time.Since(*d.LastPolledAt) > time.Minute {
		t.Errorf("interval %d, last polled %v", d.IntervalSeconds, d.LastPolledAt)
	}
	setDevice(t, s, d, map[string]any{"interval_seconds": 58, "last_polled_at": time.Now()})
	pollError(t, s, dc)
	s.DB.First(d, "id = ?", d.ID)
	if d.IntervalSeconds != 60 {
		t.Errorf("cap: %d", d.IntervalSeconds)
	}

	// Expired.
	setDevice(t, s, d, map[string]any{"expires_at": ago(time.Second), "last_polled_at": nil})
	if got := pollError(t, s, dc); got != "expired_token" {
		t.Errorf("expired: %s", got)
	}

	// Denied.
	b, d = startDevice(t, s)
	setDevice(t, s, d, map[string]any{"status": DeviceDenied, "user_id": bob.ID, "decided_at": time.Now()})
	if got := pollError(t, s, b["device_code"].(string)); got != "access_denied" {
		t.Errorf("denied: %s", got)
	}

	// Approved by a user disabled meanwhile.
	carol := createUser(t, s, "carol", func(u *identity.User) { u.Status = identity.StatusDisabled })
	b, d = startDevice(t, s)
	setDevice(t, s, d, map[string]any{"status": DeviceApproved, "user_id": carol.ID, "decided_at": time.Now()})
	if got := pollError(t, s, b["device_code"].(string)); got != "invalid_grant" {
		t.Errorf("disabled: %s", got)
	}

	// Approved: tokens for bob, row redeemed; a second redemption revokes them.
	b, d = startDevice(t, s)
	dc = b["device_code"].(string)
	setDevice(t, s, d, map[string]any{"status": DeviceApproved, "user_id": bob.ID, "decided_at": time.Now()})
	tok := tokenBody(t, tokenPost(s, s.Token, url.Values{"grant_type": {deviceCodeGrantType}, "client_id": {"katalog-cli"}, "device_code": {dc}}), 200)
	at, _ := tok["access_token"].(string)
	if !strings.HasPrefix(at, prefixAccess) || !strings.HasPrefix(tok["refresh_token"].(string), prefixRefresh) || tok["scope"] != "katalog git:write" {
		t.Fatalf("tokens %v", tok)
	}
	u, cred, err := s.Verify(t.Context(), at)
	if err != nil || u.ID != bob.ID || cred == nil {
		t.Fatalf("verify: %v %v", u, err)
	}
	s.DB.First(d, "id = ?", d.ID)
	var g Grant
	if d.Status != DeviceRedeemed || d.GrantID == nil || s.DB.First(&g, "id = ?", *d.GrantID).Error != nil ||
		g.UserID != bob.ID || g.Resource == nil || *g.Resource != "https://www.katalog.test/api" {
		t.Fatalf("row %+v grant %+v", d, g)
	}
	var appName string
	s.DB.Raw("SELECT c.name FROM oauth_grants g JOIN oauth_clients c ON c.id = g.client_id WHERE g.user_id = ?", bob.ID).Scan(&appName)
	if appName != "Katalog CLI" {
		t.Errorf("application %q", appName)
	}
	setDevice(t, s, d, map[string]any{"last_polled_at": ago(time.Minute)})
	if got := pollError(t, s, dc); got != "invalid_grant" {
		t.Errorf("redeemed twice: %s", got)
	}
	if _, _, err := s.Verify(t.Context(), at); err == nil {
		t.Error("first redemption's access token still works")
	}
}

func TestDeviceConcurrentPolls(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	bob := createUser(t, s, "bob")
	b, d := startDevice(t, s)
	setDevice(t, s, d, map[string]any{"status": DeviceApproved, "user_id": bob.ID, "decided_at": time.Now()})
	var wg sync.WaitGroup
	codes := make([]int, 8)
	for i := range codes {
		wg.Go(func() {
			codes[i] = tokenPost(s, s.Token, url.Values{"grant_type": {deviceCodeGrantType}, "client_id": {"katalog-cli"}, "device_code": {b["device_code"].(string)}}).Code
		})
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		}
	}
	var n int64
	s.DB.Model(&Grant{}).Where("user_id = ?", bob.ID).Count(&n)
	if ok != 1 || n != 1 {
		t.Fatalf("codes %v, grants %d", codes, n)
	}
}

func TestDeviceSweep(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, old := startDevice(t, s)
	_, recent := startDevice(t, s)
	setDevice(t, s, old, map[string]any{"expires_at": time.Now().Add(-61 * time.Minute)})
	setDevice(t, s, recent, map[string]any{"expires_at": time.Now().Add(-59 * time.Minute)})
	startDevice(t, s)
	var ids []uuid.UUID
	s.DB.Model(&DeviceAuthorization{}).Pluck("id", &ids)
	if len(ids) != 2 || ids[0] == old.ID || ids[1] == old.ID {
		t.Fatalf("after sweep: %v (old %v)", ids, old.ID)
	}
}

func TestDeviceRoutes(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	h := routesHandler(s, createUser(t, s, "bob"))
	w := routesDo(h, "POST", "/oauth/device_authorization", "", form, "client_id=katalog-cli&scope=katalog+git%3Awrite")
	if w.Code != 200 || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("POST: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w = routesDo(h, "OPTIONS", "/oauth/device_authorization", "", "", ""); w.Code != 204 {
		t.Fatalf("OPTIONS: %d", w.Code)
	}
}
