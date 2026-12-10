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
