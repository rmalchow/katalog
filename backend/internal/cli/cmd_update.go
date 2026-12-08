package cli

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

func init() {
	commands["update"] = command{run: runUpdate, usage: "\tupdate the CLI from the instance (--check: only report)"}
}

// updateTarget is the file katalog update replaces: the running executable with symlinks resolved
// (a Homebrew-style link is updated at the file it points to). Tests replace it.
var updateTarget = func() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// updatePlatform is the platform whose binary is installed; tests replace it.
var updatePlatform = func() (goos, goarch string) { return runtime.GOOS, runtime.GOARCH }

// updateResult is the --json output of katalog update.
type updateResult struct {
	Version   string  `json:"version"`
	Instance  string  `json:"instance"`
	Available *string `json:"available"`
	KeyID     string  `json:"keyId,omitempty"`
	Published string  `json:"published,omitempty"`
	Updated   bool    `json:"updated"`
	Path      string  `json:"path,omitempty"`
}

// runUpdate is katalog update [--check] (cli-self-update design.md Decisions 13 and 15). Every
// check runs before anything is written; any failure leaves the installed binary as it was.
func runUpdate(c *ctx, args []string) error {
	fs := newFlags(c, "update")
	check := fs.Bool("check", false, "only report whether a verified newer version is available; download nothing")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("update takes no arguments")
	}
	if err := c.refuseBridged("update: the workbench image ships the CLI"); err != nil {
		return err
	}
	running := buildVersion()

	// 1. Platform.
	goos, goarch := updatePlatform()
	if (goos != "linux" && goos != "darwin") || (goarch != "amd64" && goarch != "arm64") {
		return failErr("update_unsupported", "%s cannot update itself on %s/%s (update_unsupported)", progName, goos, goarch)
	}

	// 2. Instance, resolved as for every command.
	dir, err := configDir(c.Getenv)
	if err != nil {
		return err
	}
	creds, err := loadCredentials(dir, c.warn)
	if err != nil {
		return err
	}
	inst, err := c.instance(creds.Current)
	if err != nil {
		return err
	}
	res := updateResult{Version: running, Instance: inst}
	c.progress("Checking %s ...", inst)

	// 3. What it serves.
	info, err := fetchInstanceInfo(c, inst)
	if err != nil {
		return err
	}
	script := info.InstallScript
	if script == "" {
		script = inst + "/install.sh"
	}
	reinstall := fmt.Sprintf("reinstall with the instance's install script: curl -fsSL %s | sh", script)
	target := info.CLIVersion
	if target == "" {
		return failErr("no_cli_build", "%s serves no CLI builds (no_cli_build)", inst)
	}
	if target == running {
		return c.upToDate(res)
	}

	// 4. Manifest and signature.
	dl := &http.Client{Timeout: 30 * time.Second}
	base := strings.TrimRight(inst, "/") + "/downloads/katalog/" + url.PathEscape(target) + "/"
	manifest, err := c.fetchSmall(dl, base+"manifest.json", release.MaxManifestSize)
	if err == nil {
		var sig []byte
		if sig, err = c.fetchSmall(dl, base+"manifest.json.sig", release.MaxSignatureSize); err == nil {
			// 5. Signature over the exact bytes, before anything is parsed.
			res.KeyID, err = verifyManifest(target, manifest, sig, reinstall)
		}
	}
	switch {
	case errors.Is(err, errNotPublished):
		return failErr("release_unsigned", "%s publishes no signed manifest for %s (release_unsigned)", inst, target).withHint("%s", reinstall)
	case errors.Is(err, errTooLarge):
		return failErr("manifest_invalid", "the manifest for %s is too large (manifest_invalid)", target)
	case err != nil:
		return err
	}

	// 6. Content.
	m, err := release.Parse(manifest)
	if err != nil {
		return failErr("manifest_invalid", "%s (manifest_invalid)", err.Error())
	}
	if m.Version != target {
		return failErr("manifest_invalid", "%s says it serves %s, but its signed manifest is for %s (manifest_invalid)", inst, target, m.Version)
	}
	if release.KindOf(m.Version) != buildKind {
		return failErr("manifest_invalid", "%s is a %s version; this %s build updates only to %s versions (manifest_invalid)", m.Version, release.KindOf(m.Version), progName, buildKind).withHint("%s", reinstall)
	}
	file, ok := m.For(goos, goarch)
	if !ok {
		return failErr("manifest_invalid", "the manifest for %s has no build for %s/%s (manifest_invalid)", m.Version, goos, goarch)
	}
	if !m.Published.IsZero() {
		res.Published = m.Published.UTC().Format(time.RFC3339)
	}

	// 7. Order: strictly newer only, no way around it.
	if release.KindOf(running) == buildKind {
		cmp, err := release.Compare(m.Version, running)
		if err != nil {
			return failErr("manifest_invalid", "%s (manifest_invalid)", err.Error())
		}
		if cmp == 0 {
			return c.upToDate(res)
		}
		if cmp < 0 {
			return failErr("downgrade_refused", "%s serves %s, older than this %s %s; refusing to downgrade (downgrade_refused)", inst, m.Version, progName, running)
		}
	}
	res.Available = &m.Version

	// 8. --check stops here.
	if *check {
		if c.json {
			return c.printJSON(res)
		}
		fmt.Fprintln(c.Stdout, progName, running)
		fmt.Fprintf(c.Stdout, "%s serves %s, signed by %s. Run: %s update\n", inst, m.Version, res.KeyID, progName)
		return nil
	}
	c.progress("%s %s → %s, signed by %s.", progName, running, m.Version, res.KeyID)

	// 9.–11. Target, download, replace.
	path, err := updateTarget()
	if err != nil {
		return failErr("update_unsupported", "cannot find the running %s binary: %s (update_unsupported)", progName, err)
	}
	if err := c.replaceBinary(path, base+file.Name, file, m.Version, inst, script); err != nil {
		return err
	}
	res.Updated, res.Path = true, path
	if c.json {
		return c.printJSON(res)
	}
	fmt.Fprintf(c.Stdout, "Updated %s to %s.\n", path, m.Version)
	return nil
}

// progress writes a progress line to stderr in human mode.
func (c *ctx) progress(format string, a ...any) {
	if !c.json {
		fmt.Fprintf(c.Stderr, format+"\n", a...)
	}
}

func (c *ctx) upToDate(res updateResult) error {
	if c.json {
		return c.printJSON(res)
	}
	fmt.Fprintf(c.Stdout, "%s %s is up to date (%s).\n", progName, res.Version, res.Instance)
	return nil
}

var (
	errNotPublished = errors.New("not published")
	errTooLarge     = errors.New("too large")
)

// fetchSmall GETs a file of at most limit bytes: errNotPublished on 404, errTooLarge above the
// limit, unreachable for transport errors and other statuses.
func (c *ctx) fetchSmall(hc *http.Client, u string, limit int64) ([]byte, error) {
	resp, err := c.get(hc, u)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, unreachableErr("reading %s: %s", u, err)
	}
	if int64(len(b)) > limit {
		return nil, errTooLarge
	}
	return b, nil
}

// get sends an anonymous GET and returns a 200 response; 404 is errNotPublished.
func (c *ctx) get(hc *http.Client, u string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(c.Ctx, "GET", u, nil)
	if err != nil {
		return nil, failErr("request", "%s", err)
	}
	req.Header.Set("User-Agent", "katalog-cli/"+buildVersion())
	resp, err := hc.Do(req)
	if err != nil {
		if c.Ctx.Err() != nil {
			return nil, c.Ctx.Err()
		}
		return nil, unreachableErr("cannot reach %s: %s", u, err)
	}
	switch resp.StatusCode {
	case http.StatusOK:
		return resp, nil
	case http.StatusNotFound:
		resp.Body.Close()
		return nil, errNotPublished
	}
	resp.Body.Close()
	return nil, unreachableErr("GET %s: %s", u, resp.Status)
}

// verifyManifest checks the signature lines against the trusted keys: signature_invalid, naming
// the key ids found and trusted, when none verifies.
func verifyManifest(version string, manifest, sig []byte, reinstall string) (string, error) {
	if len(trusted) == 0 {
		return "", failErr("signature_invalid", "this build trusts no release keys, so it cannot verify %s (signature_invalid)", version).withHint("%s", reinstall)
	}
	id, err := release.Verify(manifest, sig, trusted)
	var ve *release.VerifyError
	switch {
	case errors.Is(err, release.ErrTooLarge):
		return "", errTooLarge
	case errors.As(err, &ve):
		return "", failErr("signature_invalid", "manifest for %s is %s (signature_invalid)", version, ve.Error()).withHint("%s", reinstall)
	case err != nil:
		return "", failErr("signature_invalid", "%s (signature_invalid)", err.Error()).withHint("%s", reinstall)
	}
	return id, nil
}

// replaceBinary downloads the verified file next to path and renames it over path (Decision 15).
// The temporary file is removed on every failure.
func (c *ctx) replaceBinary(path, u string, file release.File, version, inst, script string) (err error) {
	old, err := os.Stat(path)
	if err != nil {
		return failErr("update_unsupported", "cannot read %s: %s (update_unsupported)", path, err)
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".katalog-update-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
			return failErr("not_writable", "cannot write to %s (where %s is installed) (not_writable)", dir, progName).
				withHint("run sudo %s update --instance %s, or reinstall into your home directory: curl -fsSL %s | sh", progName, inst, script)
		}
		return failErr("update_unsupported", "cannot create a file in %s: %s (update_unsupported)", dir, err)
	}
	defer func() {
		if err != nil {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()

	c.progress("Downloading %s (%.1f MB) ...", file.Name, float64(file.Size)/(1<<20))
	resp, err := c.get(&http.Client{Timeout: 10 * time.Minute}, u)
	if errors.Is(err, errNotPublished) {
		return failErr("download_mismatch", "%s is missing on the instance (download_mismatch)", u)
	}
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, file.Size+1))
	resp.Body.Close()
	if err != nil {
		return unreachableErr("downloading %s: %s", u, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); n != file.Size || got != file.SHA256 {
		return failErr("download_mismatch", "%s does not match the signed manifest: %d bytes with SHA-256 %s, expected %d bytes with %s (download_mismatch)",
			file.Name, n, got, file.Size, file.SHA256)
	}
	c.progress("Size and SHA-256 match the signed manifest.")

	if err = tmp.Chmod(old.Mode().Perm()); err != nil {
		return failErr("update_unsupported", "chmod %s: %s (update_unsupported)", tmp.Name(), err)
	}
	chownLike(tmp, old)
	if err = tmp.Sync(); err != nil {
		return failErr("update_unsupported", "writing %s: %s (update_unsupported)", tmp.Name(), err)
	}
	if err = tmp.Close(); err != nil {
		return failErr("update_unsupported", "writing %s: %s (update_unsupported)", tmp.Name(), err)
	}

	// Smoke run: the new binary must run here and say it is the version the manifest names.
	ctx, cancel := context.WithTimeout(c.Ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tmp.Name(), "version")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
	out, runErr := cmd.Output()
	if want := progName + " " + version; runErr != nil || strings.TrimSpace(string(out)) != want {
		err = failErr("download_mismatch", "the downloaded binary does not run as %q here: %q %v (download_mismatch)", want, strings.TrimSpace(string(out)), runErr)
		return err
	}

	if err = os.Rename(tmp.Name(), path); err != nil {
		return failErr("update_unsupported", "replacing %s: %s (update_unsupported)", path, err)
	}
	if d, derr := os.Open(dir); derr == nil { // so the rename survives a power loss
		d.Sync()
		d.Close()
	}
	return nil
}
