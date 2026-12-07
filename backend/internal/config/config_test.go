package config

import (
	"log/slog"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// env sets KATALOG_DATABASE_URL plus the given key/value pairs; unset vars are blanked.
func env(t *testing.T, kv ...string) {
	t.Helper()
	for _, k := range []string{"KATALOG_DATABASE_URL", "KATALOG_PROFILE", "KATALOG_MIGRATE", "KATALOG_SELF_SIGNUP",
		"KATALOG_PASSWORD_AUTH", "KATALOG_LOG_LEVEL", "KATALOG_LOG_FORMAT", "KATALOG_IMPRINT_URL",
		"KATALOG_PRIVACY_URL", "KATALOG_INSTANCE_NAME", "KATALOG_LISTEN_ADDR", "KATALOG_SHUTDOWN_GRACE",
		"KATALOG_PROFILE_VISIBILITY", "KATALOG_PUBLIC_URL", "KATALOG_SESSION_TTL", "KATALOG_BOOTSTRAP_ADMINS",
		"KATALOG_SMTP_HOST", "KATALOG_SMTP_PORT", "KATALOG_SMTP_TLS", "KATALOG_SMTP_USERNAME", "KATALOG_SMTP_PASSWORD",
		"KATALOG_SMTP_FROM", "KATALOG_OIDC_PROVIDERS", "KATALOG_OIDC_DEX_ISSUER", "KATALOG_OIDC_DEX_CLIENT_ID",
		"KATALOG_OIDC_DEX_CLIENT_SECRET", "KATALOG_OIDC_DEX_NAME", "KATALOG_OIDC_DEX_PROVISIONING",
		"KATALOG_OIDC_GOOGLE_ISSUER", "KATALOG_OIDC_GOOGLE_CLIENT_ID", "KATALOG_OIDC_GOOGLE_CLIENT_SECRET",
		"KATALOG_GIT_INTERNAL_URL", "KATALOG_INTERNAL_SECRET", "KATALOG_API_INTERNAL_URL", "KATALOG_GIT_REPO_ROOT", "KATALOG_GIT_MAX_PUSH_MB",
		"KATALOG_EMBEDDINGS_URL", "KATALOG_EMBEDDINGS_MODEL", "KATALOG_EMBEDDINGS_API_KEY", "KATALOG_EMBEDDINGS_QUERY_PREFIX",
		"KATALOG_EMBEDDINGS_DOCUMENT_PREFIX", "KATALOG_QDRANT_URL", "KATALOG_QDRANT_API_KEY", "KATALOG_CLI_INSTALL", "KATALOG_COOKIE_DOMAIN", "KATALOG_EXTRA_ORIGINS", "KATALOG_DOWNLOADS_DIR"} {
		t.Setenv(k, "")
	}
	t.Setenv("KATALOG_DOWNLOADS_DIR", t.TempDir())
	for i := 0; i < len(kv); i += 2 {
		t.Setenv(kv[i], kv[i+1])
	}
}

func wantErr(t *testing.T, err error, names ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("want error naming %v, got nil", names)
	}
	for _, n := range names {
		if !strings.Contains(err.Error(), n) {
			t.Errorf("error %q does not name %s", err, n)
		}
	}
}

func TestMissingDatabaseURL(t *testing.T) {
	env(t)
	_, err := LoadAPI()
	wantErr(t, err, "KATALOG_DATABASE_URL")
}

func TestSeveralProblems(t *testing.T) {
	env(t, "KATALOG_PROFILE", "sass", "KATALOG_MIGRATE", "maybe")
	_, err := LoadAPI()
	wantErr(t, err, "KATALOG_DATABASE_URL", "KATALOG_PROFILE", "KATALOG_MIGRATE")
}

func TestDefaults(t *testing.T) {
	env(t, "KATALOG_DATABASE_URL", "postgres://x")
	c, err := LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8080" || c.ShutdownGrace != 5*time.Second || c.LogFormat != "json" || c.LogLevel != slog.LevelInfo ||
		!c.Migrate || c.Profile != ProfileSelfhosted || c.Instance != (InstanceSeed{Name: "Katalog", PasswordAuth: true, ProfileVisibility: "signed_in"}) {
		t.Errorf("unexpected defaults: %+v", c)
	}
	env(t, "KATALOG_PUBLIC_URL", "https://x.test", "KATALOG_API_INTERNAL_URL", "http://api:8080")
	m, err := LoadMCP()
	if err != nil || m.ListenAddr != ":8081" {
		t.Errorf("mcp: %+v %v", m, err)
	}
}

func TestSelfSignup(t *testing.T) {
	cases := []struct {
		name string
		kv   []string
		want bool
	}{
		{"saas default", []string{"KATALOG_PROFILE", "saas"}, true},
		{"selfhosted explicit", []string{"KATALOG_PROFILE", "selfhosted", "KATALOG_SELF_SIGNUP", "true"}, true},
		{"saas password off", []string{"KATALOG_PROFILE", "saas", "KATALOG_PASSWORD_AUTH", "false"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			env(t, append([]string{"KATALOG_DATABASE_URL", "postgres://x"}, tc.kv...)...)
			c, err := LoadAPI()
			if err != nil {
				t.Fatal(err)
			}
			if c.Instance.SelfSignup != tc.want {
				t.Errorf("SelfSignup = %v, want %v", c.Instance.SelfSignup, tc.want)
			}
		})
	}
}

func TestSelfSignupConflict(t *testing.T) {
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_SELF_SIGNUP", "true", "KATALOG_PASSWORD_AUTH", "false")
	_, err := LoadAPI()
	wantErr(t, err, "KATALOG_SELF_SIGNUP")
}

func TestBadLogLevelAndImprint(t *testing.T) {
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_LOG_LEVEL", "loud", "KATALOG_IMPRINT_URL", "/imprint")
	_, err := LoadAPI()
	wantErr(t, err, "KATALOG_LOG_LEVEL", "KATALOG_IMPRINT_URL")
}

func load(t *testing.T, kv ...string) (API, error) {
	env(t, append([]string{"KATALOG_DATABASE_URL", "postgres://x"}, kv...)...)
	return LoadAPI()
}

func TestIdentityDefaults(t *testing.T) {
	c, err := load(t)
	if err != nil {
		t.Fatal(err)
	}
	if c.PublicURL != "http://localhost:8080" || c.SessionTTL != 720*time.Hour || c.SMTP.Host != "" || len(c.OIDC) != 0 ||
		c.SMTP.Port != 587 || c.SMTP.TLS != "starttls" || c.SMTP.From != "noreply@localhost" || c.Instance.ProfileVisibility != "signed_in" {
		t.Errorf("unexpected defaults: %+v", c)
	}
	c, _ = load(t, "KATALOG_PROFILE", "saas", "KATALOG_PUBLIC_URL", "https://www.example.org/")
	if c.Instance.ProfileVisibility != "public" || c.PublicURL != "https://www.example.org" || c.SMTP.From != "noreply@www.example.org" {
		t.Errorf("saas: %+v", c)
	}
}

func TestProfileVisibility(t *testing.T) {
	c, err := load(t, "KATALOG_PROFILE", "saas", "KATALOG_PROFILE_VISIBILITY", "private")
	if err != nil || c.Instance.ProfileVisibility != "private" {
		t.Errorf("override: %v %+v", err, c.Instance)
	}
	_, err = load(t, "KATALOG_PROFILE_VISIBILITY", "friends")
	wantErr(t, err, "KATALOG_PROFILE_VISIBILITY")
}

func TestOIDC(t *testing.T) {
	c, err := load(t, "KATALOG_OIDC_PROVIDERS", "dex, google",
		"KATALOG_OIDC_DEX_ISSUER", "https://dex.example", "KATALOG_OIDC_DEX_CLIENT_ID", "k", "KATALOG_OIDC_DEX_CLIENT_SECRET", "s",
		"KATALOG_OIDC_DEX_NAME", "Dex (dev)", "KATALOG_OIDC_DEX_PROVISIONING", "on",
		"KATALOG_OIDC_GOOGLE_ISSUER", "https://accounts.google.com", "KATALOG_OIDC_GOOGLE_CLIENT_ID", "g", "KATALOG_OIDC_GOOGLE_CLIENT_SECRET", "t")
	if err != nil {
		t.Fatal(err)
	}
	want := []OIDCProvider{
		{"dex", "Dex (dev)", "https://dex.example", "k", "s", "on"},
		{"google", "google", "https://accounts.google.com", "g", "t", "approval"},
	}
	if len(c.OIDC) != 2 || c.OIDC[0] != want[0] || c.OIDC[1] != want[1] {
		t.Errorf("got %+v", c.OIDC)
	}
}

func TestOIDCErrors(t *testing.T) {
	dex := []string{"KATALOG_OIDC_PROVIDERS", "dex", "KATALOG_OIDC_DEX_ISSUER", "https://d", "KATALOG_OIDC_DEX_CLIENT_ID", "k"}
	_, err := load(t, dex...)
	wantErr(t, err, "KATALOG_OIDC_DEX_CLIENT_SECRET")
	_, err = load(t, "KATALOG_OIDC_PROVIDERS", "Bad-ID")
	wantErr(t, err, "Bad-ID")
	_, err = load(t, "KATALOG_OIDC_PROVIDERS", "dex,dex")
	wantErr(t, err, "duplicate")
	_, err = load(t, append(dex, "KATALOG_OIDC_DEX_CLIENT_SECRET", "s", "KATALOG_OIDC_DEX_PROVISIONING", "maybe")...)
	wantErr(t, err, "KATALOG_OIDC_DEX_PROVISIONING")
}

func TestSMTP(t *testing.T) {
	_, err := load(t, "KATALOG_SMTP_HOST", "h", "KATALOG_SMTP_USERNAME", "u", "KATALOG_SMTP_PASSWORD", "p", "KATALOG_SMTP_TLS", "none")
	wantErr(t, err, "KATALOG_SMTP_TLS")
	_, err = load(t, "KATALOG_SMTP_USERNAME", "u")
	wantErr(t, err, "KATALOG_SMTP_PASSWORD")
	_, err = load(t, "KATALOG_SMTP_PORT", "70000")
	wantErr(t, err, "KATALOG_SMTP_PORT")
}

func TestBootstrapAdmins(t *testing.T) {
	c, err := load(t, "KATALOG_BOOTSTRAP_ADMINS", " Admin@Example.com, ,b@x.org")
	if err != nil || len(c.BootstrapAdmins) != 2 || c.BootstrapAdmins[0] != "admin@example.com" || c.BootstrapAdmins[1] != "b@x.org" {
		t.Errorf("got %v %v", c.BootstrapAdmins, err)
	}
	_, err = load(t, "KATALOG_BOOTSTRAP_ADMINS", "not-an-address")
	wantErr(t, err, "KATALOG_BOOTSTRAP_ADMINS")
}

func TestSessionTTL(t *testing.T) {
	_, err := load(t, "KATALOG_SESSION_TTL", "0s")
	wantErr(t, err, "KATALOG_SESSION_TTL")
}

func TestOAuthTTL(t *testing.T) {
	c, err := load(t)
	if err != nil || c.OAuthAccessTokenTTL != time.Hour || c.OAuthRefreshTokenTTL != 720*time.Hour {
		t.Errorf("defaults: %v %v %v", c.OAuthAccessTokenTTL, c.OAuthRefreshTokenTTL, err)
	}
	c, err = load(t, "KATALOG_OAUTH_ACCESS_TOKEN_TTL", "5m", "KATALOG_OAUTH_REFRESH_TOKEN_TTL", "48h")
	if err != nil || c.OAuthAccessTokenTTL != 5*time.Minute || c.OAuthRefreshTokenTTL != 48*time.Hour {
		t.Errorf("explicit: %v %v %v", c.OAuthAccessTokenTTL, c.OAuthRefreshTokenTTL, err)
	}
	for _, v := range []string{"30s", "48h"} {
		_, err = load(t, "KATALOG_OAUTH_ACCESS_TOKEN_TTL", v)
		wantErr(t, err, "KATALOG_OAUTH_ACCESS_TOKEN_TTL")
	}
	_, err = load(t, "KATALOG_OAUTH_REFRESH_TOKEN_TTL", "30m")
	wantErr(t, err, "KATALOG_OAUTH_REFRESH_TOKEN_TTL")
}

const sec = "0123456789abcdef0123456789abcdef" // 32 characters

func loadGit(t *testing.T, kv ...string) (Git, error) {
	env(t, kv...)
	return LoadGit()
}

func TestLoadGit(t *testing.T) {
	c, err := loadGit(t, "KATALOG_API_INTERNAL_URL", "http://api:8080/", "KATALOG_INTERNAL_SECRET", sec)
	if err != nil || c.ListenAddr != ":8082" || c.RepoRoot != "/var/lib/katalog/git" ||
		c.APIInternalURL != "http://api:8080" || c.InternalSecret != sec || c.MaxPushBytes != 100<<20 {
		t.Errorf("defaults: %+v %v", c, err)
	}
	_, err = loadGit(t)
	wantErr(t, err, "KATALOG_API_INTERNAL_URL", "KATALOG_INTERNAL_SECRET")
	_, err = loadGit(t, "KATALOG_API_INTERNAL_URL", "http://api:8080", "KATALOG_INTERNAL_SECRET", sec[:31])
	wantErr(t, err, "KATALOG_INTERNAL_SECRET")
	good := []string{"KATALOG_API_INTERNAL_URL", "http://api:8080", "KATALOG_INTERNAL_SECRET", sec}
	_, err = loadGit(t, append(good, "KATALOG_GIT_REPO_ROOT", "repos")...)
	wantErr(t, err, "KATALOG_GIT_REPO_ROOT")
	_, err = loadGit(t, append(good, "KATALOG_GIT_MAX_PUSH_MB", "0")...)
	wantErr(t, err, "KATALOG_GIT_MAX_PUSH_MB")
}

func TestLoadMCP(t *testing.T) {
	good := []string{"KATALOG_PUBLIC_URL", "https://www.example.org/", "KATALOG_API_INTERNAL_URL", "http://api:8080/"}
	env(t, good...)
	c, err := LoadMCP()
	if err != nil || c.PublicURL != "https://www.example.org" || c.APIInternalURL != "http://api:8080" {
		t.Errorf("both: %+v %v", c, err)
	}
	for i := 0; i < 4; i += 2 {
		env(t, append(append([]string{}, good[:i]...), good[i+2:]...)...)
		_, err = LoadMCP()
		wantErr(t, err, good[i])
	}
	env(t, "KATALOG_PUBLIC_URL", "ftp://x", "KATALOG_API_INTERNAL_URL", "http://api:8080")
	_, err = LoadMCP()
	wantErr(t, err, "KATALOG_PUBLIC_URL")
}

func TestGitInternalPair(t *testing.T) {
	_, err := load(t, "KATALOG_GIT_INTERNAL_URL", "http://git:8082")
	wantErr(t, err, "KATALOG_GIT_INTERNAL_URL", "KATALOG_INTERNAL_SECRET")
	_, err = load(t, "KATALOG_INTERNAL_SECRET", sec)
	wantErr(t, err, "must be set together")
	c, err := load(t, "KATALOG_GIT_INTERNAL_URL", "http://git:8082/", "KATALOG_INTERNAL_SECRET", sec)
	if err != nil || c.GitInternalURL != "http://git:8082" || c.InternalSecret != sec {
		t.Errorf("both: %+v %v", c, err)
	}
	c, err = load(t)
	if err != nil || c.GitInternalURL != "" || c.InternalSecret != "" {
		t.Errorf("neither: %+v %v", c, err)
	}
}

func TestSearch(t *testing.T) {
	c, err := load(t)
	if err != nil || c.Search.Enabled() || c.Search != (Search{}) {
		t.Errorf("nothing set: %+v %v", c.Search, err)
	}
	c, err = load(t,
		"KATALOG_EMBEDDINGS_URL", "http://ollama:11434/v1/", "KATALOG_EMBEDDINGS_MODEL", "nomic-embed-text",
		"KATALOG_EMBEDDINGS_API_KEY", "k1", "KATALOG_EMBEDDINGS_QUERY_PREFIX", "search_query: ",
		"KATALOG_EMBEDDINGS_DOCUMENT_PREFIX", "search_document: ",
		"KATALOG_QDRANT_URL", "http://qdrant:6333/", "KATALOG_QDRANT_API_KEY", "k2")
	want := Search{"http://ollama:11434/v1", "nomic-embed-text", "k1", "search_query: ", "search_document: ", "http://qdrant:6333", "k2"}
	if err != nil || c.Search != want || !c.Search.Enabled() {
		t.Errorf("all set: %+v %v", c.Search, err)
	}
}

func TestSearchErrors(t *testing.T) {
	_, err := load(t, "KATALOG_EMBEDDINGS_URL", "http://e/v1", "KATALOG_QDRANT_URL", "http://q")
	wantErr(t, err, "KATALOG_EMBEDDINGS_MODEL")
	_, err = load(t, "KATALOG_EMBEDDINGS_URL", "http://e/v1", "KATALOG_EMBEDDINGS_MODEL", "m")
	wantErr(t, err, "KATALOG_QDRANT_URL")
	_, err = load(t, "KATALOG_QDRANT_URL", "http://q")
	wantErr(t, err, "KATALOG_QDRANT_URL", "KATALOG_EMBEDDINGS_URL")
	_, err = load(t, "KATALOG_EMBEDDINGS_URL", "ftp://e", "KATALOG_EMBEDDINGS_MODEL", "m", "KATALOG_QDRANT_URL", "http://q")
	wantErr(t, err, "KATALOG_EMBEDDINGS_URL")
}

func TestCLIInstall(t *testing.T) {
	env(t, "KATALOG_DATABASE_URL", "postgres://x")
	c, err := LoadAPI()
	if err != nil || c.CLIInstall != "curl -fsSL http://localhost:8080/install.sh | sh" {
		t.Fatalf("default: %q, %v", c.CLIInstall, err)
	}
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_CLI_INSTALL", "brew install katalog")
	if c, err = LoadAPI(); err != nil || c.CLIInstall != "brew install katalog" {
		t.Fatalf("custom: %q, %v", c.CLIInstall, err)
	}
	for _, v := range []string{"a\nb", "a\rb", strings.Repeat("x", 501)} {
		env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_CLI_INSTALL", v)
		_, err = LoadAPI()
		wantErr(t, err, "KATALOG_CLI_INSTALL")
	}
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_CLI_INSTALL", strings.Repeat("x", 500))
	if _, err = LoadAPI(); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadsDir(t *testing.T) {
	dir := t.TempDir()
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_PUBLIC_URL", "https://www.katalog.acmealias.org/", "KATALOG_DOWNLOADS_DIR", dir)
	c, err := LoadAPI()
	if err != nil || c.DownloadsDir != dir || c.CLIInstall != "curl -fsSL https://www.katalog.acmealias.org/install.sh | sh" {
		t.Fatalf("derived: %q %q, %v", c.DownloadsDir, c.CLIInstall, err)
	}
	env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_DOWNLOADS_DIR", dir, "KATALOG_CLI_INSTALL", "brew install katalog")
	if c, err = LoadAPI(); err != nil || c.CLIInstall != "brew install katalog" {
		t.Fatalf("explicit: %q, %v", c.CLIInstall, err)
	}
	file := dir + "/file"
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"", dir + "/missing", file} {
		env(t, "KATALOG_DATABASE_URL", "postgres://x", "KATALOG_DOWNLOADS_DIR", bad)
		_, err = LoadAPI()
		wantErr(t, err, "KATALOG_DOWNLOADS_DIR")
	}
}

func TestCookieDomain(t *testing.T) {
	base := []string{"KATALOG_DATABASE_URL", "postgres://x", "KATALOG_PUBLIC_URL", "https://www.katalog.acmealias.org"}
	ok := []struct{ domain, want string }{
		{"", ""},
		{"katalog.acmealias.org", "katalog.acmealias.org"},
		{".Katalog.acmealias.org", "katalog.acmealias.org"},
		{"www.katalog.acmealias.org", "www.katalog.acmealias.org"},
	}
	for _, c := range ok {
		env(t, append(base, "KATALOG_COOKIE_DOMAIN", c.domain)...)
		got, err := LoadAPI()
		if err != nil || got.CookieDomain != c.want {
			t.Errorf("%q: got %q err %v", c.domain, got.CookieDomain, err)
		}
	}
	for _, d := range []string{"example.org", "localhost", "org", "https://x.org", "x.org:443"} {
		env(t, append(base, "KATALOG_COOKIE_DOMAIN", d)...)
		_, err := LoadAPI()
		wantErr(t, err, "KATALOG_COOKIE_DOMAIN")
	}
}

func TestExtraOrigins(t *testing.T) {
	base := []string{"KATALOG_DATABASE_URL", "postgres://x", "KATALOG_PUBLIC_URL", "https://www.katalog.acmealias.org"}
	env(t, append(base, "KATALOG_EXTRA_ORIGINS", " https://WWW.katalog.localhost/ , https://admin.katalog.localhost,http://127.0.0.1:8280")...)
	c, err := LoadAPI()
	want := []string{"https://www.katalog.localhost", "https://admin.katalog.localhost", "http://127.0.0.1:8280"}
	if err != nil || !slices.Equal(c.ExtraOrigins, want) {
		t.Fatalf("got %v, %v", c.ExtraOrigins, err)
	}
	if c.PublicURL != "https://www.katalog.acmealias.org" {
		t.Fatalf("public URL changed to %q", c.PublicURL)
	}
	for _, bad := range []string{"www.katalog.localhost", "https://x.localhost/path", "https://x.localhost?a=1", "ftp://x.localhost", "https://u@x.localhost"} {
		env(t, append(base, "KATALOG_EXTRA_ORIGINS", bad)...)
		_, err := LoadAPI()
		wantErr(t, err, "KATALOG_EXTRA_ORIGINS")
	}
}

var relayVars = []string{"KATALOG_PUBLIC_URL", "KATALOG_API_INTERNAL_URL", "KATALOG_GIT_INTERNAL_URL",
	"KATALOG_MCP_INTERNAL_URL", "KATALOG_EXTRA_ORIGINS", "KATALOG_RELAY_EGRESS", "KATALOG_LISTEN_ADDR"}

func relayLoad(t *testing.T, kv ...string) (Relay, error) {
	t.Helper()
	for _, k := range relayVars {
		t.Setenv(k, "")
	}
	for i := 0; i < len(kv); i += 2 {
		t.Setenv(kv[i], kv[i+1])
	}
	return LoadRelay()
}

var relayOK = []string{"KATALOG_PUBLIC_URL", "https://www.katalog.test/", "KATALOG_API_INTERNAL_URL", "http://api:8080",
	"KATALOG_GIT_INTERNAL_URL", "http://git:8082", "KATALOG_MCP_INTERNAL_URL", "http://mcp:8081"}

func TestRelayConfig(t *testing.T) {
	c, err := relayLoad(t, append(relayOK, "KATALOG_EXTRA_ORIGINS", "https://www.katalog.localhost",
		"KATALOG_RELAY_EGRESS", "api.anthropic.com, *.Claude.ai.")...)
	if err != nil {
		t.Fatal(err)
	}
	if c.ListenAddr != ":8083" || c.PublicURL != "https://www.katalog.test" || c.MCPInternalURL != "http://mcp:8081" ||
		strings.Join(c.ExtraOrigins, ",") != "https://www.katalog.localhost" || strings.Join(c.Egress, ",") != "api.anthropic.com,*.claude.ai" {
		t.Fatalf("%+v", c)
	}
	if c, err = relayLoad(t, relayOK...); err != nil || c.Egress != nil {
		t.Fatalf("default egress: %v %v", c.Egress, err)
	}
}

func TestRelayConfigRefusals(t *testing.T) {
	for i := 0; i < len(relayOK); i += 2 {
		kv := append([]string{}, relayOK...)
		kv[i+1] = ""
		_, err := relayLoad(t, kv...)
		wantErr(t, err, relayOK[i]+" is required")
	}
	_, err := relayLoad(t, append(relayOK, "KATALOG_MCP_INTERNAL_URL", "mcp:8081")...)
	wantErr(t, err, "KATALOG_MCP_INTERNAL_URL must be an absolute http(s) URL")
	for _, e := range []string{"*.ai", "a b.com", "https://x.com", "*", "x.com:443", ","} {
		_, err := relayLoad(t, append(relayOK, "KATALOG_RELAY_EGRESS", e)...)
		wantErr(t, err, "KATALOG_RELAY_EGRESS")
	}
}
