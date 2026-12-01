#!/usr/bin/env python3
"""Run a corpus verifier invocation and retain its unabridged output."""

import hashlib
import json
import os
import subprocess
import sys
from pathlib import Path

binary = os.environ["BITOPS_VERIFY_BINARY"]
if sys.argv[1:2] != ["verify"]:
    os.execv(binary, [binary, *sys.argv[1:]])

result = subprocess.run([binary, *sys.argv[1:]], capture_output=True, text=True)
root = Path(os.environ["BITOPS_VERIFY_REPO"])
cwd = Path.cwd().relative_to(root)
source = str((cwd / sys.argv[-1]))
capture = Path(os.environ["BITOPS_VERIFY_CAPTURE"])
key = hashlib.sha256(source.encode()).hexdigest()
(capture / f"{key}.json").write_text(json.dumps({
    "source": source,
    "exit_code": result.returncode,
    "report": result.stdout,
    "diagnostics": result.stderr,
}) + "\n")
sys.stdout.write(result.stdout)
sys.stderr.write(result.stderr)
sys.exit(result.returncode)
