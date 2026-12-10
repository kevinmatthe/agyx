# agyx

`agyx` is a Linux local profile switcher for the **Google Antigravity CLI ACP
command**. Each alias has separate storage. Selecting an alias changes only
agyx metadata. It does not aggregate quotas, share accounts, pool subscriptions,
rotate accounts automatically, or combine account benefits.

Version 0.1.0 supports ACP only. Ordinary TUI directory isolation has not been
verified; `run --mode tui` fails before creating the store or starting agy.
This is an independent project, not a Google product.

## Install

Requirements: Linux, Python 3.9+, and a trusted official `agy` installation.
There are no third-party runtime or test dependencies.

Run from the source checkout:

```sh
python3 /absolute/path/to/agyx.py --help
```

Install a standalone executable without pip or network access:

```sh
mkdir -p "$HOME/.local/bin"
install -m 0755 agyx.py "$HOME/.local/bin/agyx"
# Ensure ~/.local/bin is in PATH; python3 must be available.
agyx --version
```

Alternatively, `python3 -m pip install .` installs the console entry point.
Pip may need setuptools as a build dependency; this is not a runtime dependency.

## Commands

Use non-identifying aliases rather than email addresses:

```sh
agyx add personal
agyx add work
agyx select personal
agyx reauth              # official agy acp --login; starts with empty storage
agyx list
agyx status
agyx run                 # ACP stdio, selected profile
agyx run work            # explicit profile; does not change selection
agyx reauth work
agyx select work
agyx rollback            # switch back to previous selection
agyx rollback personal   # restore previous successful data generation
```

`add` creates an unauthenticated profile; use `reauth` for first login too.
`run` rejects unauthenticated profiles. `list` and `status` print aliases,
selection, generation IDs and an agyx authentication flag. That flag means the
official login command exited successfully; it does **not** prove token
validity, scope, account identity or remaining quota. agyx never parses these.

`run` launches an ACP stdio process, intended to be used by an ACP-compatible
editor/client. It is not an interactive chat TUI. For an editor's ACP server
command, use `agyx run personal` with an absolute executable path if needed.
The child's working directory is private, not the caller's project directory.
Project access must be managed by the ACP client/official agent. This release
does not add project-path passthrough or forward arbitrary agy flags, to avoid
allowing callers to override isolation parameters.

Global options precede the command:

```sh
agyx --root /absolute/private-parent/agyx-store --agy /absolute/path/to/agy reauth work
```

The store defaults to `$HOME/.agyx`. Its parent must already exist. Do not use
an existing directory containing unrelated files. Profiles are local to the
chosen store; using a different `--root` creates another independent store.

## Storage and transactions

Each profile has immutable published generation names and a mutable staging
generation during a command:

```text
~/.agyx/
  .lock                    global exclusive lock
  state.json               atomic selection and generation pointers
  personal/
    .lock                  account exclusive lock
    <random-generation>/
      home/.gemini/antigravity-cli/   CLI default data under isolated HOME
      home/.gemini/                  explicit --gemini-dir
      data/app/                      explicit --app-data-dir
      config/ cache/ runtime/ tmp/ work/
```

Every child receives a new HOME and all XDG directories, private TMPDIR and
working directory. Only PATH and terminal/locale variables are retained from
the caller. API keys, credential-location variables, proxy variables and other
ambient configuration are not passed through. `--agy` and PATH must identify a
trusted binary; agyx does not authenticate the binary itself.

`run` copies only its own previously published generation into a private staging
generation. `reauth` uses an empty staging generation, so a failed new login
cannot overwrite the existing login. Exit zero plus filesystem validation and
fsync publishes the new generation using an atomic state-file replace. Nonzero
exit deletes safe staging data and retains old state. Interruptions, unsafe
child output or uncertain disk errors may leave an orphan generation; it is
never selected automatically. If fsync fails after atomic replace, publication
may already be visible: inspect `status` before retrying. Power-loss recovery
depends on local filesystem fsync/rename guarantees.

`rollback` without an alias restores the previous selection. With an alias it
swaps current and previous successful generations (and their cached sessions).
The initial empty, unauthenticated generation is never a rollback target. Older
generations remain on disk, so retained credentials consume storage. This
release deliberately has no automatic pruning or credential export command.

## Security boundaries

- Store directories must be owned by the current UID and exactly 0700; regular
  files must be exactly 0600 with a single hard link. Newly created files use
  umask 077. Unsafe permissions are rejected, not silently repaired.
- Symlinks, nonregular files and hard links inside the store are rejected.
  Symlinked ancestors and non-sticky ancestors writable by others are rejected.
  Recursive validation occurs before commands, before copying, and after child
  exit. A child producing unsafe data stops publication and may cause later
  commands to fail until the owner manually recovers that private orphan.
- A global lock serializes all agyx operations, across profiles, while an
  account lock protects the selected account. Locks are inherited by the child
  so killing the wrapper alone does not permit another agyx command while that
  child runs. Use one dedicated store for all local account aliases. Separate
  stores and direct agy launches are outside this locking mechanism.
- State writes use a private exclusive temporary file, fsync, atomic replace
  and parent-directory fsync. Credential payloads are never parsed for status.
- agyx emits no persistent logs. Its error messages exclude external exception
  details, paths, credential contents and child arguments. **Official agy stdio
  is inherited unchanged** for OAuth/ACP; agyx cannot redact protocol bytes
  without breaking the protocol. Do not record or share login/ACP transcripts.
- agyx never reads or replaces the ambient `~/.gemini` directory, and rejects a
store located within it (or containing it) before inspecting it. It never imports existing
  default authentication or browser cookies.
- Files are not encrypted at rest. Use trusted local storage and OS disk
  encryption. Root or another process with the same UID can access credentials,
  modify files, race checks or bypass locks. This is not an OS sandbox and does
  not protect against a malicious binary, same-UID attacker, browser, keychain,
  externally shared credential backend or explicit agent tool access to files.

## OAuth and compatibility

Login and reauthentication call the official command only:

```text
agy acp --gemini-dir <private-home>/.gemini --app-data-dir <private-data>/app --login
```

agyx implements no OAuth flow, copies no browser cookies, requests no scopes,
and cannot bypass Google account policies, consent requirements, device checks,
revocation, rate limits or subscription rules. Browser login state itself is
outside profile storage; check the account offered by the official login UI.
Server policies determine whether a login can be reused or must be repeated.

The task's prior local investigation reported agy **1.5.27** and the ACP
`--login`, `--gemini-dir`, `--app-data-dir` options. This release uses that supplied
contract. It does not claim to have repeated the real-binary investigation or
performed a real login. Tests prove wrapper path/environment isolation with
fake agy, not the installed client's complete credential/cache behavior.
Actual scope/session storage, external credential backends, and future agy
versions require official-client validation by the user before relying on them.
Ordinary TUI remains disabled until its complete isolation is safely verified.

Official product reference: <https://antigravity.google/>. This link identifies
the product; it is not evidence for these CLI flags. The version/flag evidence
here is the user's prior investigation, not a freshly fetched public manual.

## Verification

```sh
python3 tools/check.py
```

This runs standard-library unit tests and subprocess integration tests under an
empty environment with temporary HOME/XDG. The only executed agent is a fake
agy created in a temporary directory. Synthetic auth markers, not real tokens,
scopes or emails, exercise independent storage, login, failed login, rollback,
permissions, symlink/hardlink refusal, locks, corrupt state and publication
failures. Audit hooks and stat/lstat guards reject ambient default auth access.
No installed agy is executed and no real auth directory is inspected.

See [VERIFICATION.md](VERIFICATION.md) for the actual results and limits.
The bundled GitHub Actions workflow runs the same credential-free suite on
Python 3.9, 3.11 and 3.13. It installs no Google client and needs no secrets.
These hosted runs are pending until the repository is published; their presence
is not a claim that GitHub CI has already passed.

## Publishing and license

MIT; see [LICENSE](LICENSE). The initial delivery is a local Git repository.
No remote, push or release is created until the user confirms GitHub repository
name and public/private visibility. There is no delivery PR yet.
