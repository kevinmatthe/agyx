# File-token backend evidence (v0.2.1)

Read-only static inspection of the locally installed official agy executable,
reported by the prior investigation as 1.5.27. No real agy execution, login,
logout, token read, or auth-directory access was used for this investigation.
Executable SHA256:
`fc82b2d1a2bd7e70eca6aca6e77094cc05026be44ded2de33019f5cb5749ae10`.
This evidence is for the inspected Linux build, not a runtime Mac OAuth test.

Go function names were recovered using standard `debug/elf` and `debug/gosym`
from the embedded Go pclntab in `.lrodata`. Go function offsets require the text
base `0x8d23080` to obtain ELF instruction addresses. ELF virtual addresses equal
file offsets for the inspected regions. These are code/string bytes, not secrets.

| Function/evidence | Go offset | ELF address / interpretation |
| --- | --- | --- |
| `codeassistclient.forceFileFromEnv` | `0x2460f40` | `0xb183fc0` |
| `os.Getenv` | `0x117fc0` | `0x8e3b040` |
| `strings.TrimSpace` | `0x14a1e0` | `0x8e6d260` |
| `strings.EqualFold` | `0x14ad60` | `0x8e6dde0` |
| `NewCompositeTokenStorage` | `0x24615e0` | `0xb184660` |
| `fileModeState` | `0x2461160` | `0xb1841e0` |
| `isKeyringBypassed` | `0x2461260` | `0xb1842e0` |
| `SaveToken` | `0x24622e0` | `0xb185360` |
| `LoadToken` | `0x2462580` | `0xb185600` |
| CLI `NewCLITokenStorage` | `0x255eb40` | `0xb281bc0` |

At `0xb183fce`, the function loads the 32-byte string at `0x7f9e0d4`:
`AGY_CLI_FORCE_FILE_TOKEN_STORAGE`, calls Getenv then TrimSpace. It compares length
1 and byte `0x31` (`1`); otherwise calls EqualFold with the four-byte literal
`true` at `0x7d91bb8`. Thus whitespace-trimmed `1` or case-insensitive `true`
enables this switch. agyx explicitly sets `1`.

NewCompositeTokenStorage calls this function at `0xb1846b2` (unless the constructor
already forces file mode), stores its negation at offset `0x20` (environment/keyring
detection enable), and the result at `0x48`/`0x49` (file mode and bypass). fileModeState
only performs environment detection if `0x20` is set, then reads those flags.
SaveToken and LoadToken call fileModeState and branch directly to the file-storage
interface on file mode, bypassing the keyring path. CLI NewCLITokenStorage builds
CLI file storage and invokes this same constructor at `0xb281e4f`; this is not just
an unrelated unused environment string.

`ANTIGRAVITY_GEMINI_DIR` at `0x7f193a7` is read by the initialization function at
`0xd7a69c0`; its nonempty value is passed to internal SetGeminiDir (`0x96bf5c0`).
The CLI also forwards this value in the internal environment at `0xa5a9e6c`.
`ANTIGRAVITY_APP_DATA_DIR` at `0x7f3a780` is forwarded at `0xa3da5ac`. These variables
receive the same absolute paths as the explicit ACP directory arguments. The
private HOME also contains CLI default file storage. agyx does not choose, parse
or expose credential filenames; they remain an official-client implementation
boundary.

Reproduce on that executable without running it:

```sh
sha256sum "$HOME/.local/bin/agy"
objdump -d --start-address=0xb183fc0 --stop-address=0xb184020 "$HOME/.local/bin/agy"
objdump -d --start-address=0xb184660 --stop-address=0xb184800 "$HOME/.local/bin/agy"
objdump -d --start-address=0xb185360 --stop-address=0xb185600 "$HOME/.local/bin/agy"
objdump -d --start-address=0xd7a69c0 --stop-address=0xd7a6a60 "$HOME/.local/bin/agy"
```

Compatibility guard: before starting any official command, agyx reads only the
executable and requires these environment markers plus forceFileFromEnv and
NewCompositeTokenStorage symbols. Missing/unknown builds fail with a specific
file-backend diagnostic; no silent Keychain fallback or bypass option. Marker
presence is a conservative compatibility check, not cryptographic binary identity
or a guarantee that a future version keeps identical semantics. Packed/wrapper
executables without markers are rejected; point --agy at the actual official
binary. Only the inspected build's semantics have been statically established.

File storage is plaintext, private directories 0700 and files 0600; same-UID/root
attackers can still read it. It does not disable every possible Keychain user in
all agent features (for example separate plugin credential stores); this patch
addresses the primary CLI/composite token backend. Real Mac OAuth and all
keychain/scope/session behavior remain unverified. First consent/login still
belongs to official agy acp --login, invoked through agyx reauth. Do not restore
ambient HOME or import existing Keychain/default credentials.
