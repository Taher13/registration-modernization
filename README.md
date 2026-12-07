# registration-modernization

> **Demo environment. Synthetic data. Rule values are invented.**
> Every company, person, vehicle, address, licence number, fee and deadline here is fictional.
> VINs use the made-up manufacturer code `ZZZ`. Nothing describes any real jurisdiction's rules.

A mock of a car maker's vehicle registration and titling platform, part way through a rewrite
from a Ruby on Rails monolith to Go services with an event-driven core. The Go side ships one
jurisdiction at a time behind the existing system (strangler pattern), and every move is proven
against Rails with the same checks.

| Jurisdiction | Rules live in | Route on `main` |
| --- | --- | --- |
| California (CA) | Go (`go-services/internal/rules/ca`), Rails kept as reference | `go` |
| Florida (FL) | Rails | `rails` |
| Washington (WA) | Rails | `rails` |
| Ontario (ON) | Rails | `rails` |

## Quick start

Needs Docker with the Compose plugin and GNU make. Nothing else is installed on the host: Ruby,
Go and the Python 3.11 harness all run in containers.

```sh
make up                  # build and start everything
make demo-check J=ca     # characterization check, parity, duplicate delivery, PII scan (about 2 min)
make shadow J=ca         # full-stack shadow replay at about 20 deals/s
make down
```

| URL | What |
| --- | --- |
| http://localhost:8080 | Facade: the API entry point for dealers |
| http://localhost:8080/shadow | Shadow comparison page (per-jurisdiction counters, side-by-side mismatches) |
| http://localhost:3000/admin | Rails admin pages (server-rendered) |
| http://localhost:4001, :4002, :4003 | Mock DMV, ELT and PPSA services (`/ledger`, `/ledger/summary`) |
| http://localhost:8081 | Kafka UI (`make kafka-ui`) |

Seeded API tokens (synthetic): `west-dealer-token-0001` (West region: CA, WA) and
`east-dealer-token-0001` (East region: FL, ON).

```sh
curl -s -X POST localhost:8080/api/v1/deals -H 'Authorization: Bearer west-dealer-token-0001' \
  -H 'Content-Type: application/json' -d @<(head -1 corpus/ca/base.jsonl)
curl -s -X POST localhost:8080/api/v1/deals/<deal_id>/registration \
  -H 'Authorization: Bearer west-dealer-token-0001' -H 'X-Fake-Now: 2025-03-05T18:00:00Z'
```

## Architecture

```
dealer ──► facade (Go, :8080) ──rails──► Rails monolith (:3000) ──► mock DMV / ELT / PPSA
              │  reads deploy/facade/routes.yaml
              ├─shadow─► Rails answers and submits; Go computes the same deal and only records
              │          what it would send (shadow tables), never calling the mocks
              └──go────► deal.delivered on Kafka ──► registration-svc ──► packet + outbox rows
                                                       (one Postgres transaction)
                                                    outbox relay ──► mocks (idempotency keys)
                                                    ──► registration.packet.prepared,
                                                        temp_tag.issued, lien.filing.submitted,
                                                        registration.dlq
```

- **Rails** (`rails-app/`): Rails 7.1 API mode, Ruby 3.3, PostgreSQL 16, RSpec and SimpleCov
  (branch coverage). Token auth; users belong to a dealer region and only see that region's deals.
  Outside production, `X-Fake-Now` sets the clock for a request.
- **Go** (`go-services/`, Go 1.23): `internal/money` (integer cents, explicit half-up and
  half-even rounding), `internal/clock`, `internal/rules` (shared preparation plus
  `rules/ca`), `internal/adapters` (DMV, ELT, PPSA), `internal/outbox`, `cmd/registration-svc`,
  `cmd/facade` and `cmd/regctl` (harness helper). Fake time travels in the `fake_now` event field.
- **Broker**: Redpanda (Kafka API). Events carry identifiers, not personal data.
- **Mocks** (`mock-services/`): DMV, ELT and PPSA with ledgers; they do not deduplicate, so a
  duplicate send would be visible.
- **Exactly-once effects**: the outbox key is `deal_id:submission_type`. A row is marked
  in flight before it is sent; after a crash the relay asks the mock for the idempotency key
  before sending again.
- **Personal data**: `go-services/pii.yaml` and `rails-app/pii.yaml` declare personal fields and
  where cleartext may live. Shadow tables hold HMAC tokens; Go logs carry deal IDs and codes only.

## Moving a jurisdiction to Go

Follow `.agents/skills/port-jurisdiction/SKILL.md`. In short: characterize Rails first
(separate PR), port on a stacked branch, match Rails exactly, prove it with `make demo-check`, and
leave the route at `rails`. Owners for questions are in `docs/owners.md`.

| Command | Result |
| --- | --- |
| `make corpus J=<j>` | `corpus/<j>/base.jsonl` and `manifest.json` (deterministic seed, about 2,000 deals) |
| `make baseline-coverage J=<j>` | `tmp/baseline-coverage/<j>/`: branch coverage of the rules from the existing specs only (the "before" picture) |
| `make characterize J=<j>` | `golden/<j>/golden.jsonl`, `rails-app/spec/characterization/<j>_spec.rb`, `reports/<j>/COVERAGE.md`, `reports/<j>/coverage/` |
| `make parity J=<j>` | `reports/<j>/PARITY_REPORT.md`; exits non-zero on any difference, or with `Go rules not ported yet` |
| `make shadow J=<j>` | `reports/<j>/SHADOW.md`; asserts 0 mismatches and 0 Go real submissions |
| `make duplicate-test J=<j>` | `reports/<j>/DUPLICATE_TEST.md`; every event twice, five seeded `kill -9` restarts |
| `make pii-check J=<j>` | `reports/<j>/PII_CHECK.md`; fails on any hit |
| `make demo-check J=<j>` | `reports/<j>/EVIDENCE.md`; all of the above except shadow |
| `make test` | RSpec and Go unit tests |

## CI

`.github/workflows/ci.yml` builds the bundle and Go modules (both cached), runs RSpec and Go
tests, and on pull requests that touch `go-services/internal/rules/<j>` runs
`make demo-check J=<j>` and uploads `reports/<j>/`. The demo-check job fails on any parity
difference or PII hit; mark it as a required check in branch protection to block merges.
