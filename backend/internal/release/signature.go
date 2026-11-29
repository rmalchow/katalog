package release

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// Size caps applied before anything is verified, so a hostile server cannot make a reader read
// without end (design.md Decision 3).
const (
	MaxManifestSize  = 64 << 10
	MaxSignatureSize = 4 << 10
)

var keyIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)

// ValidKeyID reports whether id may name a key: lowercase letters, digits and dashes, up to 63.
func ValidKeyID(id string) bool { return keyIDRe.MatchString(id) }

// PublicKey is a trusted Ed25519 public key and the id signature lines name it by.
type PublicKey struct {
	ID  string
	Key ed25519.PublicKey
}

// ParsePublicKeyFile parses a committed <id>.pub file: lines starting with # and blank lines are
// ignored, and exactly one line of standard base64 must decode to the 32 raw key bytes.
func ParsePublicKeyFile(id string, b []byte) (PublicKey, error) {
	if !ValidKeyID(id) {
		return PublicKey{}, fmt.Errorf("release: %q is not a key id", id)
	}
	var keyLine string
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if keyLine != "" {
			return PublicKey{}, fmt.Errorf("release: key %s: more than one key line", id)
		}
		keyLine = l
	}
	if keyLine == "" {
		return PublicKey{}, fmt.Errorf("release: key %s: no key line", id)
	}
	k, err := decodeKey(keyLine)
	if err != nil {
		return PublicKey{}, fmt.Errorf("release: key %s: %w", id, err)
	}
	return PublicKey{ID: id, Key: k}, nil
}

// ParseDevKey parses "<id>:<base64 public key>", the value katalog-dist devkey prints and dev
// builds receive through the linker.
func ParseDevKey(s string) (PublicKey, error) {
	id, enc, ok := strings.Cut(s, ":")
	if !ok || !ValidKeyID(id) {
		return PublicKey{}, fmt.Errorf("release: dev key %q is not <id>:<base64>", s)
	}
	k, err := decodeKey(enc)
	if err != nil {
		return PublicKey{}, fmt.Errorf("release: dev key %s: %w", id, err)
	}
	return PublicKey{ID: id, Key: k}, nil
}

func decodeKey(s string) (ed25519.PublicKey, error) {
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, errors.New("not base64")
	}
	if len(raw) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%d bytes, want %d", len(raw), ed25519.PublicKeySize)
	}
	return ed25519.PublicKey(raw), nil
}

// ErrTooLarge is returned by Verify when the manifest or the signature file exceeds its cap.
var ErrTooLarge = errors.New("release: manifest or signature file too large")

// VerifyError says no signature line verified with a trusted key. Found are the well-formed key
// ids in the signature file, Trusted the ids that were tried.
type VerifyError struct {
	Found, Trusted []string
}

func (e *VerifyError) Error() string {
	found, trusted := "no key", "no key"
	if len(e.Found) > 0 {
		found = strings.Join(e.Found, ", ")
	}
	if len(e.Trusted) > 0 {
		trusted = strings.Join(e.Trusted, ", ")
	}
	return fmt.Sprintf("signed by %s; this build trusts %s", found, trusted)
}

// sigLine is one well-formed line of a signature file.
type sigLine struct {
	keyID string
	sig   []byte
}

// parseSigLines returns the well-formed lines "<key id> <base64 of 64 bytes>"; blank lines,
// # comments and malformed lines are skipped.
func parseSigLines(b []byte) []sigLine {
	var out []sigLine
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		id, enc, ok := strings.Cut(l, " ")
		if !ok || !ValidKeyID(id) {
			continue
		}
		sig, err := base64.StdEncoding.DecodeString(strings.TrimSpace(enc))
		if err != nil || len(sig) != ed25519.SignatureSize {
			continue
		}
		out = append(out, sigLine{id, sig})
	}
	return out
}

// Verify checks the exact bytes of manifest against the signature file sig: it returns the id of
// the first line whose key is trusted and whose signature verifies. Lines with unknown ids,
// malformed lines and failing signatures are skipped; when none verifies the error is a
// *VerifyError. Parse the manifest only after Verify succeeded.
func Verify(manifest, sig []byte, trusted []PublicKey) (string, error) {
	if len(manifest) > MaxManifestSize || len(sig) > MaxSignatureSize {
		return "", ErrTooLarge
	}
	byID := map[string]ed25519.PublicKey{}
	ve := &VerifyError{}
	for _, k := range trusted {
		byID[k.ID] = k.Key
		ve.Trusted = append(ve.Trusted, k.ID)
	}
	for _, l := range parseSigLines(sig) {
		ve.Found = appendOnce(ve.Found, l.keyID)
		if k, ok := byID[l.keyID]; ok && ed25519.Verify(k, manifest, l.sig) {
			return l.keyID, nil
		}
	}
	return "", ve
}

func appendOnce(s []string, v string) []string {
	for _, x := range s {
		if x == v {
			return s
		}
	}
	return append(s, v)
}

// SignLine returns the signature line "<id> <base64>" (no newline) for manifest. Only katalog-dist
// devsign and tests call it; official releases are signed outside this repository with openssl
// (design.md Decision 8).
func SignLine(id string, priv ed25519.PrivateKey, manifest []byte) string {
	return id + " " + base64.StdEncoding.EncodeToString(ed25519.Sign(priv, manifest))
}
