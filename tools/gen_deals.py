#!/usr/bin/env python3.11
"""Deterministic synthetic deal corpus.

    python tools/gen_deals.py --jurisdiction CA            # writes corpus/ca/base.jsonl + manifest.json

Every value is invented: VINs use the made-up WMI "ZZZ", and names, addresses and driver's
licence numbers are generated. The same seed always produces byte-identical output.
"""
from __future__ import annotations

import argparse
import collections
import json
import random
import sys
from datetime import datetime, timedelta, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
VIN_ALPHABET = "ABCDEFGHJKLMNPRSTUVWXYZ0123456789"
MODELS = ["Sable", "Sable Touring", "Kestrel", "Kestrel Range", "Talon", "Talon Sport"]
FIRST = ["Ada", "Bo", "Cyra", "Dax", "Elin", "Fenn", "Gia", "Hale", "Ines", "Jory", "Kaia", "Lio",
         "Mira", "Nils", "Oona", "Pax", "Quin", "Rhea", "Soren", "Tova", "Ulla", "Vito", "Wren", "Yara"]
LAST = ["Quill", "Marrow", "Fenwick", "Ashdown", "Brindle", "Coldwater", "Dunmore", "Elsworth",
        "Farrow", "Galloway", "Hartwell", "Ingram", "Juniper", "Kestrel", "Larkin", "Mosswood"]
STREETS = ["Maple Row", "Cinder Lane", "Harbor Loop", "Quartz Way", "Willow Bend", "Juniper Court",
           "Lantern Street", "Orchard Path", "Pebble Drive", "Saltmarsh Road"]
CITIES = ["Lakeview", "Pinecrest", "Riverbend", "Stonebridge", "Fairhaven", "Brookfield", "Elmstead"]
BUSINESSES = ["Bluebird Courier LLC", "Tidewater Plumbing Co", "Northwind Catering Inc", "Copperleaf Florists"]
LIENHOLDERS = [("Harborview Credit Union", "ELT-HCU"), ("Summit Auto Finance", "ELT-SAF"),
               ("Northgate Lending", "ELT-NGL")]
LESSORS = ["Brightline Leasing Trust", "Keystone Lease Co"]

CA_COUNTIES = ["Alameda", "Contra Costa", "Fresno", "Los Angeles", "Orange", "Riverside", "Sacramento",
               "San Bernardino", "San Diego", "San Francisco", "San Mateo", "Santa Clara", "Ventura"]
FL_COUNTIES = ["Miami-Dade", "Broward", "Hillsborough", "Orange", "Duval", "Pinellas"]
WA_TRANSIT_ZIPS = ["98101", "98102", "98103", "98104", "98105", "98109", "98112", "98115", "98122",
                   "98004", "98005", "98033", "98402", "98405", "98201"]

PROFILES = {
    "CA": {"counties": CA_COUNTIES, "other_counties": ["Humboldt", "Inyo", "Modoc"], "zip": "9{:04d}",
           "elsewhere": ["NV", "OR", "AZ"]},
    "FL": {"counties": FL_COUNTIES, "other_counties": ["Alachua", "Leon", "Monroe"], "zip": "3{:04d}",
           "elsewhere": ["GA", "AL"]},
    "WA": {"counties": ["King", "Pierce", "Snohomish", "Spokane", "Clark"], "other_counties": [], "zip": "9{:04d}",
           "elsewhere": ["OR", "ID"]},
    "ON": {"counties": [], "other_counties": [], "zip": None, "elsewhere": ["QC", "MB"]},
}


def vin(rng: random.Random) -> str:
    return "ZZZ" + "".join(rng.choice(VIN_ALPHABET) for _ in range(14))


def licence(rng: random.Random, residence: str) -> str:
    d = lambda n: "".join(str(rng.randrange(10)) for _ in range(n))
    letter = rng.choice("ABCDEFGHJKLMNPRSTUVWXYZ")
    if residence == "FL":
        return f"{letter}{d(3)}-{d(3)}-{d(2)}-{d(3)}-{d(1)}"
    if residence == "WA":
        return "WDL" + "".join(rng.choice("ABCDEFGHJKLMNPRSTUVWXYZ0123456789") for _ in range(9))
    if residence in ("ON", "QC", "MB"):
        return f"{letter}{d(4)}-{d(5)}-{d(5)}"
    return f"{letter}{d(7)}"


def on_postal(rng: random.Random, valid: bool, spaced: bool) -> str:
    first, rest = "ABCEGHJKLMNPRSTVXY", "ABCEGHJKLMNPRSTVWXYZ"
    if not valid:
        return rng.choice(["Z9Z 9Z9", "12345", "M5V-2T6", "D1A 1A1"])
    code = f"{rng.choice(first)}{rng.randrange(10)}{rng.choice(rest)}"
    tail = f"{rng.randrange(10)}{rng.choice(rest)}{rng.randrange(10)}"
    return f"{code} {tail}" if spaced else code + tail


def delivery_time(rng: random.Random) -> datetime:
    day = datetime(2024, 9, 2, tzinfo=timezone.utc) + timedelta(days=rng.randrange(425))
    if rng.random() < 0.3:
        minute = rng.randrange(3 * 60, 8 * 60)  # 20:00-23:59 Pacific, the next day in UTC
    else:
        minute = rng.randrange(24 * 60)
    return day + timedelta(minutes=minute, seconds=rng.randrange(60))


def generate(j: str, count: int, seed: int) -> list[dict]:
    rng = random.Random(f"{seed}:{j}")
    prof = PROFILES[j]
    deals = []
    for n in range(1, count + 1):
        kind = rng.choices(["individual", "business", "lease"], weights=[70, 15, 15])[0]
        resident = rng.random() >= 0.15
        residence = j if resident else rng.choice(prof["elsewhere"])
        delivered = delivery_time(rng)
        r = rng.random()
        lag = rng.randrange(0, 3) if r < 0.6 else rng.randrange(3, 20) if r < 0.85 else rng.randrange(20, 45)
        fake_now = delivered + timedelta(days=lag, hours=rng.randrange(0, 12))

        address = {"street": f"{rng.randrange(10, 9999)} {rng.choice(STREETS)}", "city": rng.choice(CITIES)}
        buyer = {"type": kind}
        if kind == "business":
            buyer["name"] = rng.choice(BUSINESSES)
        else:
            buyer["name"] = f"{rng.choice(FIRST)} {rng.choice(LAST)}"

        if j == "ON":
            address["postal_code"] = on_postal(rng, valid=rng.random() >= 0.03, spaced=rng.random() < 0.8)
        elif j == "WA":
            address["postal_code"] = rng.choice(WA_TRANSIT_ZIPS) if rng.random() < 0.35 else f"98{rng.randrange(300, 999):03d}"
            if rng.random() < 0.1:
                address["postal_code"] += f"-{rng.randrange(10000):04d}"
        else:
            address["postal_code"] = prof["zip"].format(rng.randrange(10000))
        buyer["address"] = address
        if prof["counties"]:
            pool = prof["counties"] + prof["other_counties"]
            buyer["county"] = rng.choice(prof["counties"]) if rng.random() < 0.9 or not prof["other_counties"] else rng.choice(pool)
        buyer["residence_jurisdiction"] = residence
        buyer["has_prior_plate"] = rng.random() < 0.3
        if kind == "business" and rng.random() < 0.5:
            buyer["driver_licence_number"] = None
        elif rng.random() < 0.01:
            buyer["driver_licence_number"] = ""
        else:
            buyer["driver_licence_number"] = licence(rng, residence)

        price = rng.randrange(2_800_000, 14_000_000) if rng.random() < 0.93 else rng.randrange(15_000_001, 22_000_000)
        deal = {
            "deal_id": f"{j}-{n:05d}",
            "vin": vin(rng),
            "model": rng.choice(MODELS),
            "new_vehicle": True,
            "price_cents": price,
            "curb_weight_kg": rng.randrange(1_450, 3_600),
            "delivery_at": delivered.strftime("%Y-%m-%dT%H:%M:%SZ"),
            "delivery_jurisdiction": j,
            "buyer": buyer,
            "fake_now": fake_now.strftime("%Y-%m-%dT%H:%M:%SZ"),
        }
        if kind == "lease" and rng.random() >= 0.02:
            deal["lessor"] = {"name": rng.choice(LESSORS)}
        if rng.random() < 0.45:
            name, elt = rng.choice(LIENHOLDERS)
            deal["lienholder"] = {"name": name, "elt_id": elt}
        if rng.random() < 0.35:
            deal["trade_in_cents"] = rng.randrange(100_000, 2_500_000) if rng.random() < 0.97 else price + rng.randrange(1, 500_000)
        deals.append(deal)
    return deals


def manifest(deals: list[dict], seed: int) -> dict:
    dims: dict[str, collections.Counter] = collections.defaultdict(collections.Counter)
    for d in deals:
        b = d["buyer"]
        hour = int(d["delivery_at"][11:13])
        dims["buyer_type"][b["type"]] += 1
        dims["financed"][str("lienholder" in d).lower()] += 1
        dims["trade_in"][str("trade_in_cents" in d).lower()] += 1
        dims["lessor_present"][str("lessor" in d).lower()] += 1
        dims["model"][d["model"]] += 1
        dims["prior_plate"][str(b["has_prior_plate"]).lower()] += 1
        dims["resident"][str(b["residence_jurisdiction"] == d["delivery_jurisdiction"]).lower()] += 1
        dims["residence_jurisdiction"][b["residence_jurisdiction"]] += 1
        dims["county"][b.get("county") or "(none)"] += 1
        dims["postal_code_prefix"][b["address"]["postal_code"][:3]] += 1
        dims["delivery_hour_utc"][f"{hour:02d}"] += 1
        dims["late_evening_pacific"][str(3 <= hour < 8).lower()] += 1
        dims["driver_licence"]["missing" if not b.get("driver_licence_number") else "present"] += 1
        dims["high_value"][str(d["price_cents"] > 15_000_000).lower()] += 1
        lag = (datetime.fromisoformat(d["fake_now"]) - datetime.fromisoformat(d["delivery_at"])).days
        dims["days_to_registration"]["0-2" if lag < 3 else "3-19" if lag < 20 else "20+"] += 1
        if d["delivery_jurisdiction"] == "WA":
            dims["wa_transit_zip"][str(b["address"]["postal_code"][:5] in WA_TRANSIT_ZIPS).lower()] += 1
    return {"seed": seed, "deals": len(deals), "dimensions": {k: dict(sorted(v.items())) for k, v in sorted(dims.items())}}


def main(argv: list[str]) -> int:
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--jurisdiction", "-j", required=True, type=str.upper, choices=sorted(PROFILES))
    p.add_argument("--count", type=int, default=2000)
    p.add_argument("--seed", type=int, default=20250701)
    p.add_argument("--out", type=Path)
    args = p.parse_args(argv)
    out = args.out or ROOT / "corpus" / args.jurisdiction.lower()
    out.mkdir(parents=True, exist_ok=True)
    deals = generate(args.jurisdiction, args.count, args.seed)
    with (out / "base.jsonl").open("w") as fh:
        for d in deals:
            fh.write(json.dumps(d, sort_keys=True, separators=(",", ":")) + "\n")
    (out / "manifest.json").write_text(json.dumps(manifest(deals, args.seed), indent=2, sort_keys=True) + "\n")
    print(f"wrote {len(deals)} deals to {out / 'base.jsonl'}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
