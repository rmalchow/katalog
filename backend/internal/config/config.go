// Package config reads and validates KATALOG_* environment variables.
// An empty value counts as unset. Loaders collect every problem and fail once.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Profile string

const (
	ProfileSaaS       Profile = "saas"
	ProfileSelfhosted Profile = "selfhosted"
)

type Common struct {
	ListenAddr    string
	ShutdownGrace time.Duration
	LogFormat     string // "json" | "text"
	LogLevel      slog.Level
}

type InstanceSeed struct {
	Name         string
	PasswordAuth bool
	SelfSignup   bool
	ImprintURL   string
	PrivacyURL   string

	ProfileVisibility string // "public" | "signed_in" | "private"
}

type SMTP struct {
	Host     string // empty: mail goes to the log
	Port     int
	TLS      string // "starttls" | "tls" | "none"
	Username string
	Password string
	From     string
}

type OIDCProvider struct {
	ID, Name, Issuer, ClientID, ClientSecret string
	Provisioning                             string // "off" | "on" | "approval"
}

type API struct {
	Common
	DatabaseURL string
	Migrate     bool
	Profile     Profile // kept for the startup log line only
	Instance    InstanceSeed

	PublicURL                                 string // no trailing slash
	SessionTTL                                time.Duration
	OAuthAccessTokenTTL, OAuthRefreshTokenTTL time.Duration
	BootstrapAdmins                           []string // lowercased addresses
	SMTP                                      SMTP
	OIDC                                      []OIDCProvider

	// Git hosting is on only when both are set.
	GitInternalURL string // no trailing slash
	InternalSecret string

	// CookieDomain, when set, makes the session cookie a domain cookie shared by the public host and
	// its siblings (lowercased, no leading dot). A domain cookie goes to every subdomain: set it only
	// when every sibling host is trusted. The admin app needs none: it is served at /admin of the
	// public site (admin-path design.md).
	CookieDomain string
	// ExtraOrigins are further origins the site is served on (lowercased, no trailing slash), e.g.
	// https://www.katalog.localhost for browser automation. Sign-in may return to them; links keep
	// PublicURL.
	ExtraOrigins []string

	Search Search

	// CLIInstall is the CLI install hint rendered into workspace AGENTS.md; one line, at most 500 characters.
	CLIInstall string
	// DownloadsDir holds the CLI builds served under /downloads/ and /install.sh (required; it may
	// hold no build yet).
	DownloadsDir string

	// AI holds the KATALOG_AI_* overrides of the stored AI settings (ai-provider design.md Decision 3).
	AI AIEnv
	// SecretsKey encrypts the stored AI provider key (32 bytes from KATALOG_SECRETS_KEY); nil when unset.
	SecretsKey []byte
}

// Search configures semantic search; full text search needs none of it.
type Search struct {
	EmbeddingsURL, EmbeddingsModel, EmbeddingsAPIKey string
	QueryPrefix, DocumentPrefix                      string // verbatim, trailing spaces kept
	QdrantURL, QdrantAPIKey                          string
}

// Enabled reports whether semantic search is on.
func (s Search) Enabled() bool { return s.EmbeddingsURL != "" }

type MCP struct {
	Common
	PublicURL      string // no trailing slash; the MCP resource is PublicURL + "/mcp"
	APIInternalURL string // no trailing slash
}

// Relay is the configuration of cmd/relay, the browser workbench's Wisp relay. It has no
// database URL and no internal secret (workbench-relay design.md Decision 1).
type Relay struct {
	Common
	PublicURL      string   // no trailing slash
	ExtraOrigins   []string // further origins allowed to open tunnels, like the api's
	APIInternalURL string   // no trailing slash
	GitInternalURL string   // no trailing slash
	MCPInternalURL string   // no trailing slash
	// Egress is KATALOG_RELAY_EGRESS: host names and *.suffixes, lowercased; nil when unset (the
	// relay's default list applies).
	Egress []string
}

type Git struct {
	Common
	RepoRoot       string
	APIInternalURL string // no trailing slash
	InternalSecret string
	MaxPushBytes   int64
}

type loader struct{ errs []error }

func (l *loader) fail(format string, a ...any) {
	l.errs = append(l.errs, fmt.Errorf("config: "+format, a...))
}

func (l *loader) err() error { return errors.Join(l.errs...) }

func (l *loader) str(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func (l *loader) required(key string) string {
	v := os.Getenv(key)
	if v == "" {
		l.fail("%s is required", key)
	}
	return v
}

func (l *loader) boolean(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		l.fail("%s must be a boolean, got %q", key, v)
		return def
	}
	return b
}

func (l *loader) duration(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		l.fail("%s must be a duration like 5s, got %q", key, v)
		return def
	}
	return d
}

// oneOf returns the value of key if it is one of opts, else def (recording an error).
func (l *loader) oneOf(key, def string, opts ...string) string {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	for _, o := range opts {
		if v == o {
			return v
		}
	}
	l.fail("%s must be one of %v, got %q", key, opts, v)
	return def
}

func (l *loader) httpURL(key string) string {
	v := os.Getenv(key)
	if v == "" {
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		l.fail("%s must be an absolute http(s) URL, got %q", key, v)
		return ""
	}
	return v
}

// integer returns the value of key as an int within [min, max].
func (l *loader) integer(key string, def, min, max int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < min || n > max {
		l.fail("%s must be an integer from %d to %d, got %q", key, min, max, v)
		return def
	}
	return n
}

// secret returns the value of key, which must be at least 32 characters when set.
func (l *loader) secret(key string) string {
	v := os.Getenv(key)
	if v != "" && len(v) < 32 {
		l.fail("%s must be at least 32 characters", key)
		return ""
	}
	return v
}

// list splits a comma separated value, trimming blanks and dropping empty items.
func (l *loader) list(key string) []string {
	var out []string
	for _, p := range strings.Split(os.Getenv(key), ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// origins parses a comma separated list of http(s) origins: no path, query, fragment or user
// information. They come back lowercased, without a trailing slash.
func (l *loader) origins(key string) []string {
	var out []string
	for _, v := range l.list(key) {
		u, err := url.Parse(v)
		switch {
		case err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil:
			l.fail("%s must list absolute http(s) origins, got %q", key, v)
		case (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(v, "?#"):
			l.fail("%s entries must have no path, query or fragment, got %q", key, v)
		default:
			out = append(out, strings.ToLower(u.Scheme+"://"+u.Host))
		}
	}
	return out
}

// address returns v parsed as a bare, lowercased email address; key names it in the error.
func (l *loader) address(key, v string) string {
	a, err := mail.ParseAddress(v)
	if err != nil || a.Address != v {
		l.fail("%s must be a plain email address, got %q", key, v)
		return ""
	}
	return strings.ToLower(a.Address)
}

var providerID = regexp.MustCompile(`^[a-z][a-z0-9]{0,30}$`)

func (l *loader) oidc() []OIDCProvider {
	var out []OIDCProvider
	seen := map[string]bool{}
	for _, id := range l.list("KATALOG_OIDC_PROVIDERS") {
		if !providerID.MatchString(id) {
			l.fail("KATALOG_OIDC_PROVIDERS: id %q must match %s", id, providerID)
			continue
		}
		if seen[id] {
			l.fail("KATALOG_OIDC_PROVIDERS: duplicate id %q", id)
			continue
		}
		seen[id] = true
		p := "KATALOG_OIDC_" + strings.ToUpper(id) + "_"
		pr := OIDCProvider{ID: id, ClientID: l.required(p + "CLIENT_ID"), ClientSecret: l.required(p + "CLIENT_SECRET")}
		pr.Issuer = l.httpURL(p + "ISSUER")
		if os.Getenv(p+"ISSUER") == "" {
			l.fail("%sISSUER is required", p)
		}
		pr.Name = l.str(p+"NAME", id)
		pr.Provisioning = l.oneOf(p+"PROVISIONING", "approval", "off", "on", "approval")
		out = append(out, pr)
	}
	return out
}

func (l *loader) common(defAddr string) Common {
	c := Common{
		ListenAddr:    l.str("KATALOG_LISTEN_ADDR", defAddr),
		ShutdownGrace: l.duration("KATALOG_SHUTDOWN_GRACE", 5*time.Second),
		LogFormat:     l.oneOf("KATALOG_LOG_FORMAT", "json", "json", "text"),
	}
	switch lv := l.oneOf("KATALOG_LOG_LEVEL", "info", "debug", "info", "warn", "error"); lv {
	case "debug":
		c.LogLevel = slog.LevelDebug
	case "warn":
		c.LogLevel = slog.LevelWarn
	case "error":
		c.LogLevel = slog.LevelError
	default:
		c.LogLevel = slog.LevelInfo
	}
	return c
}

// cookieDomain validates KATALOG_COOKIE_DOMAIN against the public URL.
func (l *loader) cookieDomain(publicURL string) string {
	v := os.Getenv("KATALOG_COOKIE_DOMAIN")
	if v == "" {
		return ""
	}
	pu, _ := url.Parse(publicURL)
	d := strings.ToLower(strings.TrimPrefix(v, "."))
	switch {
	case !strings.Contains(d, ".") || strings.ContainsAny(d, ":/@?# ") || strings.HasPrefix(d, ".") || strings.HasSuffix(d, "."):
		l.fail("KATALOG_COOKIE_DOMAIN must be a bare domain with a dot, like example.org, got %q", v)
		return ""
	case pu.Hostname() != d && !strings.HasSuffix(pu.Hostname(), "."+d):
		l.fail("KATALOG_COOKIE_DOMAIN %q must equal the host of KATALOG_PUBLIC_URL or be a parent of it", v)
		return ""
	}
	return d
}

func LoadAPI() (API, error) {
	var l loader
	c := API{
		Common:      l.common(":8080"),
		DatabaseURL: l.required("KATALOG_DATABASE_URL"),
		Migrate:     l.boolean("KATALOG_MIGRATE", true),
		Profile:     Profile(l.oneOf("KATALOG_PROFILE", string(ProfileSelfhosted), string(ProfileSaaS), string(ProfileSelfhosted))),
	}
	i := &c.Instance
	i.Name = l.str("KATALOG_INSTANCE_NAME", "Katalog")
	i.PasswordAuth = l.boolean("KATALOG_PASSWORD_AUTH", true)
	i.ImprintURL = l.httpURL("KATALOG_IMPRINT_URL")
	i.PrivacyURL = l.httpURL("KATALOG_PRIVACY_URL")

	// Profile only picks the default; self-signup also needs password auth.
	i.SelfSignup = l.boolean("KATALOG_SELF_SIGNUP", c.Profile == ProfileSaaS && i.PasswordAuth)
	if i.SelfSignup && !i.PasswordAuth {
		l.fail("KATALOG_SELF_SIGNUP cannot be true while KATALOG_PASSWORD_AUTH is false")
	}

	visDef := "signed_in"
	if c.Profile == ProfileSaaS {
		visDef = "public"
	}
	i.ProfileVisibility = l.oneOf("KATALOG_PROFILE_VISIBILITY", visDef, "public", "signed_in", "private")

	c.PublicURL = strings.TrimRight(l.httpURL("KATALOG_PUBLIC_URL"), "/")
	if c.PublicURL == "" {
		c.PublicURL = "http://localhost:8080"
	}
	c.SessionTTL = l.duration("KATALOG_SESSION_TTL", 720*time.Hour)
	if c.SessionTTL <= 0 {
		l.fail("KATALOG_SESSION_TTL must be positive")
		c.SessionTTL = 720 * time.Hour
	}
	c.OAuthAccessTokenTTL = l.duration("KATALOG_OAUTH_ACCESS_TOKEN_TTL", time.Hour)
	if c.OAuthAccessTokenTTL < time.Minute || c.OAuthAccessTokenTTL > 24*time.Hour {
		l.fail("KATALOG_OAUTH_ACCESS_TOKEN_TTL must be between 1m and 24h")
		c.OAuthAccessTokenTTL = time.Hour
	}
	c.OAuthRefreshTokenTTL = l.duration("KATALOG_OAUTH_REFRESH_TOKEN_TTL", 720*time.Hour)
	if c.OAuthRefreshTokenTTL <= c.OAuthAccessTokenTTL {
		l.fail("KATALOG_OAUTH_REFRESH_TOKEN_TTL must exceed KATALOG_OAUTH_ACCESS_TOKEN_TTL")
	}
	for _, a := range l.list("KATALOG_BOOTSTRAP_ADMINS") {
		if a = l.address("KATALOG_BOOTSTRAP_ADMINS", a); a != "" {
			c.BootstrapAdmins = append(c.BootstrapAdmins, a)
		}
	}

	m := &c.SMTP
	m.Host = l.str("KATALOG_SMTP_HOST", "")
	m.Port = l.integer("KATALOG_SMTP_PORT", 587, 1, 65535)
	m.TLS = l.oneOf("KATALOG_SMTP_TLS", "starttls", "starttls", "tls", "none")
	m.Username = l.str("KATALOG_SMTP_USERNAME", "")
	m.Password = l.str("KATALOG_SMTP_PASSWORD", "")
	if (m.Username == "") != (m.Password == "") {
		l.fail("KATALOG_SMTP_USERNAME and KATALOG_SMTP_PASSWORD must be set together")
	}
	if m.Username != "" && m.TLS == "none" {
		l.fail("KATALOG_SMTP_TLS must not be none when KATALOG_SMTP_USERNAME is set (the password would travel in clear text)")
	}
	if f := os.Getenv("KATALOG_SMTP_FROM"); f != "" {
		m.From = l.address("KATALOG_SMTP_FROM", f)
	} else if u, err := url.Parse(c.PublicURL); err == nil {
		m.From = "noreply@" + u.Hostname()
	}

	c.OIDC = l.oidc()

	c.GitInternalURL = strings.TrimRight(l.httpURL("KATALOG_GIT_INTERNAL_URL"), "/")
	c.InternalSecret = l.secret("KATALOG_INTERNAL_SECRET")
	if (os.Getenv("KATALOG_GIT_INTERNAL_URL") == "") != (os.Getenv("KATALOG_INTERNAL_SECRET") == "") {
		l.fail("KATALOG_GIT_INTERNAL_URL and KATALOG_INTERNAL_SECRET must be set together")
	}

	c.CookieDomain = l.cookieDomain(c.PublicURL)
	c.ExtraOrigins = l.origins("KATALOG_EXTRA_ORIGINS")

	se := &c.Search
	se.EmbeddingsURL = strings.TrimRight(l.httpURL("KATALOG_EMBEDDINGS_URL"), "/")
	se.EmbeddingsModel = os.Getenv("KATALOG_EMBEDDINGS_MODEL")
	se.EmbeddingsAPIKey = os.Getenv("KATALOG_EMBEDDINGS_API_KEY")
	se.QueryPrefix = os.Getenv("KATALOG_EMBEDDINGS_QUERY_PREFIX")
	se.DocumentPrefix = os.Getenv("KATALOG_EMBEDDINGS_DOCUMENT_PREFIX")
	se.QdrantURL = strings.TrimRight(l.httpURL("KATALOG_QDRANT_URL"), "/")
	se.QdrantAPIKey = os.Getenv("KATALOG_QDRANT_API_KEY")
	embOn, qdOn := os.Getenv("KATALOG_EMBEDDINGS_URL") != "", os.Getenv("KATALOG_QDRANT_URL") != ""
	switch {
	case embOn && se.EmbeddingsModel == "":
		l.fail("KATALOG_EMBEDDINGS_MODEL is required when KATALOG_EMBEDDINGS_URL is set")
	}
	switch {
	case embOn && !qdOn:
		l.fail("KATALOG_QDRANT_URL is required when KATALOG_EMBEDDINGS_URL is set")
	case qdOn && !embOn:
		l.fail("KATALOG_QDRANT_URL is set but KATALOG_EMBEDDINGS_URL is not")
	}

	c.DownloadsDir = l.required("KATALOG_DOWNLOADS_DIR")
	if fi, err := os.Stat(c.DownloadsDir); c.DownloadsDir != "" && (err != nil || !fi.IsDir()) {
		l.fail("KATALOG_DOWNLOADS_DIR must be an existing directory, got %q", c.DownloadsDir)
	}
	c.CLIInstall = l.str("KATALOG_CLI_INSTALL", "curl -fsSL "+c.PublicURL+"/install.sh | sh")
	if strings.ContainsAny(c.CLIInstall, "\r\n") || len(c.CLIInstall) > 500 {
		l.fail("KATALOG_CLI_INSTALL must be a single line of at most 500 characters")
	}
	c.AI = l.ai()
	c.SecretsKey = l.secretsKey()
	return c, l.err()
}

func LoadMCP() (MCP, error) {
	var l loader
	c := MCP{
		Common:         l.common(":8081"),
		PublicURL:      strings.TrimRight(l.httpURL("KATALOG_PUBLIC_URL"), "/"),
		APIInternalURL: strings.TrimRight(l.httpURL("KATALOG_API_INTERNAL_URL"), "/"),
	}
	for _, k := range []string{"KATALOG_PUBLIC_URL", "KATALOG_API_INTERNAL_URL"} {
		if os.Getenv(k) == "" {
			l.fail("%s is required", k)
		}
	}
	return c, l.err()
}

func LoadGit() (Git, error) {
	var l loader
	c := Git{
		Common:         l.common(":8082"),
		RepoRoot:       l.str("KATALOG_GIT_REPO_ROOT", "/var/lib/katalog/git"),
		APIInternalURL: strings.TrimRight(l.httpURL("KATALOG_API_INTERNAL_URL"), "/"),
		InternalSecret: l.secret("KATALOG_INTERNAL_SECRET"),
		MaxPushBytes:   int64(l.integer("KATALOG_GIT_MAX_PUSH_MB", 100, 1, 102400)) << 20,
	}
	if !filepath.IsAbs(c.RepoRoot) {
		l.fail("KATALOG_GIT_REPO_ROOT must be an absolute path, got %q", c.RepoRoot)
	}
	if os.Getenv("KATALOG_API_INTERNAL_URL") == "" {
		l.fail("KATALOG_API_INTERNAL_URL is required")
	}
	if os.Getenv("KATALOG_INTERNAL_SECRET") == "" {
		l.fail("KATALOG_INTERNAL_SECRET is required")
	}
	return c, l.err()
}

var egressEntry = regexp.MustCompile(`^(\*\.)?([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)*[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func LoadRelay() (Relay, error) {
	var l loader
	c := Relay{
		Common:       l.common(":8083"),
		ExtraOrigins: l.origins("KATALOG_EXTRA_ORIGINS"),
	}
	for _, u := range []struct {
		key string
		dst *string
	}{
		{"KATALOG_PUBLIC_URL", &c.PublicURL},
		{"KATALOG_API_INTERNAL_URL", &c.APIInternalURL},
		{"KATALOG_GIT_INTERNAL_URL", &c.GitInternalURL},
		{"KATALOG_MCP_INTERNAL_URL", &c.MCPInternalURL},
	} {
		if os.Getenv(u.key) == "" {
			l.fail("%s is required", u.key)
			continue
		}
		*u.dst = strings.TrimRight(l.httpURL(u.key), "/")
	}
	if _, ok := set("KATALOG_RELAY_EGRESS"); ok {
		for _, e := range l.list("KATALOG_RELAY_EGRESS") {
			e = strings.TrimSuffix(strings.ToLower(e), ".")
			// A suffix needs two labels at least: *.ai would open a whole top-level domain.
			wideSuffix := strings.HasPrefix(e, "*.") && !strings.Contains(e[2:], ".")
			if !egressEntry.MatchString(e) || wideSuffix {
				l.fail("KATALOG_RELAY_EGRESS must list host names or *.domain suffixes of two labels or more, got %q", e)
				continue
			}
			c.Egress = append(c.Egress, e)
		}
		if len(c.Egress) == 0 {
			l.fail("KATALOG_RELAY_EGRESS is set but lists no host")
		}
	}
	return c, l.err()
}
