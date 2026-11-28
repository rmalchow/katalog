## ADDED Requirements

### Requirement: Uninstall script endpoint
`GET /uninstall.sh` SHALL return, as uncached plain text, a POSIX shell script rendered with the public URL, validated and quoted as for the install script. It SHALL be served whether or not a CLI build is current. The development stack and the deployment's routing SHALL send `/uninstall.sh` on the www host to the api, as they do `/install.sh`.

#### Scenario: Rendered uninstall script
- **WHEN** a client requests `GET /uninstall.sh` on `https://www.katalog.acmealias.org`
- **THEN** it receives status 200 with `Content-Type: text/plain; charset=utf-8` and a script naming `https://www.katalog.acmealias.org`

#### Scenario: No build
- **WHEN** `katalog/current` does not exist and a client requests `GET /uninstall.sh`
- **THEN** it receives status 200 with the script

### Requirement: Uninstall script behaviour
The uninstall script SHALL run nothing before it has been received completely, SHALL never read from the terminal or standard input, never use elevated privileges, and SHALL print every step it takes. It SHALL undo, in this order, what the install script and the client changed outside workspaces:

1. run `katalog logout --instance <url>` for every instance in the client's credentials file, continuing when a logout fails;
2. remove the global git config's credential helper entries naming `katalog git-credential`, keeping other values of the same key;
3. remove from shell startup files the lines the install script added, recognised by its marker;
4. remove the client's own files from its configuration directory, resolved as the client resolves it, and the directory only when nothing else is left in it;
5. remove the `katalog` binary in the install script's install directory and the one found on `PATH`, each only when it answers `version` as the client does.

It SHALL never touch workspace or attempt folders and SHALL say so, naming where they usually are. `--keep-config` SHALL limit it to step 5 and name what was kept; `--dry-run` SHALL print every step it would take and change nothing. Any other argument SHALL end it with exit status 2 and the usage. A step that cannot be done SHALL make the exit status non-zero after all other steps ran.

#### Scenario: Full uninstall
- **WHEN** a user logged in to two instances, with `katalog setup` run for both and the installer's PATH line in `~/.bashrc`, runs `curl -fsSL https://www.katalog.acmealias.org/uninstall.sh | sh`
- **THEN** `katalog logout` ran for both instances, the global git config names `katalog` nowhere and keeps its other entries, `~/.bashrc` keeps every other line, `~/.config/katalog` and `~/.local/bin/katalog` are gone, and the output says the workspaces were not touched

#### Scenario: Dry run
- **WHEN** the user runs it with `sh -s -- --dry-run`
- **THEN** every step is printed with "Would" and no file, git setting or login changes

#### Scenario: Keep configuration
- **WHEN** the user runs it with `sh -s -- --keep-config`
- **THEN** only the binaries are removed and no logout runs

#### Scenario: Shared configuration directory
- **WHEN** `KATALOG_CONFIG_DIR` names a directory that also holds other files
- **THEN** only `credentials.json` and the client's lock and temporary files are removed and the directory is kept

#### Scenario: Offline
- **WHEN** the instance cannot be reached during `katalog logout`
- **THEN** the script continues and removes the login locally

#### Scenario: Truncated uninstall download
- **WHEN** the script is cut off before its last line
- **THEN** no command of it runs
