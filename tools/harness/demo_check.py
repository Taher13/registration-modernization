#!/usr/bin/env python3.11
"""make demo-check J=<j>: characterization check, parity, duplicate-delivery test and PII check,
summarized in reports/<j>/EVIDENCE.md. (The shadow run is separate: make shadow J=<j>.)"""
from __future__ import annotations

import subprocess
import sys
import time
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.harness import common as c  # noqa: E402

HARNESS = Path(__file__).resolve().parent


def characterization_check(j: str) -> tuple[bool, str]:
    spec = c.ROOT / "rails-app" / "spec" / "characterization" / f"{j}_spec.rb"
    if not spec.exists():
        return False, f"no characterization spec: run make characterize J={j}"
    proc = c.compose("run", "--rm", "-T", "-e", "RAILS_ENV=test", "rails", "sh", "-c",
                     f"bin/rails db:prepare >/dev/null && bundle exec rspec spec/characterization/{j}_spec.rb",
                     check=False, capture=True)
    summary = next((l for l in proc.stdout.splitlines() if " examples, " in l), proc.stdout.strip()[-300:])
    return proc.returncode == 0, summary


def run_step(script: str, j: str) -> tuple[bool, str]:
    proc = subprocess.run([sys.executable, str(HARNESS / script), j], cwd=c.ROOT, text=True,
                          stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    sys.stdout.write(proc.stdout)
    last = [l for l in proc.stdout.splitlines() if l.strip()]
    return proc.returncode == 0, last[-1] if last else ""


def main() -> int:
    j = c.jurisdiction_arg()
    J = j.upper()
    started = time.time()
    steps = [
        ("Characterization check (Rails reproduces golden output)", lambda: characterization_check(j), None),
        ("Parity (Go vs Rails golden output)", lambda: run_step("parity.py", j), "PARITY_REPORT.md"),
        ("Duplicate delivery and kill -9", lambda: run_step("duplicate.py", j), "DUPLICATE_TEST.md"),
        ("PII check", lambda: run_step("pii_check.py", j), "PII_CHECK.md"),
    ]
    results = []
    for name, fn, report in steps:
        c.log(f"== {name}")
        t = time.time()
        try:
            ok, detail = fn()
        except Exception as e:  # a failed step must not hide the others
            ok, detail = False, str(e)[-300:]
        results.append((name, ok, detail, time.time() - t, report))
        c.log(f"{'PASS' if ok else 'FAIL'} {name}: {detail}")
    ok = all(r[1] for r in results)
    total = time.time() - started
    lines = [f"# {J} demo-check evidence", "", c.DISCLAIMER, "",
             f"**{'PASS' if ok else 'FAIL'}** in {total:.0f} s. `make demo-check J={j}` runs the steps below; the "
             f"slower shadow run is `make shadow J={j}` (`reports/{j}/SHADOW.md`).", "",
             "| Step | Result | Time | Detail | Report |", "| --- | --- | ---: | --- | --- |"]
    for name, step_ok, detail, secs, report in results:
        link = f"[{report}]({report})" if report else f"[COVERAGE.md](COVERAGE.md)"
        lines.append(f"| {name} | {'PASS' if step_ok else 'FAIL'} | {secs:.0f} s | {detail.replace('|', '/')} | {link} |")
    lines += ["", f"Branch coverage of the Rails rules by the corpus: [COVERAGE.md](COVERAGE.md); HTML in `coverage/`.", ""]
    c.write_report(j, "EVIDENCE.md", lines)
    print(f"demo-check {J}: {'PASS' if ok else 'FAIL'} in {total:.0f} s")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
