package cli

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// clientConfig is config.json (local-layout design.md Decision 1): the client's non-secret
// settings per normalised instance URL, next to credentials.json. Fields this client does not
// know are kept in extra and written back unchanged, so an older client never drops what a newer
// one wrote.
type clientConfig struct {
	FormatVersion int
	Instances     map[string]*instanceConfig
	extra         map[string]json.RawMessage
}

// instanceConfig is one instance's remembered settings. UpdatedAt says which instance was written
// last (the base of another instance is guessed from the most recent one).
type instanceConfig struct {
	BaseDir   string
	UpdatedAt time.Time
	extra     map[string]json.RawMessage
}

const configFile = "config.json"

var (
	configKeys   = []string{"formatVersion", "instances"}
	instanceKeys = []string{"baseDir", "updatedAt"}
)

func (c *clientConfig) MarshalJSON() ([]byte, error) {
	return withExtra(c.extra, map[string]any{"formatVersion": c.FormatVersion, "instances": c.Instances})
}

func (c *clientConfig) UnmarshalJSON(b []byte) error {
	var known struct {
		FormatVersion int                        `json:"formatVersion"`
		Instances     map[string]*instanceConfig `json:"instances"`
	}
	extra, err := splitExtra(b, &known, configKeys)
	if err != nil {
		return err
	}
	c.FormatVersion, c.Instances, c.extra = known.FormatVersion, known.Instances, extra
	return nil
}

func (e *instanceConfig) MarshalJSON() ([]byte, error) {
	m := map[string]any{}
	if e.BaseDir != "" {
		m["baseDir"] = e.BaseDir
	}
	if !e.UpdatedAt.IsZero() {
		m["updatedAt"] = e.UpdatedAt.UTC()
	}
	return withExtra(e.extra, m)
}

func (e *instanceConfig) UnmarshalJSON(b []byte) error {
	var known struct {
		BaseDir   string    `json:"baseDir"`
		UpdatedAt time.Time `json:"updatedAt"`
	}
	extra, err := splitExtra(b, &known, instanceKeys)
	if err != nil {
		return err
	}
	e.BaseDir, e.UpdatedAt, e.extra = known.BaseDir, known.UpdatedAt, extra
	return nil
}

// withExtra marshals known plus the unknown fields of extra (known keys win).
func withExtra(extra map[string]json.RawMessage, known map[string]any) ([]byte, error) {
	m := make(map[string]any, len(known)+len(extra))
	for k, v := range extra {
		m[k] = v
	}
	for k, v := range known {
		m[k] = v
	}
	return json.Marshal(m)
}

// splitExtra decodes b into known and returns its other fields.
func splitExtra(b []byte, known any, keys []string) (map[string]json.RawMessage, error) {
	if err := json.Unmarshal(b, known); err != nil {
		return nil, err
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	for k := range all {
		if slices.Contains(keys, k) {
			delete(all, k)
		}
	}
	if len(all) == 0 {
		return nil, nil
	}
	return all, nil
}

// loadConfig reads dir/config.json; a missing file is an empty configuration.
func loadConfig(dir string) (*clientConfig, error) {
	path := filepath.Join(dir, configFile)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &clientConfig{FormatVersion: 1, Instances: map[string]*instanceConfig{}}, nil
	}
	if err != nil {
		return nil, failErr("error", "%s", err.Error())
	}
	var c clientConfig
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, failErr("error", "%s: %s; fix or delete it", path, err.Error())
	}
	if c.FormatVersion != 1 {
		return nil, failErr("error", "%s has unknown formatVersion %d; a newer katalog wrote it, or delete it", path, c.FormatVersion)
	}
	if c.Instances == nil {
		c.Instances = map[string]*instanceConfig{}
	}
	for k, v := range c.Instances {
		if v == nil {
			c.Instances[k] = &instanceConfig{}
		}
	}
	return &c, nil
}

// updateConfig changes dir/config.json under the credentials lock: load, fn, atomic save.
func updateConfig(dir string, now func() time.Time, fn func(*clientConfig) error) error {
	unlock, err := lockCredentials(dir, now)
	if err != nil {
		return err
	}
	defer unlock()
	c, err := loadConfig(dir)
	if err != nil {
		return err
	}
	if err := fn(c); err != nil {
		return err
	}
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(dir, configFile, append(b, '\n'), 0o644)
}

// rememberBase stores base as instance's base directory.
func rememberBase(dir, instance, base string, now func() time.Time) error {
	return updateConfig(dir, now, func(c *clientConfig) error {
		e := c.Instances[instance]
		if e == nil {
			e = &instanceConfig{}
			c.Instances[instance] = e
		}
		e.BaseDir, e.UpdatedAt = base, now()
		return nil
	})
}

// writeFileAtomic replaces dir/name: a temp file in the same directory with mode perm (set before
// any byte is written), synced, then renamed over the old one.
func writeFileAtomic(dir, name string, b []byte, perm os.FileMode) (err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return failErr("error", "%s", err.Error())
	}
	f, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return failErr("error", "%s", err.Error())
	}
	defer func() {
		if err != nil {
			f.Close()
			os.Remove(f.Name())
			err = failErr("error", "writing %s: %s", filepath.Join(dir, name), err.Error())
		}
	}()
	if err = f.Chmod(perm); err != nil {
		return err
	}
	if _, err = f.Write(b); err != nil {
		return err
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(dir, name))
}
