# Live release keys

The public keys that official (`katalog`, built without the `katalogdev` tag) CLI builds trust
when `katalog update` checks a release manifest. They are embedded at build time
(`backend/internal/cli/keys_live.go`); a dev build (`-tags katalogdev`, installed as `katalog-dev`)
embeds none of them.

- One file per key, `<key id>.pub`, e.g. `katalog-release-1.pub`. The file name without `.pub` is
  the key id that `manifest.json.sig` lines name. Ids match `^[a-z0-9][a-z0-9-]{0,62}$` and never
  start with `dev-`.
- Content: `#` comment lines (which key, created when, by whom), then one line of standard base64
  that decodes to the 32 raw Ed25519 public key bytes:

  ```
  # Katalog release key 1, created 2026-12-01 by the owner, offline.
  v2Xq8sC1v0m1bQ7p8JxJYb0B1c8kR3m5T0kq9Wn1d4E=
  ```

  From an OpenSSL key: `openssl pkey -in katalog-release-1.pem -pubout -outform DER | tail -c 32 | base64`.
- A malformed `.pub` file makes every official build panic at start, so a broken key never ships.

**Only public keys belong here.** A private release key never enters this repository, the
development stack (`development/`, `.env` files, dev containers) or any machine that runs
`development/dev`. Generating keys, signing releases, rotation and what to do about a stolen key:
`docs/development.md`, section "Release keys".

Until the first key is committed, official builds trust no key and `katalog update` says so.
