package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fixture(t *testing.T) (string, string) {
	t.Helper()
	base, resolveErr := filepath.EvalSymlinks(t.TempDir())
	if resolveErr != nil {
		t.Fatal(resolveErr)
	}
	home := filepath.Join(base, "home")
	if e := os.Mkdir(home, 0700); e != nil {
		t.Fatal(e)
	}
	t.Setenv("HOME", home)
	t.Setenv("GEMINI_API_KEY", "synthetic-secret")
	t.Setenv("AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "0")
	t.Setenv("ANTIGRAVITY_GEMINI_DIR", "/synthetic/ambient")
	t.Setenv("ANTIGRAVITY_APP_DATA_DIR", "/synthetic/ambient-app")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "synthetic-keychain-bus")
	t.Setenv("SSH_AUTH_SOCK", "/synthetic/keychain-agent")
	t.Setenv("GOOGLE_APPLICATION_CREDENTIALS", "synthetic-location")
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "ambient-data"))
	return filepath.Join(base, "store"), base
}
func call(t *testing.T, root string, args ...string) int {
	t.Helper()
	var out, err bytes.Buffer
	code := cli(append([]string{"--root", root}, args...), &out, &err)
	if strings.Contains(out.String()+err.String(), "synthetic-secret") {
		t.Fatal("secret leaked")
	}
	return code
}
func state(t *testing.T, root string) State {
	t.Helper()
	b, e := os.ReadFile(filepath.Join(root, "state.json"))
	if e != nil {
		t.Fatal(e)
	}
	var s State
	if e = json.Unmarshal(b, &s); e != nil {
		t.Fatal(e)
	}
	return s
}
func fake(t *testing.T, base string) string {
	t.Helper()
	path := filepath.Join(base, "fake-agy")
	script := `#!/bin/sh
# Capability fixtures: forceFileFromEnv NewCompositeTokenStorage
set -eu
[ "$AGY_CLI_FORCE_FILE_TOKEN_STORAGE" = 1 ]
[ "$ANTIGRAVITY_GEMINI_DIR" = "$HOME/.gemini" ]
[ "$ANTIGRAVITY_APP_DATA_DIR" = "$XDG_DATA_HOME/app" ]
[ -z "${DBUS_SESSION_BUS_ADDRESS:-}" ]
[ -z "${SSH_AUTH_SOCK:-}" ]
[ "$1" = acp ]
[ "$2" = --gemini-dir ]
[ "$3" = "$HOME/.gemini" ]
[ "$4" = --app-data-dir ]
[ "$5" = "$XDG_DATA_HOME/app" ]
[ -z "${GEMINI_API_KEY:-}" ]
[ -z "${GOOGLE_APPLICATION_CREDENTIALS:-}" ]
base=$(dirname "$0")
printf '%s\n' "$HOME" "$XDG_DATA_HOME" "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_RUNTIME_DIR" "$TMPDIR" "$PWD" > "$base/receipt"
if [ -f "$base/expect-empty" ]; then [ ! -f "$HOME/.gemini/antigravity-cli/auth.fixture" ]; fi
if [ -f "$base/expect" ]; then cmp "$base/expect" "$HOME/.gemini/antigravity-cli/auth.fixture"; fi
cp "$base/payload" "$HOME/.gemini/antigravity-cli/auth.fixture"
for p in "$XDG_DATA_HOME" "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_RUNTIME_DIR" "$TMPDIR"; do printf synthetic > "$p/synthetic.fixture"; done
if [ -f "$base/unsafe" ]; then ln -s "$base/outside" "$HOME/.gemini/escape"; fi
if [ -f "$base/badmode" ]; then chmod 644 "$HOME/.gemini/antigravity-cli/auth.fixture"; fi
if [ -f "$base/hold" ]; then touch "$base/started"; while [ ! -f "$base/finish" ]; do sleep 0.05; done; fi
if [ -f "$base/fail" ]; then exit 7; fi
`
	if e := os.WriteFile(path, []byte(script), 0700); e != nil {
		t.Fatal(e)
	}
	write(t, filepath.Join(base, "payload"), "synthetic-alpha")
	return path
}
func write(t *testing.T, p, v string) {
	t.Helper()
	if e := os.WriteFile(p, []byte(v), 0600); e != nil {
		t.Fatal(e)
	}
}
func invoke(t *testing.T, root, bin string, args ...string) int {
	t.Helper()
	var out, err bytes.Buffer
	c := cli(append([]string{"--root", root, "--agy", bin}, args...), &out, &err)
	if strings.Contains(out.String()+err.String(), "synthetic-secret") {
		t.Fatal("secret leaked")
	}
	return c
}
func TestCommands(t *testing.T) {
	root, _ := fixture(t)
	for _, a := range [][]string{{"add", "alpha"}, {"add", "beta"}, {"use", "alpha"}, {"select", "beta"}, {"rollback"}, {"list"}, {"status"}} {
		if call(t, root, a...) != 0 {
			t.Fatal(a)
		}
	}
	if *state(t, root).Active != "alpha" {
		t.Fatal("selection rollback")
	}
	for _, a := range [][]string{{"add", "alpha"}, {"add", "../escape"}, {"use", "missing"}, {"run"}, {"rollback", "alpha"}, {"unknown"}} {
		if call(t, root, a...) == 0 {
			t.Fatal(a)
		}
	}
}
func TestRun(t *testing.T) {
	for _, scenario := range []string{"isolation", "failed-login", "failed-run", "rollback", "unsafe", "badmode", "publication-failure"} {
		t.Run(scenario, func(t *testing.T) {
			root, base := fixture(t)
			bin := fake(t, base)
			if call(t, root, "add", "alpha") != 0 || call(t, root, "use", "alpha") != 0 {
				t.Fatal("setup")
			}
			if invoke(t, root, bin, "reauth") != 0 {
				t.Fatal("login")
			}
			old := state(t, root)
			before, _ := os.ReadFile(filepath.Join(root, "state.json"))
			switch scenario {
			case "isolation":
				if call(t, root, "add", "beta") != 0 {
					t.Fatal("add")
				}
				write(t, filepath.Join(base, "payload"), "synthetic-beta")
				write(t, filepath.Join(base, "expect-empty"), "")
				if invoke(t, root, bin, "reauth", "beta") != 0 {
					t.Fatal("beta")
				}
				receipt, _ := os.ReadFile(filepath.Join(base, "receipt"))
				for _, p := range strings.Fields(string(receipt)) {
					if !strings.HasPrefix(p, filepath.Join(root, "beta")+"/") {
						t.Fatal("ambient path", p)
					}
				}
				os.Remove(filepath.Join(base, "expect-empty"))
				write(t, filepath.Join(base, "expect"), "synthetic-alpha")
				if invoke(t, root, bin, "run", "alpha") != 0 {
					t.Fatal("cross-profile data")
				}
			case "rollback":
				write(t, filepath.Join(base, "expect-empty"), "")
				write(t, filepath.Join(base, "payload"), "synthetic-second")
				if invoke(t, root, bin, "reauth") != 0 {
					t.Fatal("reauth")
				}
				if call(t, root, "rollback", "alpha") != 0 || state(t, root).Profiles["alpha"].Current != old.Profiles["alpha"].Current {
					t.Fatal("rollback")
				}
			case "failed-login", "failed-run":
				write(t, filepath.Join(base, "fail"), "")
				cmd := "run"
				if scenario == "failed-login" {
					cmd = "reauth"
					write(t, filepath.Join(base, "expect-empty"), "")
				}
				if invoke(t, root, bin, cmd) != 7 {
					t.Fatal("exit")
				}
				after, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("failed command published")
				}
			case "unsafe", "badmode":
				write(t, filepath.Join(base, scenario), "")
				if invoke(t, root, bin, "run") == 0 {
					t.Fatal("unsafe accepted")
				}
				after, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("unsafe published")
				}
			case "publication-failure":
				original := renameFile
				renameFile = func(string, string) error { return os.ErrPermission }
				defer func() { renameFile = original }()
				if invoke(t, root, bin, "run") == 0 {
					t.Fatal("failure ignored")
				}
				after, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("publication failure changed state")
				}
			}
			if _, e := os.Stat(filepath.Join(os.Getenv("HOME"), ".gemini")); !os.IsNotExist(e) {
				t.Fatal("default Gemini touched")
			}
		})
	}
}
func TestSecurity(t *testing.T) {
	for _, scenario := range []string{"mode", "symlink", "hardlink", "ancestor", "owner", "corrupt", "atomic", "lock"} {
		t.Run(scenario, func(t *testing.T) {
			root, base := fixture(t)
			if call(t, root, "add", "alpha") != 0 {
				t.Fatal("setup")
			}
			switch scenario {
			case "mode":
				os.Chmod(filepath.Join(root, "state.json"), 0644)
			case "symlink":
				os.Symlink(filepath.Join(base, "outside"), filepath.Join(root, "escape"))
			case "hardlink":
				os.Link(filepath.Join(root, "state.json"), filepath.Join(root, "linked"))
			case "ancestor":
				os.Rename(root, root+"-real")
				os.Symlink(root+"-real", root)
			case "owner":
				orig := inspectPath
				inspectPath = func(p string) (os.FileInfo, error) {
					i, e := orig(p)
					if e == nil && p == root {
						st := i.Sys().(*syscall.Stat_t)
						st.Uid = uint32(os.Getuid() + 1)
					}
					return i, e
				}
				defer func() { inspectPath = orig }()
			case "corrupt":
				write(t, filepath.Join(root, "state.json"), "synthetic-secret")
			case "atomic":
				orig := renameFile
				renameFile = func(string, string) error { return os.ErrPermission }
				defer func() { renameFile = orig }()
				before, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if call(t, root, "add", "beta") == 0 {
					t.Fatal("atomic failure")
				}
				after, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("state changed")
				}
				return
			case "lock":
				f, e := acquire(filepath.Join(root, ".lock"))
				if e != nil {
					t.Fatal(e)
				}
				defer f.Close()
			}
			if call(t, root, "status") == 0 {
				t.Fatal("unsafe accepted")
			}
		})
	}
}
func TestDefaultAccess(t *testing.T) {
	root, base := fixture(t)
	forbidden := filepath.Join(os.Getenv("HOME"), ".gemini")
	original := inspectPath
	inspectPath = func(p string) (os.FileInfo, error) {
		if p == forbidden || strings.HasPrefix(p, forbidden+"/") {
			t.Fatal("default directory access", p)
		}
		return original(p)
	}
	defer func() { inspectPath = original }()
	for _, p := range []string{forbidden, filepath.Join(forbidden, "antigravity-cli"), os.Getenv("HOME")} {
		if call(t, p, "status") == 0 {
			t.Fatal("forbidden root")
		}
	}
	if call(t, root, "run", "--mode", "tui") == 0 {
		t.Fatal("TUI")
	}
	if _, e := os.Stat(root); !os.IsNotExist(e) {
		t.Fatal("TUI created store")
	}
	bin := fake(t, base)
	call(t, root, "add", "alpha")
	if invoke(t, root, bin, "reauth", "alpha") != 0 || invoke(t, root, bin, "run", "alpha") != 0 {
		t.Fatal("guarded flow")
	}
	if _, e := os.Stat(forbidden); !os.IsNotExist(e) {
		t.Fatal("default created")
	}
}
func TestCLIProcess(t *testing.T) {
	root, base := fixture(t)
	binary := filepath.Join(base, "agyx")
	c := exec.Command("go", "build", "-o", binary, ".")
	if out, e := c.CombinedOutput(); e != nil {
		t.Fatal(e, string(out))
	}
	bin := fake(t, base)
	for _, a := range [][]string{{"version"}, {"help"}, {"--root", root, "add", "alpha"}, {"--root", root, "use", "alpha"}, {"--root", root, "--agy", bin, "reauth"}, {"--root", root, "--agy", bin, "run"}} {
		c = exec.Command(binary, a...)
		c.Env = []string{"HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH")}
		if out, e := c.CombinedOutput(); e != nil {
			t.Fatal(a, e, string(out))
		}
	}
	write(t, filepath.Join(base, "hold"), "")
	c = exec.Command(binary, "--root", root, "--agy", bin, "run")
	if e := c.Start(); e != nil {
		t.Fatal(e)
	}
	defer func() { write(t, filepath.Join(base, "finish"), ""); c.Process.Kill(); c.Wait() }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, e := os.Stat(filepath.Join(base, "started")); e == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("child not started")
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.Process.Kill()
	c.Wait()
	if call(t, root, "status") == 0 {
		t.Fatal("child failed to inherit lock")
	}
	write(t, filepath.Join(base, "finish"), "")
	for call(t, root, "status") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("lock never released")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestVerifyFileBackend(t *testing.T) {
	for _, scenario := range []string{"unsupported", "partial", "supported", "split-chunk"} {
		t.Run(scenario, func(t *testing.T) {
			root, base := fixture(t)
			p := filepath.Join(base, "candidate")
			content := "#!/bin/sh\nexit 0\n"
			markers := "AGY_CLI_FORCE_FILE_TOKEN_STORAGE forceFileFromEnv NewCompositeTokenStorage ANTIGRAVITY_GEMINI_DIR ANTIGRAVITY_APP_DATA_DIR"
			switch scenario {
			case "partial":
				content += "# AGY_CLI_FORCE_FILE_TOKEN_STORAGE\n"
			case "supported":
				content += "# " + markers + "\n"
			case "split-chunk":
				content += strings.Repeat(" ", 65536-len(content)-12) + markers
			}
			if e := os.WriteFile(p, []byte(content), 0700); e != nil {
				t.Fatal(e)
			}
			e := verifyFileBackend(p)
			supported := scenario == "supported" || scenario == "split-chunk"
			if (e == nil) != supported {
				t.Fatal(scenario, e)
			}
			if !supported {
				if call(t, root, "add", "alpha") != 0 {
					t.Fatal("setup")
				}
				before, _ := os.ReadFile(filepath.Join(root, "state.json"))
				var out, err bytes.Buffer
				code := cli([]string{"--root", root, "--agy", p, "reauth", "alpha"}, &out, &err)
				if code != 2 || !strings.Contains(err.String(), "no Keychain fallback") {
					t.Fatal(code, err.String())
				}
				after, _ := os.ReadFile(filepath.Join(root, "state.json"))
				if !bytes.Equal(before, after) {
					t.Fatal("unsupported backend changed state")
				}
				entries, e := os.ReadDir(filepath.Join(root, "alpha"))
				if e != nil || len(entries) != 1 {
					t.Fatal("unsupported backend created staging", e)
				}
			}
		})
	}
	if verifyFileBackend("/synthetic/nonexistent") == nil {
		t.Fatal("missing accepted")
	}
}
