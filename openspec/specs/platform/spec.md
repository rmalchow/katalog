# platform Specification

## Purpose
TBD - created by archiving change platform-core. Update Purpose after archive.
## Requirements
### Requirement: Validated configuration
Each binary SHALL read its configuration only from `KATALOG_*` environment variables, treating an empty value as unset. It SHALL refuse to start, before listening, when a required variable is missing or any value cannot be parsed, and the error SHALL name every offending variable. `KATALOG_SECRETS_KEY`, when set, SHALL be the standard base64 encoding of exactly 32 bytes.

#### Scenario: Missing required variable
- **WHEN** the api starts without `KATALOG_DATABASE_URL`
- **THEN** it exits with a non-zero status and an error naming `KATALOG_DATABASE_URL`

#### Scenario: Several problems at once
- **WHEN** the api starts with `KATALOG_PROFILE=sass` and `KATALOG_MIGRATE=maybe`
- **THEN** the error names both `KATALOG_PROFILE` and `KATALOG_MIGRATE`

#### Scenario: Defaults apply
- **WHEN** the api starts with only `KATALOG_DATABASE_URL` set
- **THEN** it listens on `:8080`, applies migrations and uses the `selfhosted` profile

#### Scenario: Inconsistent AI configuration
- **WHEN** the api starts with `KATALOG_AI_PROVIDER=openai`, without `KATALOG_AI_BASE_URL`, and with `KATALOG_SECRETS_KEY=short`
- **THEN** it refuses to start with an error naming both `KATALOG_AI_BASE_URL` and `KATALOG_SECRETS_KEY`

### Requirement: Profiles choose defaults only
The system SHALL accept a deployment profile, `saas` or `selfhosted` (default `selfhosted`), that only determines default values. Every setting the profile influences SHALL remain individually configurable, and no behaviour SHALL branch on the profile itself.

#### Scenario: Profile default
- **WHEN** the profile is `saas` and self-signup is not configured
- **THEN** self-signup defaults to enabled

#### Scenario: Explicit setting overrides profile
- **WHEN** the profile is `selfhosted` and self-signup is explicitly enabled
- **THEN** self-signup is enabled

### Requirement: Persistence conventions
Persistent entities SHALL be stored in PostgreSQL with UUIDv7 primary keys assigned by the application, and the schema SHALL change only through versioned SQL migrations.

#### Scenario: New entity receives a UUID
- **WHEN** an entity is created without an ID
- **THEN** it is stored with a newly generated version 7 UUID

#### Scenario: Given ID is kept
- **WHEN** an entity is created with an ID already set
- **THEN** it is stored with that ID

### Requirement: Migrations at startup
The api SHALL apply pending migrations at startup, before it listens, serialised across processes by a database lock, unless migrations are disabled by configuration.

#### Scenario: Fresh database
- **WHEN** the api starts against an empty database
- **THEN** all migrations are applied before it answers any request

#### Scenario: Migrations disabled
- **WHEN** `KATALOG_MIGRATE=false` and pending migrations exist
- **THEN** the api does not apply them

### Requirement: Instance settings
The system SHALL keep runtime-changeable instance settings in a single database record, create that record from configuration when it does not exist, and otherwise leave it unchanged at startup. It SHALL expose the public part without authentication, together with the CLI install hint from configuration, the version of the CLI the instance currently serves and the URL of its install script, both null when it serves none, and the public URL and the admin URL, which is the public URL followed by `/admin`. The public part SHALL also carry `stats` with `learners`, the number of active accounts when it is at least 50 and null otherwise; the count MAY be up to five minutes old, and a failure to count SHALL yield null without failing the request. The public part SHALL also carry `ai`, the AI disclosure defined by the ai-provider capability. Admins SHALL be able to read all instance settings and change the instance name, password authentication, self-signup, the legal links and the default profile visibility, with changes taking effect for subsequent requests; the AI settings SHALL be read and changed as the ai-provider capability defines. Self-signup SHALL NOT be enabled while password authentication is disabled, and a change that would produce that state SHALL be rejected with status 400 and code `invalid_settings`. A change that disables password authentication while no active admin has an OIDC identity SHALL be rejected with status 409 and code `last_sign_in_method`. Secrets SHALL NOT be stored as instance settings, except the AI provider key, which SHALL be stored only encrypted and never be readable.

#### Scenario: First start seeds settings
- **WHEN** the api starts with `KATALOG_INSTANCE_NAME=Dojo` and no instance settings exist
- **THEN** the stored instance name is `Dojo` and unset values take their defaults

#### Scenario: Later start keeps stored settings
- **WHEN** instance settings exist and configuration specifies a different value
- **THEN** the stored value is kept

#### Scenario: Concurrent first start
- **WHEN** two processes seed instance settings at the same time
- **THEN** exactly one record exists afterwards

#### Scenario: Self-signup without password authentication
- **WHEN** configuration explicitly enables self-signup and disables password authentication
- **THEN** the api refuses to start with an error naming `KATALOG_SELF_SIGNUP`

#### Scenario: Public instance information
- **WHEN** an anonymous client requests `GET /api/v1/instance`
- **THEN** it receives status 200 with the instance name, whether password authentication and self-signup are enabled, the legal links, `cliInstall`, `cliVersion`, `installScript`, `urls` with `public` and `admin`, `stats` and `ai`

#### Scenario: Learner count
- **WHEN** 142 accounts are active and an anonymous client requests `GET /api/v1/instance`
- **THEN** the response has `stats.learners` 142

#### Scenario: Few learners
- **WHEN** 49 accounts are active and 3 are disabled
- **THEN** `GET /api/v1/instance` has `stats.learners` `null`

#### Scenario: Count is cached
- **WHEN** `GET /api/v1/instance` reported `stats.learners` 50 and another account is activated a minute later
- **THEN** requests within five minutes of the first may still report 50

#### Scenario: CLI install hint
- **WHEN** the api runs with `KATALOG_CLI_INSTALL=brew install katalog`
- **THEN** `GET /api/v1/instance` has `cliInstall` `brew install katalog`

#### Scenario: Served CLI
- **WHEN** the api on `https://www.katalog.acmealias.org` has a current CLI build `dev-20261125T101200-a1b2c3d`
- **THEN** `GET /api/v1/instance` has `cliVersion` `dev-20261125T101200-a1b2c3d` and `installScript` `https://www.katalog.acmealias.org/install.sh`

#### Scenario: No CLI served
- **WHEN** the directory named by `KATALOG_DOWNLOADS_DIR` holds no current build
- **THEN** `GET /api/v1/instance` has `cliVersion` `null` and `installScript` `null`

#### Scenario: Admin URL
- **WHEN** the public URL is `https://www.katalog.acmealias.org`
- **THEN** `GET /api/v1/instance` has `urls.public` `https://www.katalog.acmealias.org` and `urls.admin` `https://www.katalog.acmealias.org/admin`

#### Scenario: Admin reads settings
- **WHEN** an admin requests `GET /api/v1/admin/instance`
- **THEN** the response contains the name, password authentication, self-signup, legal links and default profile visibility

#### Scenario: Admin renames the instance
- **WHEN** an admin patches `/api/v1/admin/instance` with `{"name":"Dojo"}`
- **THEN** the response has name `Dojo` and a following anonymous `GET /api/v1/instance` has name `Dojo`

#### Scenario: Self-signup enabled without password authentication
- **WHEN** password authentication is disabled and an admin patches `{"selfSignup":true}`
- **THEN** the request is rejected with status 400 and code `invalid_settings` and nothing changes

#### Scenario: Admins would be locked out
- **WHEN** no active admin has an OIDC identity and an admin patches `{"passwordAuth":false,"selfSignup":false}`
- **THEN** the request is rejected with status 409 and code `last_sign_in_method`

#### Scenario: Password authentication turned off safely
- **WHEN** an active admin has an OIDC identity and an admin patches `{"passwordAuth":false,"selfSignup":false}`
- **THEN** the response has status 200 and password sign-in is refused with code `password_auth_disabled` afterwards

#### Scenario: Invalid legal link
- **WHEN** an admin patches `{"legal":{"imprint":"ftp://example.org"}}`
- **THEN** the request is rejected with status 400 and code `bad_request`

### Requirement: API conventions
The HTTP API SHALL be served under the prefix `/api/v1` with JSON bodies and `camelCase` field names. It SHALL reject a request body that contains unknown fields, more than one JSON value, or more than 1 MiB. Every error response SHALL be a JSON envelope `{"error": {"code", "message"}}` where `code` is a stable machine-readable string.

#### Scenario: Unknown route
- **WHEN** a client requests an unknown path under `/api/v1/`
- **THEN** it receives status 404 with an error envelope whose code is `not_found`

#### Scenario: Unknown field
- **WHEN** a client sends a JSON body containing a field the endpoint does not define
- **THEN** it receives status 400 with an error envelope whose code is `bad_request`

#### Scenario: Internal failure
- **WHEN** a handler fails for a reason the client cannot fix
- **THEN** it receives status 500 with an error envelope whose code is `internal` and whose message reveals no internal detail

### Requirement: Health probes
Every binary SHALL answer `GET /livez` with 200 unconditionally and `GET /readyz` with 200 only while every dependency it needs is reachable, otherwise 503.

#### Scenario: Database down
- **WHEN** the api cannot reach its database
- **THEN** `/readyz` returns 503 and `/livez` returns 200

#### Scenario: Binary without dependencies
- **WHEN** the mcp binary is running
- **THEN** `/readyz` returns 200

### Requirement: Instance settings history
Every change of instance settings, through any endpoint, SHALL be recorded in the transaction of the change with its time, the acting admin and, per changed field, the field and its old and new value; for the AI provider key only its last four characters or null SHALL be recorded. A change that alters no value SHALL record nothing. Admins SHALL list the entries newest first with `GET /api/v1/admin/instance/history`, filtered by `area` `ai` or `instance` and paged by `offset` and `limit`.

#### Scenario: Rename recorded
- **WHEN** `alice` patches `/api/v1/admin/instance` with `{"name":"Dojo"}` while the name is `Katalog`
- **THEN** the history's newest entry is by `alice` with the change `{"field":"name","old":"Katalog","new":"Dojo"}`

#### Scenario: Key replaced
- **WHEN** `alice` replaces the AI key ending `1a2b` with one ending `4f2a`
- **THEN** the entry has the change `{"field":"ai.apiKey","old":"…1a2b","new":"…4f2a"}` and contains neither key

#### Scenario: AI area
- **WHEN** an admin requests `GET /api/v1/admin/instance/history?area=ai`
- **THEN** only entries changing at least one `ai.` field are listed

