# v0.2.0 Go delivery verification

The Python implementation was removed from the current source tree and retained
only in Git history. Go standard library, no third-party modules or runtime.
State format v1 is preserved. Commands: add/list/use (select alias)/run/status/
rollback/reauth/version/help. ACP-only and no benefit aggregation.

Tests: `go test -race -count=1 ./...`; core and fake shell agy integration use
only synthetic markers and temporary HOME/XDG. Scenarios include separate
Profiles, empty reauth, failed login/run, generation/selection rollback, bad
permissions, UID, symlink/hardlink/ancestor links, corrupt state, failed atomic
rename, locks inherited after wrapper kill, and default directory guards.
Installer tests exercise successful SHA256 install, PREFIX, corruption, missing
checksum, unexpected archive entries and symlink destination refusal.

The default directory access guard instruments the wrapper's metadata boundary
before filesystem traversal. Fake agy writes only the explicit private paths;
ambient Gemini remains absent. This is not evidence about real agy, keychain,
scopes, browser or external credential backend isolation, which remains unverified.
No real credentials, scopes, emails, browser Cookies or default authentication
files were read or tested.

Skill Step1 prepare ran offline under temporary HOME; utree was unavailable.
Steps2–4 identified Go package and installer targets and checked implementation
before generating tests. Step5 first core test round passed. Step6 coverage is
reported from Go tooling; no CI threshold required. Step7 uses this report when
utree flush is unavailable. Temporary build/coverage/release staging stays outside
Git. License MIT. Release assets are four standalone binary tar.gz archives,
checksums.txt and install.sh. Installer fixed to v0.2.0, HTTPS, no sudo/OAuth.

Actual local tests, CI, Release asset checks and installation results are supplied
in the delivery evidence report after publication. Presence of workflow/build
scripts alone does not establish CI or Release success.

## v0.2.1 primary-token Keychain fix

Read-only static disassembly established the precise force-file switch and its
connection to CLI composite storage; see docs/file-token-backend.md. No real agy,
OAuth/logout or credentials executed/read. Both OS children inject `=1` and
matching Gemini/App data variables, never ambient HOME/DBUS/SSH agent values.
Fake agy asserts this in all flows; unsupported/partial/missing executables fail
before staging and keep the old state. Cross-buffer marker detection is tested.
First local regression run: go test -race -count=1 ./... and go vet ./... passed.
Real Mac login remains untested; primary backend static evidence is not a full
claim about all plugin keychains. v0.2.0 is preserved; v0.2.1 uses new assets.
