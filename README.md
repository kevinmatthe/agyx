# agyx

A local Google Antigravity **ACP** account Profile switcher written in Go.
Single standalone binary; no Python, Go compiler or third-party runtime needed
for installation. Linux and macOS, amd64 and arm64. Independent project, not a
Google product.

It only switches local account aliases. It does **not** aggregate quotas, pool
subscriptions, share accounts, rotate accounts automatically, or combine account
benefits. Ordinary TUI isolation is unverified and explicitly refused.

## Install

Install the fixed **v0.2.1** release into `$HOME/.local/bin`:

```sh
curl -fsSL https://github.com/kevinmatthe/agyx/releases/download/v0.2.1/install.sh | sh
```

Or inspect before execution:

```sh
curl -fsSL https://github.com/kevinmatthe/agyx/releases/download/v0.2.1/install.sh -o install.sh
sh install.sh
```

The script detects Linux/macOS and amd64/arm64, downloads the corresponding
fixed-version archive, verifies its SHA256 against `checksums.txt`, checks archive
contents, and installs without sudo. It never runs agy or OAuth. Requires curl,
tar, and sha256sum or shasum. Override destination with `BIN_DIR=/absolute/bin`
or `PREFIX=/absolute/prefix` (installs into PREFIX/bin). Ensure the directory is
in PATH. The script itself and checksums trust GitHub HTTPS and this release;
checksums detect corrupted downloads, not a compromised publisher. Symlink
binary destinations are refused. Existing regular binaries are replaced atomically.

```sh
agyx version
agyx help
```

Build from source with Go 1.22+:

```sh
CGO_ENABLED=0 go build -trimpath -o agyx .
```

## Commands

A trusted official `agy` must be installed separately. Use non-identifying aliases:

```sh
agyx add personal
agyx add work
agyx use personal
agyx reauth              # official agy acp --login, fresh empty storage
agyx list
agyx status
agyx run                 # selected profile, ACP stdio
agyx run work            # explicit profile, does not change selection
agyx reauth work
agyx use work
agyx rollback            # previous selection
agyx rollback personal   # previous successful data generation
```

`select` remains an alias for `use`. `run --mode acp` is accepted;
`run --mode tui` is refused before store access. Global flags precede commands:

```sh
agyx --root /absolute/private-parent/store --agy /absolute/path/to/agy reauth work
```

Default store: `$HOME/.agyx`; parent must exist. The Go implementation retains
v1 `state.json` compatibility with the historical Python implementation, which
was removed from the current source tree (available in Git history).

`add` creates an unauthenticated Profile; `reauth` handles first login too.
`status`/`list` show aliases, selection, generation IDs and an agyx authentication
flag. This only means official login returned exit zero; it proves neither token
validity, account identity, scopes nor quota. agyx never parses those fields.

`run` is an ACP server for an ACP-compatible editor/client, not a chat TUI.
The child runs in a private working directory. Project access is managed by the
ACP client/official agent; arbitrary flags and project-path passthrough are not
implemented because they could override isolation parameters.

## Storage, safety and rollback

Each Profile isolates HOME, Gemini data (`--gemini-dir`), App data
(`--app-data-dir`), CLI data under HOME/.gemini/antigravity-cli, all XDG directories,
TMPDIR and working directory. Child environment retains only PATH and terminal/
locale variables; ambient credential/API-key/proxy variables are omitted.

`run` copies only that Profile's published generation to private staging;
`reauth` starts empty. Successful exit, tree validation and fsync publish the
new generation with an atomic state replace. Failure retains old pointers;
safe failed staging is deleted, unsafe/orphan staging is retained unselected
for owner recovery. Disk errors after replace can leave publication visible:
inspect status before retrying. Rollback switches selection or swaps successful
generations. It cannot undo server-side actions or revoked OAuth grants. Older
credential generations remain on disk; this release does not auto-prune/export.

Directories require current UID and exactly 0700, files exactly 0600 with a
single hard link. Symlinks, hard links, nonregular files, unsafe ancestors and
incorrect permissions are rejected. Permissions are not silently repaired.
Global and account exclusive flock locks serialize operations; child inherits
locks so terminating the wrapper does not permit a second wrapper while the
child holds them. One dedicated store per installation is recommended; separate
stores/direct agy invocations are outside this locking scheme. State updates use
exclusive private temporary files, fsync and atomic rename.

agyx never reads/replaces ambient `$HOME/.gemini`, and rejects a store inside or
containing that directory before inspecting it. No browser Cookie import and no
existing default-auth import. No persistent logs; wrapper errors omit external
exception data and credentials. Official OAuth/ACP stdio is passed through
unchanged and **is not redacted**; do not record/share those transcripts.

No encryption at rest: use trusted storage and OS disk encryption. This is not
an OS sandbox. Root or same-UID processes can bypass locks/race checks/read files;
a malicious binary, browser, keychain or explicit agent file tools are outside
its boundary. `--agy`/PATH must identify a trusted official binary.

## OAuth and verification limits

Login/reauth exclusively invokes:

```text
agy acp --gemini-dir <private-home>/.gemini --app-data-dir <private-data>/app --login
```

No custom OAuth, copied browser Cookies, scope requests or bypass of consent,
revocation, Google account policy, subscription or rate limits. Browser account
selection is outside Profile storage; confirm the official login UI's account.

Prior user investigation reported agy 1.5.27 and these official ACP parameters.
**Real agy keychain/scope/session end-to-end isolation has not been verified.**
Tests prove wrapper path/environment separation using fake agy; they do not prove
an unexecuted real client's external credential backends. Ordinary TUI remains
disabled. The product reference https://antigravity.google/ identifies Google
Antigravity; it is not new CLI-flag evidence.

## Development and releases

```sh
go test -race -count=1 ./...
go vet ./...
sh scripts/build-release.sh /absolute/external/output
```

Standard-library tests use fake agy, synthetic markers and temporary HOME/XDG.
Default-directory guards, permissions, locks, atomic failures, rollback and
installer corruption tests require no real credentials. GitHub Actions runs tests
on Linux/macOS and builds CGO-free linux/darwin amd64/arm64 archives. See Actions
for actual hosted outcomes and [VERIFICATION.md](VERIFICATION.md) for evidence.

Public repository: https://github.com/kevinmatthe/agyx . MIT: [LICENSE](LICENSE).

## macOS Keychain fix in v0.2.1

v0.2.0 could ask for an unavailable login Keychain under the private HOME.
v0.2.1 keeps HOME private and explicitly sets
`AGY_CLI_FORCE_FILE_TOKEN_STORAGE=1` for every Linux/macOS child. The supported
client's primary CLI token backend uses files instead of the system Keychain.
`ANTIGRAVITY_GEMINI_DIR` and `ANTIGRAVITY_APP_DATA_DIR` are explicitly set to the
same Profile paths as the official ACP flags. No fake DBUS or real-HOME fallback.

Before launching, agyx checks the actual executable for known backend markers.
Unknown/missing-support builds are refused with a file-backend diagnostic; use
an official client with this support (statically investigated: 1.5.27), and point
`--agy` directly at its binary. This guard cannot prove future semantics or binary
identity. [Static evidence and exact values](docs/file-token-backend.md).

Tokens are plaintext files protected by 0700/0600. Same-UID/root access remains
possible. No credentials are copied from Keychain; if prior login failed, run
`agyx reauth <alias>` to let **official agy** perform first OAuth consent/login.
The patch's real macOS OAuth flow has not been exercised. Separate plugin
credential stores and complete keychain/scope/session behavior remain outside
this verification; report any remaining prompt without sharing secrets.
