# Local delivery verification

Date: 2026-12-10. Environment: Linux local workspace, Python standard library.
No deployment and no real Google login were performed.

## Acceptance evidence

| Criterion | Result | Evidence and limit |
| --- | --- | --- |
| Add/list/select/run/status/rollback/reauth | Met for ACP | `agyx.py`, `tests/test_agyx.py`; both direct function and subprocess CLI tests |
| Isolated authentication/scope/cache/session storage | Partially verified; not established end-to-end | Separate HOME, Gemini, App data, CLI data, all XDG, TMPDIR and cwd. Synthetic per-profile markers validated. Scope/token contents never inspected. Real-client keychain/browser/backend isolation not established; no full isolation claim. |
| No account benefit aggregation | Met | Single process per store, explicit alias selection; no quota lookup, pooling, auto-rotation or sharing implementation |
| Permissions/locks/atomic update/failure rollback | Met under documented local threat model | UID and 0700/0600, no symlink/hardlink, inherited global/account locks, fsync+replace, injected failure and child termination tests |
| Log redaction | Met for agyx-owned errors | No persistent logs; corrupt state and exception details redacted. Official OAuth/ACP stdio is passed through; it is not claimed to be redacted. |
| Unit and credential-free integration tests | Met | `python3 tools/check.py`: 24 tests, all passed, exit 0. Only temporary fake agy executed. |
| No default auth directory access | Met for tested wrapper/fake paths | Python audit hooks plus stat/lstat guards; synthetic ambient `.gemini` remains absent. Does not prove an unexecuted real client's behavior. |
| README installation/usage/security/OAuth limits | Met | `README.md`; standalone install and optional pip; ACP-only restriction and all limits explicit |
| GitHub publish after name/visibility confirmation | Met | User confirmed public `agyx`; published at https://github.com/kevinmatthe/agyx with default branch `main`. No tagged release or PR. |
| Ordinary TUI support | Removed from this release | `run --mode tui` fails before store creation, covered by tests; no verified isolation contract |

## Test scope and defect analysis

The generated module is `agyx.py` (untracked new source at analysis time).
Targets are validation (`name_check`, `check`, `tree_check`, `Store.validate`),
directory setup, locks, atomic publication, `Store.add/select/rollback/execute`,
and command dispatch. Source and its direct callers were examined before tests.
Two issues were corrected before generation: reject a custom root beneath the
ambient Gemini directory before lstat; sync added profile data before publishing.
The resulting test target had no unresolved static defect entries.

24 test methods cover nominal behavior, invalid aliases/missing history,
authentication isolation, reauth starting empty, nonzero child exits,
generation and selection rollback, incorrect mode/UID, symlink/hardlink/ancestor
links, unsafe child outputs, unavailable binary, corruption/traversal, failed
fsync/replace and concurrent locks. A subprocess test kills the wrapper while
fake agy runs and checks that inherited locks still block a second command.

Round 1: `python3 tools/check.py`, 20 tests, 19 pass, 1 fixture failure.
The intended 0755 fixture was made 0700 by umask 077; explicitly chmodded the
fixture rather than changing production behavior or weakening assertions.
Round 2: same command, 24/24 pass (1.624 seconds test-run time), exit 0.
All-pass review checked that assertions validate intended behavior.
Final verification after extending the default-directory rejection to ancestor
stores: 24/24 pass (1.721 seconds), exit 0. AST syntax validation and standalone
`install -m 0755` smoke checks passed under temporary HOME with version/help,
add/select/status commands; temporary default Gemini directory remained absent.
`git diff --check` passed; `git remote -v` had no output.

Continuation audit on 2026-12-10: Python 3.11.10, same command, 24/24 tests
passed in 1.783 seconds, exit 0. The current worktree and stored decisions were
read again. Added `.github/workflows/tests.yml` for Python 3.9/3.11/3.13 on
Ubuntu; it invokes `tools/check.py`, installs no real agy, requires no credentials
and gives Actions only read access. Hosted CI has not executed because no remote
repository has been created. Local syntax/whitespace checks do not establish
hosted matrix success. Repository name and visibility are still unconfirmed.

Coverage gate skipped: no requested threshold/CI policy and no flux execution
source. No coverage percentage is claimed. Skill preparation was run with a
temporary HOME and disabled network download; `utree` was unavailable. Its
required flush invocation was attempted and returned 127 (missing executable).
The project test runner and this report provide local evidence independently.

## Sources and missing evidence

- Current user task supplies the previous local result: agy 1.5.27, executable
  `$HOME/.local/bin/agy`, official ACP options `--login`,
  `--gemini-dir`, `--app-data-dir`. The executable was not run this round.
- Persona `todo_decisions {}` preserved the original investigation brief; its
  initial result showed no recorded decisions and an empty workspace.
- No public CLI flag manual was fetched this round, so no fresh
  public-document compatibility claim is made.
- No real token, browser cookie, scope or email was read, copied or printed.
- No external issue/PR exists. GitHub release, actual OAuth authentication,
  real-client filesystem tracing are absent. Publication was subsequently
  authorized and completed; see the publication update below.

## Publication update

User confirmed repository name `agyx` and public visibility. Repository:
https://github.com/kevinmatthe/agyx . GitHub detects MIT License; default branch
is `main`. Unauthenticated repository HTML and raw README returned HTTP 200.
Unauthenticated API hit its rate limit (403); authenticated API confirmed public
visibility and matching local/remote commit. All reachable commit contents were
scanned for credential/email patterns with no findings; only synthetic fixtures
are included. Git author metadata uses a generic project noreply address.

Final pre-publication local run: 24/24 tests passed in 1.802s. First hosted run
https://github.com/kevinmatthe/agyx/actions/runs/48493119157 passed Python 3.11
and 3.13; Python 3.9 setup failed because Ubuntu 26.04 did not provide it.
The workflow now pins Ubuntu 22.04 to preserve Python 3.9 coverage. Hosted
results must be checked for the new commit; no real agy or credentials are used.

## Recovery

Nonzero child exit retains published pointers. After an interruption or disk
error inspect `status`; orphan generations remain unselected. Permission/type
errors fail closed and are not repaired automatically. Inspect only the private
store under your own control; do not export or print credential files. Older
generations hold prior credentials, and user revocation still applies to them.
Rollback changes local pointers; it does not undo server-side OAuth revocation
or account-side effects of an ACP session.
