"""All fixtures are synthetic; this suite never invokes installed agy."""

import contextlib
import io
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import time
import unittest
from unittest.mock import patch

import agyx


GUARDS = []


def audit(event, args):
    if event in {"open", "os.listdir", "os.scandir", "os.mkdir", "os.remove",
                 "os.rename", "os.rmdir", "os.chdir"}:
        for arg in args[:2]:
            if isinstance(arg, (str, bytes, os.PathLike)):
                path = os.path.abspath(os.fsdecode(arg))
                for forbidden, attempts in GUARDS:
                    if path == forbidden or path.startswith(forbidden + os.sep):
                        attempts.append(event)
                        raise AssertionError("attempted default authentication directory access")


sys.addaudithook(audit)

FAKE = r'''#!PYTHON
import json, os, pathlib, sys
forbidden = FORBIDDEN
def audit(event, args):
    if event in {"open", "os.listdir", "os.scandir", "os.mkdir", "os.remove", "os.rename", "os.rmdir", "os.chdir"}:
        for value in args[:2]:
            if isinstance(value, (str, bytes)):
                value = os.path.abspath(os.fsdecode(value))
                if value == forbidden or value.startswith(forbidden + os.sep):
                    raise RuntimeError("forbidden access")
sys.addaudithook(audit)
base = pathlib.Path(__file__).parent
settings = json.loads((base / "settings.json").read_text())
assert sys.argv[1] == "acp"
assert len(sys.argv) in (6, 7)
assert sys.argv[2] == "--gemini-dir" and sys.argv[4] == "--app-data-dir"
assert pathlib.Path(sys.argv[3]) == pathlib.Path(os.environ["HOME"]) / ".gemini"
assert pathlib.Path(sys.argv[5]) == pathlib.Path(os.environ["XDG_DATA_HOME"]) / "app"
assert "GOOGLE_APPLICATION_CREDENTIALS" not in os.environ
assert "GEMINI_API_KEY" not in os.environ
assert "HTTPS_PROXY" not in os.environ
receipt = {"argv": sys.argv[1:], "env": dict(os.environ), "cwd": os.getcwd()}
(base / "receipt.json").write_text(json.dumps(receipt))
data = pathlib.Path(os.environ["HOME"]) / ".gemini" / "antigravity-cli"
payload = data / "synthetic-auth.json"
if settings.get("expect_empty"):
    assert not payload.exists()
if settings.get("expect_payload"):
    assert payload.read_text() == settings["expect_payload"]
payload.write_text(settings.get("payload", "synthetic-alpha"))
for key in ("XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR", "TMPDIR"):
    (pathlib.Path(os.environ[key]) / (key + ".fixture")).write_text("synthetic")
if settings.get("unsafe") == "symlink":
    (data / "escape").symlink_to(base / "outside")
if settings.get("unsafe") == "mode":
    payload.chmod(0o644)
if settings.get("spawn_marker"):
    import time
    (base / "started").touch()
    while not (base / "finish").exists():
        time.sleep(0.01)
sys.exit(settings.get("exit", 0))
'''


class TestStore(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory()
        self.base = Path(self.temp.name)
        self.home = self.base / "ambient-home"
        self.home.mkdir(mode=0o700)
        self.forbidden = self.home / ".gemini"
        self.root = self.base / "store"
        self.fake = self.base / "fake-agy"
        self.fake.write_text(FAKE.replace("PYTHON", sys.executable, 1).replace(
            "FORBIDDEN", repr(str(self.forbidden)), 1))
        self.fake.chmod(0o700)
        self.settings()
        self.environment = patch.dict(os.environ, {"HOME": str(self.home),
            "XDG_CONFIG_HOME": str(self.home / "ambient-config"),
            "XDG_DATA_HOME": str(self.home / "ambient-data"),
            "GEMINI_API_KEY": "synthetic-secret", "GOOGLE_APPLICATION_CREDENTIALS": "synthetic-path",
            "HTTPS_PROXY": "synthetic-proxy"}, clear=True)
        self.environment.start()
        self.old_umask = os.umask(0o077)
        self.attempts = []
        GUARDS.append((str(self.forbidden), self.attempts))

    def tearDown(self):
        GUARDS.pop()
        self.assertEqual(self.attempts, [])
        self.assertFalse(self.forbidden.exists())
        os.umask(self.old_umask)
        self.environment.stop()
        self.temp.cleanup()

    def settings(self, **values):
        (self.base / "settings.json").write_text(json.dumps(values))

    def call(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = agyx.main(["--root", str(self.root), "--agy", str(self.fake), *args])
        return code, out.getvalue(), err.getvalue()

    def state(self):
        return json.loads((self.root / "state.json").read_text())

    def init(self, name="alpha"):
        self.assertEqual(self.call("add", name)[0], 0)
        self.assertEqual(self.call("select", name)[0], 0)

    def authenticate(self, name="alpha", **settings):
        self.settings(**settings)
        self.assertEqual(self.call("reauth", name)[0], 0)

    def test_commands_and_selection_rollback(self):
        self.init()
        self.assertEqual(self.call("add", "beta")[0], 0)
        self.assertEqual(self.call("select", "beta")[0], 0)
        self.assertEqual(self.state()["last_active"], "alpha")
        self.assertEqual(self.call("rollback")[0], 0)
        self.assertEqual(self.state()["active"], "alpha")
        for command in ("list", "status"):
            code, output, _ = self.call(command)
            self.assertEqual(code, 0)
            self.assertEqual(set(json.loads(output)["profiles"]), {"alpha", "beta"})
            self.assertNotIn("synthetic-secret", output)

    def test_acp_env_and_separate_profiles(self):
        self.init()
        self.authenticate(payload="synthetic-alpha")
        first = json.loads((self.base / "receipt.json").read_text())
        self.assertIn("--login", first["argv"])
        self.assertEqual(self.call("add", "beta")[0], 0)
        self.authenticate("beta", expect_empty=True, payload="synthetic-beta")
        second = json.loads((self.base / "receipt.json").read_text())
        for key in ("HOME", "XDG_DATA_HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME",
                    "XDG_STATE_HOME", "XDG_RUNTIME_DIR", "TMPDIR"):
            self.assertNotEqual(first["env"][key], second["env"][key])
            self.assertTrue(second["env"][key].startswith(str(self.root / "beta") + "/"))
        self.settings(expect_payload="synthetic-alpha")
        self.assertEqual(self.call("run", "alpha")[0], 0)
        self.assertNotIn("--login", json.loads((self.base / "receipt.json").read_text())["argv"])

    def test_run_and_reauth_failure_preserve_manifest(self):
        self.init()
        self.authenticate()
        old = (self.root / "state.json").read_bytes()
        for command in ("run", "reauth"):
            self.settings(exit=7, expect_empty=command == "reauth", payload="synthetic-failed")
            self.assertEqual(self.call(command)[0], 7)
            self.assertEqual((self.root / "state.json").read_bytes(), old)
            self.assertEqual(len(list((self.root / "alpha").glob("[0-9a-f]" * 32))), 2)

    def test_successful_reauth_and_generation_rollback(self):
        self.init()
        self.authenticate(payload="synthetic-first")
        first = self.state()["profiles"]["alpha"]["current"]
        self.authenticate(expect_empty=True, payload="synthetic-second")
        self.assertEqual(self.state()["profiles"]["alpha"]["previous"], first)
        self.assertEqual(self.call("rollback", "alpha")[0], 0)
        self.assertEqual(self.state()["profiles"]["alpha"]["current"], first)
        self.settings(expect_payload="synthetic-first")
        self.assertEqual(self.call("run")[0], 0)

    def test_unauthenticated_and_missing_history(self):
        self.init()
        for args in (("run",), ("rollback",), ("rollback", "alpha"), ("select", "missing")):
            with self.subTest(args=args):
                self.assertEqual(self.call(*args)[0], 2)
        self.assertFalse((self.base / "receipt.json").exists())

    def test_invalid_alias_and_duplicate(self):
        for name in ("../escape", "", "A", "a/b", "a" * 33):
            with self.subTest(name=name):
                self.assertEqual(self.call("add", name)[0], 2)
        self.init()
        old = self.state()
        self.assertEqual(self.call("add", "alpha")[0], 2)
        self.assertEqual(self.state(), old)

    def test_default_root_and_tui_refused_without_file_access(self):
        for root in (self.home, self.forbidden, self.forbidden / "antigravity-cli"):
            with self.assertRaises(agyx.SafeError):
                agyx.Store(root)
        self.assertEqual(self.call("run", "--mode", "tui")[0], 2)
        self.assertFalse(self.root.exists())

    def test_secure_modes(self):
        self.init()
        self.authenticate()
        agyx.tree_check(self.root)
        for path in self.root.rglob("*"):
            self.assertEqual(path.stat().st_mode & 0o777, 0o700 if path.is_dir() else 0o600)

    def test_insecure_store_and_descendants(self):
        self.root.mkdir(mode=0o755)
        self.root.chmod(0o755)
        self.assertEqual(self.call("status")[0], 2)
        self.root.chmod(0o700)
        self.init()
        (self.root / "state.json").chmod(0o644)
        self.assertEqual(self.call("status")[0], 2)

    def test_symlink_and_hardlink_refusal(self):
        self.init()
        outside = self.base / "outside"
        outside.write_text("synthetic-outside")
        inside = self.root / "linked"
        inside.symlink_to(outside)
        self.assertEqual(self.call("status")[0], 2)
        inside.unlink()
        os.link(outside, inside)
        self.assertEqual(self.call("status")[0], 2)
        self.assertEqual(outside.read_text(), "synthetic-outside")

    def test_store_and_ancestor_symlinks_refused(self):
        real = self.base / "real"
        real.mkdir(mode=0o700)
        self.root.symlink_to(real, target_is_directory=True)
        self.assertEqual(self.call("status")[0], 2)
        with self.assertRaises(agyx.SafeError):
            agyx.Store(self.root / "child")
        self.assertEqual(list(real.iterdir()), [])

    def test_ownership_refused(self):
        self.init()
        with patch.object(agyx.os, "getuid", return_value=-1):
            self.assertEqual(self.call("status")[0], 2)

    def test_atomic_write_failure_keeps_old_state(self):
        self.init()
        old = (self.root / "state.json").read_bytes()
        with patch.object(agyx.os, "replace", side_effect=OSError("synthetic-secret")):
            code, out, err = self.call("add", "beta")
        self.assertEqual(code, 2)
        self.assertEqual((self.root / "state.json").read_bytes(), old)
        self.assertEqual(list(self.root.glob(".pending-*")), [])
        self.assertNotIn("synthetic-secret", out + err)

    def test_failed_generation_publication_keeps_previous(self):
        self.init()
        self.authenticate()
        old = (self.root / "state.json").read_bytes()
        with patch.object(agyx.os, "replace", side_effect=OSError()):
            self.assertEqual(self.call("run")[0], 2)
        self.assertEqual((self.root / "state.json").read_bytes(), old)

    def test_missing_binary_no_state_change(self):
        self.init()
        old = self.state()
        with patch.object(agyx.shutil, "which", return_value=None):
            self.assertEqual(self.call("reauth")[0], 2)
        self.assertEqual(self.state(), old)

    def test_lock_contention(self):
        self.init()
        with agyx.lock(self.root / ".lock"):
            self.assertEqual(self.call("status")[0], 2)
        with agyx.lock(self.root / "alpha/.lock"):
            self.assertEqual(self.call("reauth")[0], 2)

    def test_child_unsafe_outputs_are_not_published(self):
        self.init()
        old = self.state()
        self.settings(unsafe="symlink")
        self.assertEqual(self.call("reauth")[0], 2)
        self.assertEqual(self.state(), old)

    def test_corrupt_state_is_redacted(self):
        self.init()
        (self.root / "state.json").write_text("synthetic-secret malformed")
        code, out, err = self.call("status")
        self.assertEqual(code, 2)
        self.assertNotIn("synthetic-secret", out + err)

    def test_manifest_traversal_rejected(self):
        self.init()
        state = self.state()
        state["profiles"]["alpha"]["current"] = "../../escape"
        (self.root / "state.json").write_text(json.dumps(state))
        self.assertEqual(self.call("status")[0], 2)

    def test_subprocess_cli_integration(self):
        env = {"HOME": str(self.home), "PATH": "/usr/bin:/bin", "PYTHONDONTWRITEBYTECODE": "1"}
        prefix = [sys.executable, str(Path(agyx.__file__).absolute()),
                  "--root", str(self.root), "--agy", str(self.fake)]
        for command in (("add", "alpha"), ("select", "alpha"), ("reauth",), ("run",), ("status",)):
            result = subprocess.run([*prefix, *command], env=env, capture_output=True, text=True, timeout=10)
            self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(json.loads(result.stdout)["profiles"]["alpha"]["authenticated"])

    def test_child_holds_lock_after_wrapper_is_killed(self):
        self.init()
        self.settings(spawn_marker=True)
        prefix = [sys.executable, str(Path(agyx.__file__).absolute()),
                  "--root", str(self.root), "--agy", str(self.fake)]
        process = subprocess.Popen([*prefix, "reauth"], env={"HOME": str(self.home),
            "PATH": "/usr/bin:/bin", "PYTHONDONTWRITEBYTECODE": "1"},
            stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        try:
            deadline = time.monotonic() + 5
            while not (self.base / "started").exists():
                if time.monotonic() > deadline:
                    self.fail("fake child failed to start")
                time.sleep(0.01)
            process.kill()
            process.wait(timeout=5)
            self.assertEqual(self.call("status")[0], 2)
        finally:
            (self.base / "finish").touch()
            if process.poll() is None:
                process.kill()
                process.wait(timeout=5)
        deadline = time.monotonic() + 5
        while self.call("status")[0] != 0:
            if time.monotonic() > deadline:
                self.fail("child did not release lock")
            time.sleep(0.01)
        self.assertFalse(self.state()["profiles"]["alpha"]["authenticated"])

    def test_default_auth_stat_is_never_attempted(self):
        original_stat, original_lstat = os.stat, os.lstat

        def guarded(function):
            def run(path, *args, **kwargs):
                if isinstance(path, (str, bytes, os.PathLike)):
                    value = os.path.abspath(os.fsdecode(path))
                    forbidden = str(self.forbidden)
                    self.assertFalse(value == forbidden or value.startswith(forbidden + "/"))
                return function(path, *args, **kwargs)
            return run

        with patch.object(os, "stat", guarded(original_stat)), patch.object(os, "lstat", guarded(original_lstat)):
            self.init()
            self.authenticate()
            self.assertEqual(self.call("run")[0], 0)
            with self.assertRaises(agyx.SafeError):
                agyx.Store(self.forbidden / "antigravity-cli")

    def test_fsync_before_publish_failure(self):
        self.init()
        old = (self.root / "state.json").read_bytes()
        with patch.object(agyx.os, "fsync", side_effect=OSError()):
            self.assertEqual(self.call("add", "beta")[0], 2)
        self.assertEqual((self.root / "state.json").read_bytes(), old)

    def test_unsafe_child_permissions(self):
        self.init()
        old = self.state()
        self.settings(unsafe="mode")
        self.assertEqual(self.call("reauth")[0], 2)
        self.assertEqual(self.state(), old)


if __name__ == "__main__":
    unittest.main()
