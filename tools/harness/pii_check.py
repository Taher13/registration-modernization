#!/usr/bin/env python3.11
"""make pii-check J=<j>: scan the Go side's logs, topics, DLQ and shadow tables for personal data."""
from __future__ import annotations

import collections
import json
import re
import sys
from pathlib import Path

import psycopg
import yaml

sys.path.insert(0, str(Path(__file__).resolve().parents[2]))
from tools.harness import common as c  # noqa: E402

TOKEN = re.compile(r"^tok_[0-9a-f]{16}$")
SHADOW_TABLES = ["shadow_packets", "shadow_submissions", "shadow_rails", "shadow_comparisons"]


class Scanner:
    def __init__(self, j: str):
        go = yaml.safe_load((c.ROOT / "go-services/pii.yaml").read_text())
        rails = yaml.safe_load((c.ROOT / "rails-app/pii.yaml").read_text())
        self.fields = set(go["personal_fields"]) | {f.split(".")[-1] for f in rails["personal_fields"]}
        self.patterns = {k: re.compile(v) for k, v in go["patterns"].items()}
        self.markers = set(go["whole_deal_markers"])
        self.values: dict[str, str] = {}
        for d in c.corpus(j):
            b = d["buyer"]
            if b.get("driver_licence_number"):
                self.values[b["driver_licence_number"]] = "driver_licence_number (corpus value)"
            if b.get("type") != "business" and b.get("name"):
                self.values[b["name"]] = "buyer name (corpus value)"
            if b.get("address", {}).get("street"):
                self.values[b["address"]["street"]] = "street (corpus value)"
        self.value_re = re.compile("|".join(re.escape(v) for v in sorted(self.values, key=len, reverse=True))) if self.values else None
        self.hits: list[tuple[str, str, str]] = []
        self.scanned = collections.Counter()

    def scan_text(self, source: str, text: str) -> None:
        self.scanned[source] += 1
        for rule, pattern in self.patterns.items():
            m = pattern.search(text)
            if m:
                self.hit(source, rule, text, m.group(0))
        if self.value_re:
            m = self.value_re.search(text)
            if m:
                self.hit(source, self.values[m.group(0)], text, m.group(0))
        try:
            doc = json.loads(text)
        except ValueError:
            return
        self.scan_doc(source, doc, text)

    def scan_doc(self, source: str, doc, text: str, top: bool = True) -> None:
        if isinstance(doc, dict):
            if top and len(self.markers & set(doc)) >= 2:
                self.hit(source, "whole deal", text, ",".join(sorted(self.markers & set(doc))))
            for k, v in doc.items():
                if k in self.fields and not self.is_token(v):
                    self.hit(source, f"personal field `{k}` not tokenized", text, json.dumps(v))
                self.scan_doc(source, v, text, top=False)
        elif isinstance(doc, list):
            for v in doc:
                self.scan_doc(source, v, text, top=False)

    @staticmethod
    def is_token(v) -> bool:
        if v is None or v == "" or v == []:
            return True
        if isinstance(v, str):
            return bool(TOKEN.match(v))
        if isinstance(v, list):
            return all(Scanner.is_token(x) for x in v)
        return False

    def hit(self, source: str, rule: str, text: str, match: str) -> None:
        masked = match[:2] + "*" * max(len(match) - 2, 0)
        self.hits.append((source, rule, masked))


def self_test(j: str) -> bool:
    s = Scanner(j)
    s.scan_text("self-test", '{"msg":"x","driver_licence_number":"D1234567"}')
    s.scan_text("self-test", "ssn 123-45-6789")
    s.scan_text("self-test", '{"buyer":{},"price_cents":1}')
    return len({h[1] for h in s.hits}) >= 4


def main() -> int:
    j = c.jurisdiction_arg()
    s = Scanner(j)
    c.log("scanning Go logs")
    logs = c.compose("logs", "--no-color", "--no-log-prefix", "registration-svc", "facade", capture=True).stdout
    for line in logs.splitlines():
        if line.strip():
            s.scan_text("Go service logs", line)
    c.log("scanning Kafka topics")
    for line in c.regctl("dump-topics", capture=True).stdout.splitlines():
        rec = json.loads(line)
        source = "DLQ (registration.dlq)" if rec["topic"] == "registration.dlq" else f"topic {rec['topic']}"
        s.scan_text(source, json.dumps(rec["value"]))
    c.log("scanning shadow tables")
    with psycopg.connect(c.GO_DB) as conn:
        for table in SHADOW_TABLES:
            for (row,) in conn.execute(f"SELECT row_to_json(t)::text FROM {table} t"):
                s.scan_text(f"table {table}", row)
    detector_ok = self_test(j)

    ok = not s.hits and detector_ok
    lines = [f"# {j.upper()} PII check", "", c.DISCLAIMER, "",
             f"**{'PASS' if ok else 'FAIL'}**: {len(s.hits)} hits in {sum(s.scanned.values())} scanned records.", "",
             "Rules come from `go-services/pii.yaml` and `rails-app/pii.yaml`: personal fields must be HMAC tokens, "
             "SSN-shaped strings, full dates of birth and driver's licence numbers must not appear, every corpus "
             "buyer name, street and licence number is searched for verbatim, and no record may be a whole deal.", "",
             "| Source | Records scanned |", "| --- | ---: |"]
    for source in ["Go service logs", "DLQ (registration.dlq)"] + sorted(k for k in s.scanned if k.startswith("topic ")) + [f"table {t}" for t in SHADOW_TABLES]:
        lines.append(f"| {source} | {s.scanned.get(source, 0)} |")
    lines += ["", f"Detector self-test (planted licence number, SSN and whole deal are caught): {'passed' if detector_ok else 'FAILED'}.", "",
              "## Hits", ""]
    if not s.hits:
        lines.append("None.")
    else:
        lines += ["| Source | Rule | Match (masked) |", "| --- | --- | --- |"]
        for source, rule, masked in s.hits[:200]:
            lines.append(f"| {source} | {rule} | `{masked}` |")
    c.write_report(j, "PII_CHECK.md", lines)
    print(f"pii-check {j.upper()}: {'PASS' if ok else 'FAIL'} ({len(s.hits)} hits)")
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
