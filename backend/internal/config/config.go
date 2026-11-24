// Package config reads and validates KATALOG_* environment variables.
// An empty value counts as unset. Loaders collect every problem and fail once.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"strconv"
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
}

type API struct {
	Common
	DatabaseURL string
	Migrate     bool
	Profile     Profile // kept for the startup log line only
	Instance    InstanceSeed
}

type MCP struct {
	Common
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
	return c, l.err()
}

func LoadMCP() (MCP, error) {
	var l loader
	c := MCP{Common: l.common(":8081")}
	return c, l.err()
}
