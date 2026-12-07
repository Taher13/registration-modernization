#!/usr/bin/env python3.11
"""make shadow J=<j>: route the jurisdiction in shadow mode, replay its corpus through the facade at
about 20 deals per second, and require zero mismatches and zero real Go submissions."""
from __future__ import annotations

import concurrent.futures
import sys
import time
from pathlib import Path

import yaml

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.harness import common as c  # noqa: E402

RATE = 20.0
SETTLE_TIMEOUT = 600
SHADOW_ROUTES = "tmp/facade/routes.yaml"


def route_facade(routes_file: str | None) -> None:
    env = {"FACADE_ROUTES_FILE": f"/repo/{routes_file}"} if routes_file else {}
    c.compose("up", "-d", "--force-recreate", "--no-deps", "facade", env=env)
    c.wait_for(f"{c.FACADE_URL}/healthz")


def replay(deal: dict, token: str) -> tuple[str, str | None]:
    body = {k: v for k, v in deal.items() if k != "fake_now"}
    headers = {"Authorization": f"Bearer {token}", "X-Fake-Now": deal["fake_now"]}
    status, resp = c.http("POST", f"{c.FACADE_URL}/api/v1/deals", body, headers)
    if status != 201:
        return deal["deal_id"], f"create {status}: {c.short(resp)}"
    status, resp = c.http("POST", f"{c.FACADE_URL}/api/v1/deals/{deal['deal_id']}/registration", None, headers)
    if status not in (200, 201):
        return deal["deal_id"], f"registration {status}: {c.short(resp)}"
    return deal["deal_id"], None


def main() -> int:
    j = c.jurisdiction_arg()
    J = j.upper()
    if not c.go_rules_ported(j):
        print(c.NOT_PORTED)
        c.write_report(j, "SHADOW.md", [f"# {J} shadow run", "", c.DISCLAIMER, "", f"**FAIL**: {c.NOT_PORTED}.", ""])
        return 1
    deals = c.corpus(j)
    started = time.time()
    c.wait_for(f"{c.RAILS_URL}/up")

    c.log("resetting Rails deals, Go state and mock ledgers")
    c.compose("exec", "-T", "rails", "bin/rails", "runner", "script/reset_jurisdiction.rb", J)
    c.regctl("reset")
    c.clear_ledgers()
    c.compose("restart", "registration-svc")

    # BaseLoader keeps every key a string; safe_load would turn the ON key into the boolean True.
    routes = yaml.load((c.ROOT / "deploy/facade/routes.yaml").read_text(), Loader=yaml.BaseLoader)
    routes["jurisdictions"][J] = "shadow"
    path = c.ROOT / SHADOW_ROUTES
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(f"# Written by make shadow J={j}; the facade uses it only during the run.\n" + yaml.safe_dump(routes, sort_keys=False))
    route_facade(SHADOW_ROUTES)

    errors = []
    try:
        c.log(f"replaying {len(deals)} deals at {RATE:.0f}/s through the facade")
        t0 = time.time()
        with concurrent.futures.ThreadPoolExecutor(max_workers=16) as pool:
            futures = []
            for i, deal in enumerate(deals):
                delay = t0 + i / RATE - time.time()
                if delay > 0:
                    time.sleep(delay)
                futures.append(pool.submit(replay, deal, c.REGION_TOKENS[J]))
            for f in concurrent.futures.as_completed(futures):
                deal_id, err = f.result()
                if err:
                    errors.append((deal_id, err))
        replay_secs = time.time() - t0
        c.log(f"replayed in {replay_secs:.0f} s; waiting for the comparator")

        deadline = time.time() + SETTLE_TIMEOUT
        while True:
            _, stats = c.http("GET", f"{c.FACADE_URL}/shadow/stats.json")
            st = next(s for s in stats["jurisdictions"] if s["jurisdiction"] == J)
            if st["compared"] >= len(deals) - len(errors) or time.time() > deadline:
                break
            time.sleep(1)
    finally:
        route_facade(None)

    ok = (not errors and st["mirrored"] == len(deals) and st["compared"] == len(deals)
          and st["mismatched"] == 0 and st["go_real_submissions"] == 0)
    elapsed = time.time() - started
    lines = [f"# {J} shadow run", "", c.DISCLAIMER, "",
             f"**{'PASS' if ok else 'FAIL'}**: {st['compared']} of {len(deals)} deals compared, "
             f"{st['mismatched']} mismatches, {st['go_real_submissions']} Go real submissions. Took {elapsed:.0f} s.", "",
             f"{J} was routed `shadow` in `{SHADOW_ROUTES}` for the run (the committed `deploy/facade/routes.yaml` "
             "is unchanged). Every deal was created and registered through the facade: Rails answered and made the "
             "real submissions, the Go core computed the same deal and recorded what it would send in "
             "`shadow_submissions`, and the comparator diffed both sides.", "",
             "| Counter | Value |", "| --- | ---: |",
             f"| Deals replayed | {len(deals)} |",
             f"| Replay rate | {len(deals) / replay_secs:.1f} deals/s (target {RATE:.0f}) |",
             f"| Request errors | {len(errors)} |",
             f"| Deals mirrored (Rails side captured) | {st['mirrored']} |",
             f"| Go shadow packets | {st['go_shadow_packets']} |",
             f"| Compared | {st['compared']} |",
             f"| Matched | {st['matched']} |",
             f"| Mismatched | {st['mismatched']} |",
             f"| Go real submissions (mock ledgers, Go client, {J}) | {st['go_real_submissions']} |", "",
             f"Mismatches, if any, are listed side by side at {c.FACADE_URL}/shadow while the stack is up.", ""]
    if errors:
        lines += ["## Request errors", ""] + [f"- `{d}`: {e}" for d, e in errors[:20]]
    c.write_report(j, "SHADOW.md", lines)
    print(f"shadow {J}: {'PASS' if ok else 'FAIL'} ({st['mismatched']} mismatches, {st['go_real_submissions']} Go real submissions)")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
