package downloads

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
)

// rig is one installer run: a shim PATH, an httptest server, empty HOME and install dir.
type rig struct {
	t                *testing.T
	shims, home, bin string
	log              string
	script           []byte
	reqs             atomic.Int32
	env              map[string]string
}

// relVersion is the official build most installer tests serve; testVersion (a dev build) installs
// as katalog-dev.
const relVersion = "v0.4.0"

const fakeBinary = `#!/bin/sh
if [ "$1" = version ]; then echo "%s %s"; exit 0; fi
n=$(wc -c)
echo "$* stdin=$((n))" >> "$KATALOG_TEST_LOG"
`

// newRig starts the server for version; payload is what the download route serves, sumOf what the
// script is told to expect.
func newRig(t *testing.T, version, payload, sumOf string) *rig {
	t.Helper()
	_, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	r := &rig{t: t, shims: t.TempDir(), home: t.TempDir(), bin: filepath.Join(t.TempDir(), "bin"), env: map[string]string{}}
	r.log = filepath.Join(t.TempDir(), "setup.log")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		r.reqs.Add(1)
		if q.URL.Path == "/downloads/katalog/"+version+"/katalog-linux-amd64" {
			_, _ = w.Write([]byte(payload))
			return
		}
		http.NotFound(w, q)
	}))
	t.Cleanup(srv.Close)
	d := sha256.Sum256([]byte(sumOf))
	sums := map[string]string{}
	for _, b := range Binaries {
		sums[b] = hex.EncodeToString(d[:])
	}
	r.script, err = Render(srv.URL, &Release{Version: version, Sums: sums})
	if err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"mkdir", "mktemp", "chmod", "mv", "rm", "wc", "sha256sum"} {
		r.link(tool)
	}
	r.write("uname", "#!/bin/sh\nif [ \"$1\" = -m ]; then echo x86_64; else echo \"${FAKE_UNAME_S:-Linux}\"; fi\n")
	r.write("git", "#!/bin/sh\necho \"git version ${FAKE_GIT:-2.43.0}\"\n")
	return r
}

func (r *rig) link(tool string) {
	p, err := exec.LookPath(tool)
	if err != nil {
		r.t.Skip("no " + tool)
	}
	if err := os.Symlink(p, filepath.Join(r.shims, tool)); err != nil {
		r.t.Fatal(err)
	}
}

func (r *rig) write(name, body string) {
	if err := os.WriteFile(filepath.Join(r.shims, name), []byte(body), 0o755); err != nil {
		r.t.Fatal(err)
	}
}

// http installs a wget or curl shim, each wrapping whichever real tool the host has.
func (r *rig) http(name string) {
	wget, _ := exec.LookPath("wget")
	curl, _ := exec.LookPath("curl")
	switch {
	case name == "wget" && wget != "":
		r.write("wget", "#!/bin/sh\nexec "+wget+" \"$@\"\n")
	case name == "wget" && curl != "":
		r.write("wget", "#!/bin/sh\nexec "+curl+" -fsS -o \"$3\" \"$4\"\n") // wget -q -O FILE URL
	case name == "curl" && curl != "":
		r.write("curl", "#!/bin/sh\nexec "+curl+" \"$@\"\n")
	case name == "curl" && wget != "":
		r.write("curl", "#!/bin/sh\nexec "+wget+" -q -O \"$3\" \"$4\"\n") // curl -fsS -o FILE URL
	default:
		r.t.Skip("neither curl nor wget on the host")
	}
}

// run feeds script to `sh -s -- args` on stdin (as curl | sh does) with no controlling terminal.
func (r *rig) run(script []byte, args ...string) (string, int) {
	r.t.Helper()
	sh, _ := exec.LookPath("sh")
	cmd := exec.Command(sh, append([]string{"-s", "--"}, args...)...)
	cmd.Stdin = strings.NewReader(string(script))
	cmd.Env = []string{"PATH=" + r.shims, "HOME=" + r.home, "KATALOG_INSTALL_DIR=" + r.bin, "KATALOG_TEST_LOG=" + r.log, "SHELL=/bin/bash", "XDG_DATA_HOME=" + r.t.TempDir(), "XDG_CACHE_HOME=" + r.t.TempDir()} // real wget writes its hsts file under HOME otherwise
	for k, v := range r.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return string(out), code
}

func (r *rig) empty(dirs ...string) {
	r.t.Helper()
	for _, d := range append(dirs, r.home) {
		if es, _ := os.ReadDir(d); len(es) != 0 {
			r.t.Fatalf("%s not empty: %v", d, es)
		}
	}
}

func (r *rig) fail(want ...string) {
	r.t.Helper()
	out, code := r.run(r.script, "bob/my-go-workspace")
	if code == 0 {
		r.t.Fatalf("exit 0: %s", out)
	}
	for _, w := range want {
		if !strings.Contains(out, w) {
			r.t.Fatalf("missing %q in: %s", w, out)
		}
	}
	if r.reqs.Load() != 0 {
		r.t.Fatalf("%d requests", r.reqs.Load())
	}
	r.empty(r.bin)
}

// fake is the stand-in binary of version: it answers version as the client of that version does.
func fake(version string) string {
	return fmt.Sprintf(fakeBinary, ClientName(version), version)
}

func standard(t *testing.T) *rig { return standardFor(t, relVersion) }

func standardFor(t *testing.T, version string) *rig {
	f := fake(version)
	r := newRig(t, version, f, f)
	r.http("wget")
	return r
}

func TestInstallPreflight(t *testing.T) {
	t.Run("no git", func(t *testing.T) {
		r := standard(t)
		_ = os.Remove(filepath.Join(r.shims, "git"))
		r.fail("katalog installer: needs git, which is missing; install it: ")
	})
	t.Run("old git", func(t *testing.T) {
		r := standard(t)
		r.env["FAKE_GIT"] = "2.10.0"
		r.fail("needs git 2.11 or newer, found 2.10.0; upgrade git: ")
	})
	t.Run("no sha tool", func(t *testing.T) {
		r := standard(t)
		_ = os.Remove(filepath.Join(r.shims, "sha256sum"))
		r.fail("needs sha256sum or shasum")
	})
	t.Run("no http tool", func(t *testing.T) {
		r := standard(t)
		_ = os.Remove(filepath.Join(r.shims, "wget"))
		r.fail("needs curl or wget")
	})
	t.Run("windows", func(t *testing.T) {
		r := standard(t)
		r.env["FAKE_UNAME_S"] = "MINGW64_NT-10.0"
		r.fail("WSL")
	})
}

func TestInstallFresh(t *testing.T) {
	for _, tool := range []string{"wget", "curl"} {
		t.Run(tool, func(t *testing.T) {
			r := standard(t)
			if tool == "curl" {
				_ = os.Remove(filepath.Join(r.shims, "wget"))
				r.http("curl")
			}
			out, code := r.run(r.script, "bob/my-go-workspace")
			if code != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
			fi, err := os.Stat(filepath.Join(r.bin, "katalog"))
			if err != nil || fi.Mode()&0o111 == 0 {
				t.Fatalf("not installed executable: %v %s", err, out)
			}
			got, _ := os.ReadFile(r.log)
			want := "setup --instance http://"
			if !strings.HasPrefix(string(got), want) || !strings.HasSuffix(strings.TrimSpace(string(got)), " bob/my-go-workspace stdin=0") {
				t.Fatalf("setup record %q", got)
			}
			// no terminal: the PATH line is printed, no rc file written
			if !strings.Contains(out, "export PATH=") {
				t.Fatalf("no PATH line: %s", out)
			}
			r.empty()
			if r.reqs.Load() != 1 {
				t.Fatalf("%d requests", r.reqs.Load())
			}
			// second run: already installed, no download
			out, code = r.run(r.script, "bob/my-go-workspace")
			if code != 0 || !strings.Contains(out, "already installed") || r.reqs.Load() != 1 {
				t.Fatalf("second run %d reqs=%d: %s", code, r.reqs.Load(), out)
			}
		})
	}
}

func TestInstallChecksumMismatch(t *testing.T) {
	r := newRig(t, relVersion, "tampered", "genuine")
	r.http("wget")
	out, code := r.run(r.script, "bob/my-go-workspace")
	g, w := sha256.Sum256([]byte("tampered")), sha256.Sum256([]byte("genuine"))
	if code == 0 || !strings.Contains(out, "checksum mismatch") || !strings.Contains(out, hex.EncodeToString(g[:])) || !strings.Contains(out, hex.EncodeToString(w[:])) {
		t.Fatalf("exit %d: %s", code, out)
	}
	r.empty(r.bin)
	if _, err := os.Stat(r.log); err == nil {
		t.Fatal("setup ran after a checksum mismatch")
	}
}

func TestInstallTruncated(t *testing.T) {
	r := standard(t)
	s := strings.TrimRight(string(r.script), "\n")
	s = s[:strings.LastIndex(s, "\n")+1] // drop `main "$@"`
	if out, code := r.run([]byte(s), "bob/my-go-workspace"); code != 0 || strings.TrimSpace(out) != "" {
		t.Fatalf("exit %d: %s", code, out)
	}
	if r.reqs.Load() != 0 {
		t.Fatal("requested")
	}
	r.empty(r.bin)
}

// A development build installs as katalog-dev next to the official katalog and leaves it alone.
func TestInstallDevBuild(t *testing.T) {
	r := standardFor(t, testVersion)
	official := fake(relVersion)
	if err := os.MkdirAll(r.bin, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(r.bin, "katalog"), []byte(official), 0o755); err != nil {
		t.Fatal(err)
	}
	out, code := r.run(r.script, "--no-setup")
	if code != 0 || !strings.Contains(out, "Next: katalog-dev setup --instance http://") {
		t.Fatalf("exit %d: %s", code, out)
	}
	if b, _ := os.ReadFile(filepath.Join(r.bin, "katalog-dev")); string(b) != fake(testVersion) {
		t.Fatalf("katalog-dev not installed: %s", out)
	}
	if b, _ := os.ReadFile(filepath.Join(r.bin, "katalog")); string(b) != official {
		t.Fatal("official katalog changed")
	}
	if out, code = r.run(r.script); code != 0 || !strings.Contains(out, "katalog-dev "+testVersion+" is already installed") {
		t.Fatalf("second run %d: %s", code, out)
	}
	if got, _ := os.ReadFile(r.log); !strings.HasPrefix(string(got), "setup --instance http://") {
		t.Fatalf("katalog-dev setup not run: %q", got)
	}
}

// The script ends by replacing itself with setup: argv and standard input as the fake records them.
func TestInstallHandsOver(t *testing.T) {
	// withTTY renders the script with a regular file standing in for /dev/tty; the install dir is on
	// PATH so the PATH question (which would write into the stand-in) is not asked.
	withTTY := func(r *rig) {
		tty := filepath.Join(t.TempDir(), "tty")
		if err := os.WriteFile(tty, []byte("TTY\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		const line = "\ntty=/dev/tty\n"
		if !bytes.Contains(r.script, []byte(line)) {
			t.Fatal("no tty line in the script")
		}
		r.script = bytes.Replace(r.script, []byte(line), []byte("\ntty="+tty+"\n"), 1)
		r.env["PATH"] = r.bin + ":" + r.shims
	}
	for _, c := range []struct {
		name string
		tty  bool
		env  map[string]string
		args []string
		want string // the fake's record after the instance URL; "" for no setup
		out  string
	}{
		{name: "no arguments, no terminal", want: " stdin=0", out: "No terminal: katalog setup runs without questions."},
		{name: "terminal", tty: true, want: " stdin=4"},
		{name: "workspace and dir on the terminal", tty: true, args: []string{"bob/go-practice", "/tmp/somewhere"}, want: " bob/go-practice /tmp/somewhere stdin=4"},
		{name: "yes", env: map[string]string{"KATALOG_INSTALL_YES": "1"}, args: []string{"bob/go-practice"}, want: " --yes bob/go-practice stdin=0"},
		{name: "no setup", args: []string{"--no-setup"}, out: "Next: katalog setup --instance http://"},
		{name: "no setup after the workspace", args: []string{"bob/go-practice", "--no-setup"}, out: " bob/go-practice\n"},
		{name: "setup variable 0", env: map[string]string{"KATALOG_INSTALL_SETUP": "0"}, out: "Next: katalog setup --instance http://"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := standard(t)
			if c.tty {
				withTTY(r)
			}
			for k, v := range c.env {
				r.env[k] = v
			}
			out, code := r.run(r.script, c.args...)
			if code != 0 {
				t.Fatalf("exit %d: %s", code, out)
			}
			if !strings.Contains(out, c.out) {
				t.Fatalf("missing %q in: %s", c.out, out)
			}
			got, err := os.ReadFile(r.log)
			if c.want == "" {
				if err == nil {
					t.Fatalf("setup ran: %q", got)
				}
				return
			}
			rec := strings.TrimSpace(string(got))
			if !strings.HasPrefix(rec, "setup --instance http://") || strings.Count(rec, "\n") != 0 {
				t.Fatalf("setup record %q", got)
			}
			if rest := rec[strings.Index(rec, "http://"):]; rest[strings.Index(rest, " "):] != c.want {
				t.Fatalf("setup record %q, want ...%q", rec, c.want)
			}
		})
	}
	t.Run("unknown option", func(t *testing.T) {
		r := standard(t)
		out, code := r.run(r.script, "--frobnicate")
		if code != 2 || !strings.Contains(out, "unknown option --frobnicate") || !strings.Contains(out, "--no-setup") {
			t.Fatalf("exit %d: %s", code, out)
		}
		if r.reqs.Load() != 0 {
			t.Fatal("downloaded")
		}
	})
}
