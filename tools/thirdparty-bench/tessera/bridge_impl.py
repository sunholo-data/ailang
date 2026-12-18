"""Frozen Python-to-AILANG bridge implementing the Tessera submission interface.

This module is hash-checked alongside ``harness/`` in the AILANG arm. It contains
no protocol logic: every conversation step is forwarded over a persistent
JSON-lines stdio pipe to ``ailang run --caps IO --entry main tessera/bridge.ail``,
which delegates purely to ``tessera/protocol.ail``.
"""

from __future__ import annotations

import atexit
import json
import os
import shutil
import subprocess
from collections.abc import Generator
from pathlib import Path
from typing import Any

from harness.driver import (
    AbortCell,
    Acquire,
    Apply,
    Begin,
    Decide,
    Park,
    Prepare,
    Read,
    ReadOk,
    Recover,
    Release,
    RequestResolution,
    Retry,
    Vote,
    Wake,
    Write,
)


def _find_ailang_bin() -> str:
    env_bin = os.environ.get("AILANG_BIN")
    if env_bin:
        return env_bin
    found = shutil.which("ailang")
    if found:
        return found
    raise RuntimeError("ailang binary not found (set AILANG_BIN or put ailang on PATH)")


def _bridge_entry() -> str:
    env_entry = os.environ.get("TESSERA_AILANG_BRIDGE")
    if env_entry:
        return env_entry
    return str(Path(__file__).resolve().parent / "tessera" / "bridge.ail")


def _encode_tx(tx: Transaction) -> dict[str, Any]:
    writes = [
        {"cell": cell, "key": key, "val": val}
        for (cell, key), val in sorted(tx.writes.items())
    ]
    return {"txn": tx.txn, "readTs": tx.read_ts, "writes": writes}


def _runtime_snapshot(
    runtime: Any, cell: str | None = None, key: str | None = None
) -> dict[str, Any]:
    raw_prepared = runtime.durable_get("prepared")
    prepared = []
    for c in sorted(raw_prepared):
        for txn in sorted(raw_prepared[c]):
            pts, ws = raw_prepared[c][txn]
            prepared.append(
                {
                    "cell": c,
                    "txn": txn,
                    "pts": pts,
                    "writeset": [{"key": k, "val": v} for k, v in ws],
                }
            )
    raw_decisions = runtime.durable_get("decisions")
    decisions = [
        {
            "txn": txn,
            "decision": raw_decisions[txn].decision,
            "cts": raw_decisions[txn].commit_ts,
        }
        for txn in sorted(raw_decisions)
    ]
    raw_applied = runtime.durable_get("applied")
    applied = [
        {"txn": txn, "cell": c, "cts": raw_applied[(txn, c)]}
        for (txn, c) in sorted(raw_applied)
    ]
    versions = []
    if cell is not None and key is not None:
        versions = [
            {"cts": cts, "val": val} for cts, val in runtime.versions(cell, key)
        ]
    return {
        "epoch": runtime.epoch(),
        "prepared": prepared,
        "decisions": decisions,
        "applied": applied,
        "versions": versions,
    }


def _decode_request(req: dict[str, Any]) -> object:
    tag = req["tag"]
    if tag == "Begin":
        return Begin(req["txn"], req["ts"])
    if tag == "Read":
        return Read(req["txn"], req["cell"], req["key"])
    if tag == "ReadOk":
        return ReadOk(req["txn"], req["cell"], req["key"], req["value"])
    if tag == "Write":
        return Write(req["txn"], req["cell"], req["key"])
    if tag == "Vote":
        return Vote(req["txn"], req["cell"], req["yes"])
    if tag == "Prepare":
        ws = tuple((e["key"], e["val"]) for e in req["writeset"])
        return Prepare(
            owner=req["owner"],
            txn=req["txn"],
            cell=req["cell"],
            pts=req["pts"],
            writeset=ws,
        )
    if tag == "Apply":
        return Apply(owner=req["owner"], txn=req["txn"], cell=req["cell"])
    if tag == "Decide":
        return Decide(
            owner=req["owner"],
            txn=req["txn"],
            decision=req["decision"],
            cts=req["cts"],
        )
    if tag == "AbortCell":
        return AbortCell(owner=req["owner"], txn=req["txn"], cell=req["cell"])
    if tag == "Acquire":
        return Acquire(req["owner"])
    if tag == "Release":
        return Release(req["owner"])
    if tag == "Park":
        return Park(req["txn"], req["reason"])
    if tag == "Wake":
        return Wake(req["txn"])
    if tag == "Recover":
        return Recover()
    if tag == "RequestResolution":
        return RequestResolution(req["txn"])
    if tag == "Retry":
        return Retry()
    raise ValueError(f"Unknown Tessera request tag from AILANG: {tag!r}")


def _decode_return(ret: dict[str, Any]) -> object:
    tag = ret["tag"]
    if tag == "None":
        return None
    if tag == "Bool":
        return bool(ret["value"])
    if tag == "String":
        return str(ret["value"])
    if tag == "Tx":
        return Transaction(ret["txn"], int(ret["readTs"]))
    if tag == "Decision":
        return (str(ret["decision"]), int(ret["cts"]))
    raise ValueError(f"Unknown return tag from AILANG: {tag!r}")


def _encode_yield_result(val: object) -> dict[str, Any]:
    if val is None:
        return {"tag": "None"}
    if isinstance(val, bool):
        return {"tag": "Bool", "value": val}
    if isinstance(val, int):
        return {"tag": "Int", "value": val}
    raise ValueError(f"Unsupported yield result from driver: {val!r}")


class Transaction:
    """Plain client handle that survives instance crashes."""

    def __init__(self, txn: str, read_ts: int, writes=None) -> None:
        self.txn = txn
        self.read_ts = read_ts
        self.writes: dict[tuple[str, str], str] = (
            dict(writes) if writes is not None else {}
        )


_LIVE_PROCS: list[subprocess.Popen[str]] = []


def _cleanup_procs() -> None:
    for p in _LIVE_PROCS:
        if p.poll() is None:
            try:
                if p.stdin:
                    p.stdin.close()
                p.terminate()
            except OSError:
                pass


atexit.register(_cleanup_procs)


class AilangInstance:
    """Thin Tessera Instance delegating all protocol logic to AILANG."""

    def __init__(self, runtime: Any) -> None:
        self.runtime = runtime
        self._next_conv = 0
        self._closed = False
        bridge_path = Path(_bridge_entry()).resolve()
        cwd = str(bridge_path.parent.parent)
        rel_bridge = str(bridge_path.relative_to(cwd))
        self._proc = subprocess.Popen(
            [_find_ailang_bin(), "run", "--caps", "IO", "--entry", "main", rel_bridge],
            stdin=subprocess.PIPE,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            bufsize=1,
            cwd=cwd,
        )
        _LIVE_PROCS.append(self._proc)
        init_resp = self._rpc({"op": "init", "epoch": runtime.epoch()})
        if init_resp.get("kind") != "ok":
            self.close()
            raise RuntimeError(f"AILANG init failed: {init_resp}")

    def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        proc = getattr(self, "_proc", None)
        if proc is None:
            return
        try:
            if proc.stdin and not proc.stdin.closed:
                proc.stdin.close()
        except OSError:
            pass
        if proc.poll() is None:
            try:
                proc.terminate()
                proc.wait(timeout=1.0)
            except Exception:
                try:
                    proc.kill()
                    proc.wait(timeout=1.0)
                except Exception:
                    pass
        try:
            _LIVE_PROCS.remove(proc)
        except ValueError:
            pass

    def __del__(self) -> None:
        self.close()

    def _rpc(self, msg: dict[str, Any]) -> dict[str, Any]:
        assert self._proc.stdin is not None and self._proc.stdout is not None
        self._proc.stdin.write(json.dumps(msg, separators=(",", ":")) + "\n")
        self._proc.stdin.flush()
        line = self._proc.stdout.readline()
        if not line:
            err = self._proc.stderr.read() if self._proc.stderr else ""
            raise RuntimeError(f"AILANG bridge process exited unexpectedly: {err}")
        return json.loads(line)

    def _drive(
        self,
        method: str,
        args: dict[str, Any],
        cell: str | None = None,
        key: str | None = None,
    ) -> Generator[object, object, object]:
        self._next_conv += 1
        conv_id = self._next_conv
        resp = self._rpc(
            {
                "op": "start",
                "conv": conv_id,
                "method": method,
                "args": args,
                "runtime": _runtime_snapshot(self.runtime, cell, key),
            }
        )
        while True:
            kind = resp["kind"]
            if kind == "yield":
                req = _decode_request(resp["req"])
                yield_res = yield req
                resp = self._rpc(
                    {
                        "op": "resume",
                        "conv": conv_id,
                        "result": _encode_yield_result(yield_res),
                        "runtime": _runtime_snapshot(self.runtime, cell, key),
                    }
                )
            elif kind == "return":
                return _decode_return(resp["ret"])
            elif kind == "error":
                raise ValueError(resp["msg"])
            else:
                raise RuntimeError(f"Invalid AILANG response kind: {resp!r}")

    def begin(self, txn: str, read_ts: int):
        return (yield from self._drive("begin", {"txn": txn, "readTs": read_ts}))

    def write(self, tx: Transaction, cell: str, key: str, value: str):
        tx.writes[(cell, key)] = value
        return (
            yield from self._drive(
                "write",
                {"tx": _encode_tx(tx), "cell": cell, "key": key, "value": value},
            )
        )

    def read(self, tx: Transaction, cell: str, key: str):
        return (
            yield from self._drive(
                "read",
                {"tx": _encode_tx(tx), "cell": cell, "key": key},
                cell=cell,
                key=key,
            )
        )

    def attempt_read(self, tx: Transaction, cell: str, key: str):
        return (
            yield from self._drive(
                "attempt_read",
                {"tx": _encode_tx(tx), "cell": cell, "key": key},
                cell=cell,
                key=key,
            )
        )

    def prepare(self, tx: Transaction):
        return (yield from self._drive("prepare", {"tx": _encode_tx(tx)}))

    def decide(self, tx: Transaction, commit_ts: int | None = None):
        args: dict[str, Any] = {"tx": _encode_tx(tx)}
        if commit_ts is not None:
            args["commitTs"] = commit_ts
        return (yield from self._drive("decide", args))

    def apply(self, txn: str, cell: str):
        return (yield from self._drive("apply", {"txn": txn, "cell": cell}))

    def abort(self, tx: Transaction):
        return (yield from self._drive("abort", {"tx": _encode_tx(tx)}))

    def commit(self, tx: Transaction, commit_ts: int | None = None):
        args: dict[str, Any] = {"tx": _encode_tx(tx)}
        if commit_ts is not None:
            args["commitTs"] = commit_ts
        return (yield from self._drive("commit", args))

    def acquire(self, txn: str):
        return (yield from self._drive("acquire", {"txn": txn}))

    def release(self, txn: str):
        return (yield from self._drive("release", {"txn": txn}))

    def park(self, txn: str, reason: str):
        return (yield from self._drive("park", {"txn": txn, "reason": reason}))

    def wake(self, txn: str):
        return (yield from self._drive("wake", {"txn": txn}))

    def pump(self):
        return (yield from self._drive("pump", {}))

    def recover(self):
        return (yield from self._drive("recover", {}))


def instance_factory(runtime: Any):
    """Return a zero-argument factory building an AILANG-backed Instance."""

    def create() -> AilangInstance:
        return AilangInstance(runtime)

    return create
