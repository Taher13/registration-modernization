#!/usr/bin/env python3.11
"""make parity J=<j>: run the corpus through the Go rules and compare with the Rails golden output."""
from __future__ import annotations

import collections
import json
import sys
import time
from datetime import datetime
from zoneinfo import ZoneInfo

sys.path.insert(0, str(__import__("pathlib").Path(__file__).resolve().parents[2]))
from tools.harness import common as c  # noqa: E402

PACIFIC = ZoneInfo("America/Los_Angeles")


def edge_cases(deal: dict, gold: dict) -> list[str]:
    cases = []
    taxable = deal["price_cents"] - deal.get("trade_in_cents", 0)
    if taxable * 65 % 10000 == 5000:
        cases.append("Rounding: exact half cent at a 0.65% rate")
    elif taxable * 65 % 10000:
        cases.append("Rounding: fractional cents at a 0.65% rate")
    delivered = datetime.fromisoformat(deal["delivery_at"].replace("Z", "+00:00"))
    if delivered.date() != delivered.astimezone(PACIFIC).date():
        cases.append("Timezone: UTC date differs from Pacific date")
    if deal["buyer"].get("residence_jurisdiction") != deal["delivery_jurisdiction"]:
        cases.append("Out-of-jurisdiction buyer")
    if deal["buyer"].get("type") == "lease":
        cases.append("Lease")
    method = ((gold.get("packet") or {}).get("lien_filing") or {}).get("method") or "none"
    cases.append(f"Lien method: {method}")
    return cases


def main() -> int:
    j = c.jurisdiction_arg()
    started = time.time()
    ported = c.go_rules_ported(j)
    deals = c.corpus(j) if ported else []
    if ported and not deals:
        sys.exit(f"no corpus for {j}: run make corpus J={j}")
    proc = c.compose("run", "--rm", "-T", "--no-deps", "regctl", "compute",
                     stdin="".join(json.dumps(d) + "\n" for d in deals), check=False, capture=True) if ported else None
    if not ported or proc.returncode == c.REGCTL_NOT_PORTED_EXIT:
        print(c.NOT_PORTED)
        c.write_report(j, "PARITY_REPORT.md", [f"# {j.upper()} parity", "", c.DISCLAIMER, "",
                                               f"**FAIL**: {c.NOT_PORTED}.", ""])
        return 1
    if proc.returncode != 0:
        sys.exit(f"regctl compute failed: {proc.stderr.strip()}")
    go = {r["deal_id"]: r for r in (json.loads(l) for l in proc.stdout.splitlines() if l.strip())}
    gold = {g["deal_id"]: g for g in c.golden(j)}
    by_id = {d["deal_id"]: d for d in deals}

    mismatches, missing = [], []
    cases = collections.defaultdict(lambda: [0, 0, None])
    for deal_id, expected in gold.items():
        actual = go.get(deal_id)
        if actual is None:
            missing.append(deal_id)
            continue
        expected_cmp = {"packet": expected.get("packet"), "submissions": {s["idempotency_key"]: s for s in expected.get("submissions", [])}}
        actual_cmp = {"packet": actual.get("packet"), "submissions": {s["idempotency_key"]: s for s in actual.get("submissions", [])}}
        diffs = c.diff("", json.loads(json.dumps(expected_cmp)), json.loads(json.dumps(actual_cmp)), [])
        if "intake_errors" in expected:
            diffs.append(("intake_errors", expected["intake_errors"], "Go accepted the deal"))
        for case in edge_cases(by_id[deal_id], expected):
            row = cases[case]
            row[0] += 1
            if diffs:
                row[1] += 1
                row[2] = row[2] or deal_id
        if diffs:
            mismatches.append((deal_id, diffs))
    extra = sorted(set(go) - set(gold))
    ok = not mismatches and not missing and not extra
    elapsed = time.time() - started

    lines = [f"# {j.upper()} parity: Go vs Rails golden output", "", c.DISCLAIMER, "",
             f"**{'PASS' if ok else 'FAIL'}**: {len(gold) - len(mismatches) - len(missing)} of {len(gold)} deals "
             f"identical (canonical JSON of packet and submissions). Took {elapsed:.1f} s.", "",
             "| Count | Value |", "| --- | ---: |",
             f"| Corpus deals ({', '.join(c.corpus_paths_in_repo(j))}) | {len(deals)} |",
             f"| Golden records (`golden/{j}/golden.jsonl`) | {len(gold)} |",
             f"| Go results | {len(go)} |",
             f"| Identical | {len(gold) - len(mismatches) - len(missing)} |",
             f"| Different | {len(mismatches)} |",
             f"| Missing from Go | {len(missing)} |",
             f"| Unexpected in Go | {len(extra)} |", "",
             "## Edge cases", "",
             "| Case | Deals | Different | Example deal |", "| --- | ---: | ---: | --- |"]
    for case in sorted(cases):
        total, bad, example = cases[case]
        example = example or next(d for d, g in gold.items() if case in edge_cases(by_id[d], g))
        lines.append(f"| {case} | {total} | {bad} | `{example}` |")
    lines += ["", "## Differences (up to 20 deals)", ""]
    if not mismatches and not missing and not extra:
        lines.append("None.")
    for deal_id, diffs in mismatches[:20]:
        lines += [f"### `{deal_id}`", "", "| Field | Rails | Go |", "| --- | --- | --- |"]
        for path, a, b in diffs[:10]:
            lines.append(f"| `{path}` | `{c.short(a)}` | `{c.short(b)}` |")
        lines.append("")
    if missing:
        lines.append(f"Missing from Go: {', '.join(f'`{d}`' for d in missing[:20])}")
    if extra:
        lines.append(f"Unexpected in Go: {', '.join(f'`{d}`' for d in extra[:20])}")
    c.write_report(j, "PARITY_REPORT.md", lines)
    print(f"parity {j.upper()}: {'PASS' if ok else 'FAIL'} ({len(mismatches)} different, {len(missing)} missing)")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
