package oauth

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// metadataServer serves handler at /client.json and points s.MetadataClient at it. It returns the
// client_id URL and a hit counter.
func metadataServer(t *testing.T, s *Server, doc func(url string) (status int, body string)) (string, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	var self string
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		status, body := doc(self)
		if status == http.StatusFound {
			w.Header().Set("Location", "/elsewhere.json")
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	s.MetadataClient = ts.Client()
	self = ts.URL + "/client.json"
	return self, &hits
}

func doc(clientID, extra string) string {
	return `{"client_id":"` + clientID + `","client_name":"Test App","redirect_uris":["http://127.0.0.1/cb"]` + extra + `}`
}

func TestMetadataClientValid(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	url, hits := metadataServer(t, s, func(u string) (int, string) { return 200, doc(u, `,"token_endpoint_auth_method":"none"`) })

	c, err := s.resolveClient(t.Context(), url)
	if err != nil {
		t.Fatal(err)
	}
	if c.Kind != KindMetadataDocument || c.Name != "Test App" || c.ClientID != url || c.MetadataFetchedAt == nil {
		t.Fatalf("client %+v", c)
	}
	if _, err := s.resolveClient(t.Context(), url); err != nil || hits.Load() != 1 {
		t.Fatalf("cached: err %v, hits %d", err, hits.Load())
	}
	if err := s.DB.Exec(`UPDATE oauth_clients SET metadata_fetched_at = ? WHERE client_id = ?`, time.Now().Add(-25*time.Hour), url).Error; err != nil {
		t.Fatal(err)
	}
	c2, err := s.resolveClient(t.Context(), url)
	if err != nil || hits.Load() != 2 || c2.ID != c.ID {
		t.Fatalf("refetch: err %v, hits %d, id %v vs %v", err, hits.Load(), c2.ID, c.ID)
	}
}

func TestMetadataClientRejects(t *testing.T) {
	t.Parallel()
	cases := map[string]func(u string) (int, string){
		"mismatched client_id": func(string) (int, string) { return 200, doc("https://other.example/c.json", "") },
		"too large":            func(u string) (int, string) { return 200, doc(u, `,"x":"`+strings.Repeat("a", 10<<10)+`"`) },
		"redirect":             func(u string) (int, string) { return http.StatusFound, "" },
		"not found":            func(u string) (int, string) { return 404, doc(u, "") },
		"bad redirect URI": func(u string) (int, string) {
			return 200, `{"client_id":"` + u + `","redirect_uris":["http://evil.example/cb"]}`
		},
		"client secret": func(u string) (int, string) {
			return 200, doc(u, `,"token_endpoint_auth_method":"client_secret_basic"`)
		},
	}
	for name, h := range cases {
		t.Run(name, func(t *testing.T) {
			s := newTestServer(t)
			url, _ := metadataServer(t, s, h)
			_, err := s.resolveClient(t.Context(), url)
			var me *metadataError
			if !errors.As(err, &me) || me.URL != url {
				t.Fatalf("err = %v, want *metadataError", err)
			}
			if _, err := s.lookupClient(t.Context(), url); !errors.Is(err, errUnknownClient) {
				t.Fatalf("row stored despite failure: %v", err)
			}
		})
	}
}

func TestMetadataClientStaleNotUsed(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	var fail atomic.Bool
	url, _ := metadataServer(t, s, func(u string) (int, string) {
		if fail.Load() {
			return 500, ""
		}
		return 200, doc(u, "")
	})
	if _, err := s.resolveClient(t.Context(), url); err != nil {
		t.Fatal(err)
	}
	s.DB.Exec(`UPDATE oauth_clients SET metadata_fetched_at = ? WHERE client_id = ?`, time.Now().Add(-25*time.Hour), url)
	fail.Store(true)
	if _, err := s.resolveClient(t.Context(), url); err == nil {
		t.Fatal("stale row used after failed refetch")
	}
}

func TestMetadataURLShapeCheckedBeforeFetch(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	_, hits := metadataServer(t, s, func(u string) (int, string) { return 200, doc(u, "") })
	for _, u := range []string{"https://client.example", "https://client.example/", "https://client.example/c.json#x",
		"https://user@client.example/c.json", "https://client.example/a/../c.json"} {
		var me *metadataError
		if _, err := s.resolveClient(t.Context(), u); !errors.As(err, &me) {
			t.Errorf("%s: err = %v", u, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("fetched %d times", hits.Load())
	}
}

func TestGuardedClientRefusesLoopback(t *testing.T) {
	t.Parallel()
	ts := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer ts.Close()
	resp, err := guardedClient().Get(ts.URL + "/x") // https://127.0.0.1:<port>/x
	if err == nil {
		resp.Body.Close()
		t.Fatal("guarded client connected to loopback")
	}
	if !strings.Contains(err.Error(), "non-public") {
		t.Fatalf("err = %v", err)
	}
}
