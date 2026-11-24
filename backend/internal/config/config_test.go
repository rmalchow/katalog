package config

import (
	"log/slog"
	"strings"
	"testing"
	"time"
)

// env sets KATALOG_DATABASE_URL plus the given key/value pairs; unset vars are blanked.
func env(t *testing.T, kv ...string) {
	t.Helper()
	for _, k := range []string{"KATALOG_DATABASE_URL", "KATALOG_PROFILE", "KATALOG_MIGRATE", "KATALOG_SELF_SIGNUP",
		"KATALOG_PASSWORD_AUTH", "KATALOG_LOG_LEVEL", "KATALOG_LOG_FORMAT", "KATALOG_IMPRINT_URL",
		"KATALOG_PRIVACY_URL", "KATALOG_INSTANCE_NAME", "KATALOG_LISTEN_ADDR", "KATALOG_SHUTDOWN_GRACE"} {
		t.Setenv(k, "")
	}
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
		!c.Migrate || c.Profile != ProfileSelfhosted || c.Instance != (InstanceSeed{Name: "Katalog", PasswordAuth: true}) {
		t.Errorf("unexpected defaults: %+v", c)
	}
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
