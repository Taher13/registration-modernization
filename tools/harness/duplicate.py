#!/usr/bin/env python3.11
"""make duplicate-test J=<j>: deliver every deal.delivered event twice, kill -9 registration-svc at
five seeded points, restart it, and check that each external submission was made exactly once."""
from __future__ import annotations

import collections
import random
import re
import sys
import time
from pathlib import Path

import psycopg

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.harness import common as c  # noqa: E402

SEED = 20250707
KILLS = 5
TIMEOUT = 900


def progress(conn) -> dict:
    row = conn.execute("""
SELECT (SELECT count(*) FROM packets),
       count(*) FILTER (WHERE entry_type = 'submission' AND status = 'sent'),
       count(*) FILTER (WHERE status = 'in_flight'),
       count(*) FILTER (WHERE status = 'pending'),
       count(*) FILTER (WHERE status = 'failed')
FROM outbox""").fetchone()
    return dict(zip(["packets", "sent", "in_flight", "pending", "failed"], row))


def consumer_lag() -> int | None:
    proc = c.compose("exec", "-T", "redpanda", "rpk", "group", "describe", "registration-svc",
                     check=False, capture=True)
    m = re.search(r"TOTAL-LAG\s+(\d+)", proc.stdout or "")
    return int(m.group(1)) if m else None


def main() -> int:
    j = c.jurisdiction_arg()
    J = j.upper()
    if not c.go_rules_ported(j):
        print(c.NOT_PORTED)
        c.write_report(j, "DUPLICATE_TEST.md", [f"# {J} duplicate-delivery test", "", c.DISCLAIMER, "",
                                                f"**FAIL**: {c.NOT_PORTED}.", ""])
        return 1
    started = time.time()
    deals = c.corpus(j)
    gold = {g["deal_id"]: g for g in c.golden(j)}
    expected = {d: collections.Counter(s["idempotency_key"].split(":", 1)[1] for s in g.get("submissions", []))
                for d, g in gold.items()}
    total_subs = sum(sum(v.values()) for v in expected.values())

    c.log("preparing: stop registration-svc, reset Go state and mock ledgers")
    c.compose("stop", "registration-svc")
    c.regctl("reset")
    c.clear_ledgers()
    paths = c.corpus_paths_in_repo(j)
    c.regctl("load-deals", *paths)
    c.regctl("publish", "-times", "2", *paths)
    c.log(f"published {2 * len(deals)} deal.delivered events ({len(deals)} deals, each twice)")

    rng = random.Random(f"{SEED}:{j}")
    work = len(deals) + total_subs
    points = sorted(rng.sample(range(int(work * 0.05), int(work * 0.9)), KILLS))
    kills = []
    c.compose("start", "registration-svc")
    deadline = time.time() + TIMEOUT
    with psycopg.connect(c.GO_DB, autocommit=True) as conn:
        while points and time.time() < deadline:
            p = progress(conn)
            done = p["packets"] + p["sent"]
            if done >= points[0]:
                c.compose("kill", "-s", "SIGKILL", "registration-svc")
                after = progress(conn)
                kills.append({"point": points.pop(0), "packets": after["packets"], "sent": after["sent"],
                              "in_flight": after["in_flight"]})
                c.log(f"kill -9 #{len(kills)} at work item {kills[-1]['point']} "
                      f"(packets {after['packets']}, sent {after['sent']}, in flight {after['in_flight']})")
                c.compose("start", "registration-svc")
            else:
                time.sleep(0.02)
        stable_since = None
        while time.time() < deadline:
            p = progress(conn)
            settled = p["packets"] == len(deals) and p["in_flight"] == 0 and p["pending"] == 0 and consumer_lag() == 0
            if settled:
                stable_since = stable_since or time.time()
                if time.time() - stable_since > 3:
                    break
            else:
                stable_since = None
            time.sleep(0.5)
        final = progress(conn)

    c.log("reading mock ledgers")
    seen = collections.defaultdict(collections.Counter)
    for service in c.MOCKS:
        for e in c.ledger(service, client="go", jurisdiction=J):
            seen[e["deal_id"]][e["kind"]] += 1
    dlq = [l for l in c.regctl("dump-topics", capture=True).stdout.splitlines() if '"registration.dlq"' in l]

    def tally(kind: str) -> dict:
        due = [d for d in gold if expected[d][kind]]
        not_due = [d for d in gold if not expected[d][kind]]
        return {"due": len(due),
                "exactly_one": sum(seen[d][kind] == 1 for d in due),
                "missing": [d for d in due if seen[d][kind] == 0],
                "duplicated": [d for d in due if seen[d][kind] > 1],
                "unexpected": [d for d in not_due if seen[d][kind] > 0],
                "not_due": len(not_due)}

    kinds = {"temp_tag": "Temporary tags", "lien_filing": "Lien filings",
             "registration_application": "Registration applications", "title_application": "Title applications"}
    tallies = {k: tally(k) for k in kinds}
    ok = (len(kills) == KILLS and final["packets"] == len(deals) and final["failed"] == 0 and not dlq
          and all(not t["missing"] and not t["duplicated"] and not t["unexpected"] for t in tallies.values()))
    elapsed = time.time() - started

    lines = [f"# {J} duplicate-delivery test", "", c.DISCLAIMER, "",
             f"**{'PASS' if ok else 'FAIL'}**: {len(deals)} deals, every `deal.delivered` event delivered twice "
             f"({2 * len(deals)} events), `registration-svc` killed with SIGKILL (kill -9) {len(kills)} times and "
             f"restarted. Took {elapsed:.0f} s.", "",
             "Expected submissions come from the Rails golden output; observed submissions are the mock "
             "services' ledgers (the mocks never deduplicate, so every POST is counted).", "",
             "| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |",
             "| --- | ---: | ---: | ---: | ---: | ---: | ---: |"]
    for k, label in kinds.items():
        t = tallies[k]
        lines.append(f"| {label} | {t['due']} | {t['exactly_one']} | {len(t['missing'])} | {len(t['duplicated'])} | "
                     f"{t['not_due']} | {len(t['unexpected'])} |")
    lines += ["", "## Kill points", "", f"Seed `{SEED}`; a work item is a stored packet or a sent submission "
              f"({work} in total).", "", "| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |",
              "| ---: | ---: | ---: | ---: | ---: |"]
    for i, k in enumerate(kills, 1):
        lines.append(f"| {i} | {k['point']} | {k['packets']} | {k['sent']} | {k['in_flight']} |")
    lines += ["", "## Final state", "",
              f"- Packets stored: {final['packets']} of {len(deals)}",
              f"- Outbox rows failed: {final['failed']}; DLQ records: {len(dlq)}", ""]
    for k, t in tallies.items():
        for name in ("missing", "duplicated", "unexpected"):
            if t[name]:
                lines.append(f"- {kinds[k]} {name}: {', '.join(t[name][:20])}")
    c.write_report(j, "DUPLICATE_TEST.md", lines)
    print(f"duplicate-test {J}: {'PASS' if ok else 'FAIL'}")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
