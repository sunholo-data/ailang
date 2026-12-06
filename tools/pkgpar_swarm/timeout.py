#!/usr/bin/env python3
"""timeout.py <seconds> <cmd...>: run cmd in its own process group; on expiry kill the
whole group (agents spawn node/shell children) and exit 124. Otherwise exit with cmd's code."""
import os
import signal
import subprocess
import sys

secs = float(sys.argv[1])
p = subprocess.Popen(sys.argv[2:], start_new_session=True)
try:
    sys.exit(p.wait(timeout=secs))
except subprocess.TimeoutExpired:
    for sig in (signal.SIGTERM, signal.SIGKILL):
        try:
            os.killpg(p.pid, sig)
        except ProcessLookupError:
            break
        try:
            p.wait(timeout=10)
            break
        except subprocess.TimeoutExpired:
            continue
    sys.exit(124)
