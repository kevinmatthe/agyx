#!/usr/bin/env python3
"""Run tests in an empty environment and an external temporary HOME."""
from pathlib import Path
import subprocess
import sys
import tempfile

with tempfile.TemporaryDirectory(prefix="agyx-check-") as temp:
    env = {"HOME": temp, "PATH": "/usr/bin:/bin", "PYTHONDONTWRITEBYTECODE": "1",
           "XDG_CONFIG_HOME": temp + "/config", "XDG_DATA_HOME": temp + "/data",
           "XDG_CACHE_HOME": temp + "/cache", "XDG_STATE_HOME": temp + "/state",
           "XDG_RUNTIME_DIR": temp + "/runtime"}
    code = subprocess.call([sys.executable, "-m", "unittest", "discover", "-s", "tests", "-v"],
                           cwd=Path(__file__).resolve().parent.parent, env=env)
sys.exit(code)
