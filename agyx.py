#!/usr/bin/env python3
"""Linux-only, local ACP profile switching. No credential parsing."""

import argparse
import contextlib
import fcntl
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import uuid

VERSION = "0.1.0"


class SafeError(Exception):
    """Messages are fixed and never include external data."""


def name_check(name):
    if not isinstance(name, str) or not re.fullmatch(r"[a-z][a-z0-9_-]{0,31}", name):
        raise SafeError("invalid profile name; use 1-32 lowercase letters/digits/_/-")
    return name


def check(path, directory=False):
    info = path.lstat()
    expected = stat.S_ISDIR if directory else stat.S_ISREG
    mode = 0o700 if directory else 0o600
    if (not expected(info.st_mode) or info.st_uid != os.getuid()
            or stat.S_IMODE(info.st_mode) != mode
            or (not directory and info.st_nlink != 1)):
        raise SafeError("unsafe type, ownership, permissions or hard link; refusing")


def tree_check(path):
    check(path, True)
    for item in path.iterdir():
        if stat.S_ISDIR(item.lstat().st_mode):
            tree_check(item)
        else:
            check(item)


def directory(path):
    try:
        path.mkdir(mode=0o700)
    except FileExistsError:
        pass
    check(path, True)


@contextlib.contextmanager
def lock(path):
    fd = os.open(path, os.O_CREAT | os.O_RDWR | os.O_NOFOLLOW, 0o600)
    try:
        check(path)
        if os.fstat(fd) != path.stat():
            raise SafeError("lock changed; refusing")
        try:
            fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            raise SafeError("profile store busy; retry after the running process exits") from None
        yield fd
    finally:
        os.close(fd)


def atomic_json(path, value):
    if path.exists() or path.is_symlink():
        check(path)
    temp = path.parent / (".pending-" + uuid.uuid4().hex)
    try:
        fd = os.open(temp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600)
        with os.fdopen(fd, "w") as stream:
            json.dump(value, stream, sort_keys=True)
            stream.write("\n")
            stream.flush()
            os.fsync(stream.fileno())
        os.replace(temp, path)
        sync_dir(path.parent)
    finally:
        temp.unlink(missing_ok=True)


def sync_dir(path):
    fd = os.open(path, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        os.fsync(fd)
    finally:
        os.close(fd)


def sync_tree(path):
    tree_check(path)
    for item in path.iterdir():
        if item.is_dir():
            sync_tree(item)
        else:
            fd = os.open(item, os.O_RDONLY | os.O_NOFOLLOW)
            try:
                os.fsync(fd)
            finally:
                os.close(fd)
    sync_dir(path)


class Store:
    def __init__(self, root):
        self.root = Path(root)
        if not self.root.is_absolute() or ".." in self.root.parts or self.root == Path("/"):
            raise SafeError("store must be an absolute, dedicated directory")
        # Check lexically before any lstat: even custom roots must never repurpose
        # the ambient default Gemini directory. No auth directory is inspected.
        forbidden = Path.home() / ".gemini"
        if (self.root == forbidden or forbidden in self.root.parents
                or self.root in forbidden.parents):
            raise SafeError("store cannot be inside the default Gemini directory")
        # Do not resolve links: reject them, including links in ancestors.
        for parent in reversed(self.root.parents):
            info = parent.lstat()
            if not stat.S_ISDIR(info.st_mode):
                raise SafeError("store ancestor is not a directory; refusing")
            if stat.S_IMODE(info.st_mode) & 0o022 and not info.st_mode & stat.S_ISVTX:
                raise SafeError("store ancestor is writable by others; refusing")
        directory(self.root)
        self.manifest = self.root / "state.json"

    @contextlib.contextmanager
    def transaction(self):
        with lock(self.root / ".lock") as fd:
            tree_check(self.root)
            if self.manifest.exists():
                with self.manifest.open() as stream:
                    state = json.load(stream)
                self.validate(state)
            else:
                state = {"version": 1, "active": None, "last_active": None, "profiles": {}}
            self.state = state
            self.fd = fd
            yield self

    def validate(self, state):
        if not isinstance(state, dict) or set(state) != {"version", "active", "last_active", "profiles"}:
            raise SafeError("invalid state; refusing")
        if state["version"] != 1 or not isinstance(state["profiles"], dict):
            raise SafeError("unsupported state; refusing")
        for name, profile in state["profiles"].items():
            name_check(name)
            if not isinstance(profile, dict) or set(profile) != {"current", "previous", "authenticated"}:
                raise SafeError("invalid profile state; refusing")
            if type(profile["authenticated"]) is not bool:
                raise SafeError("invalid authentication state; refusing")
            for key in ("current", "previous"):
                generation = profile[key]
                if generation is None and key == "previous":
                    continue
                if not isinstance(generation, str) or not re.fullmatch(r"[0-9a-f]{32}", generation):
                    raise SafeError("invalid generation; refusing")
                check(self.root / name / generation, True)
        for key in ("active", "last_active"):
            if state[key] is not None and state[key] not in state["profiles"]:
                raise SafeError("invalid selection; refusing")

    def save(self):
        atomic_json(self.manifest, self.state)

    def profile(self, name):
        name = name or self.state["active"]
        name_check(name)
        if name not in self.state["profiles"]:
            raise SafeError("profile does not exist")
        return name, self.state["profiles"][name]

    def fresh(self, parent):
        generation = uuid.uuid4().hex
        base = parent / generation
        directory(base)
        for relative in ("home", "home/.gemini", "home/.gemini/antigravity-cli",
                         "data", "data/app", "config", "cache", "runtime", "tmp", "work"):
            directory(base / relative)
        return generation, base

    def add(self, name):
        name_check(name)
        if name in self.state["profiles"] or (self.root / name).exists():
            raise SafeError("profile already exists or has an orphan directory; refusing")
        parent = self.root / name
        directory(parent)
        generation, _ = self.fresh(parent)
        sync_tree(parent)
        self.state["profiles"][name] = {"current": generation, "previous": None, "authenticated": False}
        # Keep data if publication/fsync fails: it may already be referenced.
        self.save()

    def select(self, name):
        name, _ = self.profile(name)
        if name != self.state["active"]:
            self.state["last_active"], self.state["active"] = self.state["active"], name
            self.save()

    def rollback(self, name=None):
        if name is None:
            previous = self.state["last_active"]
            if previous is None:
                raise SafeError("no previous selection")
            self.select(previous)
        else:
            _, profile = self.profile(name)
            if profile["previous"] is None:
                raise SafeError("no previous successful generation")
            profile["current"], profile["previous"] = profile["previous"], profile["current"]
            # Both generations are authenticated: the initial empty generation is never retained here.
            self.save()

    def execute(self, name, executable, login=False):
        name, profile = self.profile(name)
        if not login and not profile["authenticated"]:
            raise SafeError("profile needs authentication; use reauth")
        binary = shutil.which(executable)
        if binary is None:
            raise SafeError("agy executable not found")
        binary = os.path.abspath(binary)
        parent = self.root / name
        with lock(parent / ".lock") as account_fd:
            if login:
                generation, base = self.fresh(parent)
            else:
                generation = uuid.uuid4().hex
                base = parent / generation
                source = parent / profile["current"]
                tree_check(source)
                shutil.copytree(source, base, symlinks=True)
                tree_check(base)
            env = {"PATH": os.environ.get("PATH", "/usr/bin:/bin"),
                   "HOME": str(base / "home"), "XDG_DATA_HOME": str(base / "data"),
                   "XDG_CONFIG_HOME": str(base / "config"), "XDG_CACHE_HOME": str(base / "cache"),
                   "XDG_STATE_HOME": str(base / "data"), "XDG_RUNTIME_DIR": str(base / "runtime"),
                   "TMPDIR": str(base / "tmp")}
            for key in ("TERM", "LANG", "LC_ALL", "COLORTERM"):
                if key in os.environ:
                    env[key] = os.environ[key]
            command = [binary, "acp", "--gemini-dir", str(base / "home/.gemini"),
                       "--app-data-dir", str(base / "data/app")]
            if login:
                command.append("--login")
            # Inherit locks into the child: killing the wrapper cannot allow another
            # agyx launch while the child continues. No credential output is captured.
            try:
                process = subprocess.Popen(command, env=env, cwd=base / "work",
                                           pass_fds=(self.fd, account_fd), start_new_session=True)
                try:
                    code = process.wait()
                except BaseException:
                    import signal
                    os.killpg(process.pid, signal.SIGTERM)
                    try:
                        process.wait(timeout=5)
                    except subprocess.TimeoutExpired:
                        os.killpg(process.pid, signal.SIGKILL)
                        process.wait()
                    raise
                tree_check(base)
            except BaseException:
                # Retain untrusted/orphan trees for manual recovery; do not traverse
                # a tree a child made unsafe during cleanup.
                raise
            if code != 0:
                shutil.rmtree(base)
                return code if code > 0 else 128 - code
            sync_tree(base)
            profile["previous"] = profile["current"] if profile["authenticated"] else None
            profile["current"] = generation
            profile["authenticated"] = True
            self.save()
            return 0


def parser():
    result = argparse.ArgumentParser(description="Local isolated agy ACP profiles (TUI disabled)")
    result.add_argument("--version", action="version", version=VERSION)
    result.add_argument("--root", help="absolute dedicated store (parent must exist)")
    result.add_argument("--agy", default="agy", help="trusted official agy executable")
    commands = result.add_subparsers(dest="command", required=True)
    for command in ("add", "select"):
        commands.add_parser(command).add_argument("profile")
    for command in ("list", "status"):
        commands.add_parser(command)
    commands.add_parser("rollback").add_argument("profile", nargs="?")
    for command in ("run", "reauth"):
        sub = commands.add_parser(command)
        sub.add_argument("profile", nargs="?")
        if command == "run":
            sub.add_argument("--mode", choices=("acp", "tui"), default="acp")
    return result


def main(argv=None):
    # Private creation permissions apply to agyx and the official child.
    os.umask(0o077)
    args = parser().parse_args(argv)
    if sys.platform != "linux":
        print("agyx: Linux is required", file=sys.stderr)
        return 2
    if getattr(args, "mode", None) == "tui":
        print("agyx: TUI isolation is unverified; only ACP is supported", file=sys.stderr)
        return 2
    root = args.root or str(Path.home() / ".agyx")
    try:
        with Store(root).transaction() as store:
            if args.command == "add":
                store.add(args.profile)
            elif args.command == "select":
                store.select(args.profile)
            elif args.command == "rollback":
                store.rollback(args.profile)
            elif args.command in ("run", "reauth"):
                code = store.execute(args.profile, args.agy, args.command == "reauth")
                if code:
                    print("agyx: official command failed; previous state retained", file=sys.stderr)
                return code
            else:
                # Output only aliases and our metadata, never inspect auth payloads.
                print(json.dumps(store.state, sort_keys=True, indent=2))
        return 0
    except SafeError as error:
        print("agyx: " + str(error), file=sys.stderr)
    except KeyboardInterrupt:
        print("agyx: interrupted; inspect status before retrying", file=sys.stderr)
        return 130
    except (OSError, ValueError, TypeError, RecursionError):
        print("agyx: operation failed safely; inspect permissions/state before retrying", file=sys.stderr)
    return 2


if __name__ == "__main__":
    sys.exit(main())
