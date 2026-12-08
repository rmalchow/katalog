## 1. Layers

- [x] 1.1 `vm/apk-layer.sh`: Alpine packages onto a copy of the base, new files under `root/`, install scripts refused unless named
- [x] 1.2 `rust` layer: rust, cargo, rustfmt, rust-clippy
- [x] 1.3 `sql` layer: postgresql18, postgresql18-client, sqlite, `/usr/bin` links, `katalog-pg`
- [x] 1.4 `kotlin` layer: Kotlin compiler pinned in `vm/pins.sh`
- [x] 1.5 `vm/provides` and `vm/pack.sh`: provides for the three layers, optional `requires` (kotlin → java)

## 2. Relay

- [x] 2.1 `crates.io`, `index.crates.io`, `static.crates.io` in `DefaultEgress`, test and `deployment/README.md`

## 3. Verification

- [x] 3.1 `vm/test.sh`: rust sample `cargo test` cold and warm, `katalog-pg` + `psql` query, `kotlinc` + `java -jar`
- [x] 3.2 Timings and sizes in `vm/README.md` and this design
- [x] 3.3 Rebuilt, tested, served on the dev stack
