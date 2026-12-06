"""Shared helpers for the migration harness. Runs inside the Python 3.11 tools image."""
from __future__ import annotations

import json
import os
import subprocess
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
DISCLAIMER = "Demo environment. Synthetic data. Rule values are invented."
NOT_PORTED = "Go rules not ported yet"
REGCTL_NOT_PORTED_EXIT = 3

RAILS_URL = os.environ.get("RAILS_URL", "http://localhost:3000")
FACADE_URL = os.environ.get("FACADE_URL", "http://localhost:8080")
MOCKS = {
    "dmv": os.environ.get("MOCK_DMV_URL", "http://localhost:4001"),
    "elt": os.environ.get("MOCK_ELT_URL", "http://localhost:4002"),
    "ppsa": os.environ.get("MOCK_PPSA_URL", "http://localhost:4003"),
}
GO_DB = os.environ.get("GO_DATABASE_URL", "postgresql://registrar:registrar@localhost:55432/registration_go")
REGION_TOKENS = {"CA": "west-dealer-token-0001", "WA": "west-dealer-token-0001",
                 "FL": "east-dealer-token-0001", "ON": "east-dealer-token-0001"}
JURISDICTIONS = ("ca", "fl", "wa", "on")


def log(msg: str) -> None:
    print(f"[{time.strftime('%H:%M:%S')}] {msg}", flush=True)


def jurisdiction_arg() -> str:
    if len(sys.argv) < 2 or sys.argv[1].lower() not in JURISDICTIONS:
        sys.exit(f"usage: {Path(sys.argv[0]).name} <{'|'.join(JURISDICTIONS)}>")
    return sys.argv[1].lower()


def sh(cmd: list[str], *, check: bool = True, capture: bool = False, stdin: str | None = None,
       env: dict | None = None) -> subprocess.CompletedProcess:
    full_env = {**os.environ, **(env or {})}
    proc = subprocess.run(cmd, input=stdin, text=True, env=full_env, cwd=ROOT,
                          stdout=subprocess.PIPE if capture else None,
                          stderr=subprocess.PIPE if capture else None)
    if check and proc.returncode != 0:
        detail = (proc.stderr or "").strip()[-2000:] if capture else ""
        raise RuntimeError(f"{' '.join(cmd)} exited {proc.returncode} {detail}")
    return proc


def compose(*args: str, **kw) -> subprocess.CompletedProcess:
    return sh(["docker", "compose", *args], **kw)


def regctl(*args: str, **kw) -> subprocess.CompletedProcess:
    return compose("run", "--rm", "-T", "--no-deps", "regctl", *args, **kw)


def read_jsonl(path: Path) -> list[dict]:
    out = []
    for line in path.read_text().splitlines():
        line = line.strip()
        if line and not line.startswith(("#", "//")):
            out.append(json.loads(line))
    return out


def corpus_files(j: str) -> list[Path]:
    files = sorted((ROOT / "corpus" / j).glob("*.jsonl"))
    return sorted(files, key=lambda f: (f.name != "base.jsonl", f.name))


def corpus(j: str) -> list[dict]:
    return [d for f in corpus_files(j) for d in read_jsonl(f)]


def golden(j: str) -> list[dict]:
    path = ROOT / "golden" / j / "golden.jsonl"
    if not path.exists():
        raise SystemExit(f"no golden file for {j}: run make characterize J={j}")
    return read_jsonl(path)


def corpus_paths_in_repo(j: str) -> list[str]:
    return [str(f.relative_to(ROOT)) for f in corpus_files(j)]


def go_rules_ported(j: str) -> bool:
    """Ask the Go core to compute one deal; regctl exits 3 when the rules are not ported."""
    deals = corpus(j)
    if not deals:
        raise SystemExit(f"no corpus for {j}: run make corpus J={j}")
    proc = compose("run", "--rm", "-T", "--no-deps", "regctl", "compute",
                   stdin=json.dumps(deals[0]) + "\n", check=False, capture=True)
    if proc.returncode == REGCTL_NOT_PORTED_EXIT:
        return False
    if proc.returncode != 0:
        raise RuntimeError(f"regctl compute failed: {proc.stderr.strip()}")
    return True


def http(method: str, url: str, body=None, headers: dict | None = None, timeout: float = 30):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, method=method, headers={
        "Content-Type": "application/json", "Accept": "application/json", **(headers or {})})
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read()
            return resp.status, (json.loads(raw) if raw else None)
    except urllib.error.HTTPError as e:
        raw = e.read()
        try:
            return e.code, json.loads(raw)
        except ValueError:
            return e.code, raw.decode(errors="replace")


def wait_for(url: str, timeout: float = 180) -> None:
    deadline = time.time() + timeout
    while time.time() < deadline:
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                if resp.status < 500:
                    return
        except Exception:
            pass
        time.sleep(1)
    raise RuntimeError(f"{url} did not come up within {timeout:.0f} s")


def ledger(service: str, **filters) -> list[dict]:
    query = "&".join(f"{k}={v}" for k, v in filters.items())
    status, body = http("GET", f"{MOCKS[service]}/ledger?{query}", timeout=120)
    if status != 200:
        raise RuntimeError(f"{service} ledger returned {status}")
    return body


def clear_ledgers() -> None:
    for service, base in MOCKS.items():
        status, _ = http("DELETE", f"{base}/ledger")
        if status >= 300:
            raise RuntimeError(f"clearing {service} ledger returned {status}")


def diff(path: str, a, b, acc: list) -> list:
    if isinstance(a, dict) and isinstance(b, dict):
        for k in sorted(set(a) | set(b)):
            diff(f"{path}.{k}", a.get(k), b.get(k), acc)
    elif isinstance(a, list) and isinstance(b, list) and len(a) == len(b):
        for i, (x, y) in enumerate(zip(a, b)):
            diff(f"{path}[{i}]", x, y, acc)
    elif a != b:
        acc.append((path, a, b))
    return acc


def report_dir(j: str) -> Path:
    path = ROOT / "reports" / j
    path.mkdir(parents=True, exist_ok=True)
    return path


def write_report(j: str, name: str, lines: list[str]) -> Path:
    path = report_dir(j) / name
    path.write_text("\n".join(lines).rstrip() + "\n")
    log(f"wrote {path.relative_to(ROOT)}")
    return path


def short(value, limit: int = 120) -> str:
    text = json.dumps(value, sort_keys=True)
    return text if len(text) <= limit else text[: limit - 3] + "..."
