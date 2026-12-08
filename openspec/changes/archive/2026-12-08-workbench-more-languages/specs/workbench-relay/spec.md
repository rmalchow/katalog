## MODIFIED Requirements

### Requirement: Egress policy
A stream SHALL be opened only to port 443 of a host name matching the configured allowlist `KATALOG_RELAY_EGRESS`, whose entries are host names or `*.`-prefixed suffixes, and only when every resolved address is public; loopback, private, link-local, shared, benchmarking, multicast and unspecified addresses SHALL be refused. The relay SHALL connect to an address it checked. A refused stream SHALL be closed with Wisp reason `0x48`. Without `KATALOG_RELAY_EGRESS` the allowlist SHALL be the documented default for Claude Code, the Go module proxy, the Alpine package mirror and the package registries of PyPI, Maven Central, npm and crates.io.

#### Scenario: Allowed host
- **WHEN** the guest connects to `api.anthropic.com` port 443
- **THEN** the relay opens a TCP connection to an address of `api.anthropic.com` and relays the bytes

#### Scenario: Host not listed
- **WHEN** the guest connects to `example.org` port 443
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Private address
- **WHEN** an allowlisted name resolves to `10.0.0.5`
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Other port
- **WHEN** the guest connects to `api.anthropic.com` port 80
- **THEN** the stream is closed with reason `0x48`

#### Scenario: Crate registry
- **WHEN** the guest connects to `static.crates.io` port 443 without `KATALOG_RELAY_EGRESS` set
- **THEN** the relay opens the stream
