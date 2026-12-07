---
name: port-jurisdiction
description: Move one jurisdiction's registration rules from the Rails monolith to the Go core so it behaves exactly like Rails, with characterization, parity, duplicate-delivery and PII evidence. Use when asked to port FL, WA, ON or any other jurisdiction to Go.
---

# Port one jurisdiction from Rails to Go

California (`go-services/internal/rules/ca`) is the finished template. Follow it. `J` below is the
lower-case jurisdiction code (`fl`, `wa`, `on`).

## Rules

- One jurisdiction per PR. Never port two at once.
- Match Rails exactly, including behaviour that looks wrong. Parity is the definition of done;
  the Go port is not the place to fix Rails.
- Never change Rails code just to raise coverage. Coverage comes from corpus deals.
- Do not touch the shared seams (`internal/money`, `internal/clock`, `internal/adapters`,
  `internal/outbox`) in a port PR. If the port needs a change there, open a separate PR for that
  change alone, ask for a human review from the platform core owner in `docs/owners.md`, and stack
  the port on it.
- Keep `deploy/facade/routes.yaml` at `rails` for the jurisdiction in the port PR. Moving it to
  `shadow` and then `go` is a human decision in later PRs.
- Anything suspicious (a likely bug, a dead branch, a fee that looks outdated, a security issue)
  goes under **Behaviour questions** in the PR, addressed to the owner from `docs/owners.md`.
  Port it as Rails does it.

## Steps

1. **Characterize before porting.**
   - `make corpus J=<j>` if `corpus/<j>/base.jsonl` does not exist (it is deterministic).
   - `make characterize J=<j>` writes `golden/<j>/golden.jsonl`,
     `rails-app/spec/characterization/<j>_spec.rb`, `reports/<j>/COVERAGE.md` and the HTML report
     in `reports/<j>/coverage/`.
   - Read the list of unreached branches in `COVERAGE.md`. For each branch that the jurisdiction
     can reach, add a deal to `corpus/<j>/targeted.jsonl`, preceded by a one-line `//` comment
     naming the file, method and branch it reaches (see `corpus/ca/targeted.jsonl`). Re-run
     `make characterize J=<j>` until only unreachable branches remain, and list those under
     **Coverage gaps** with the reason.
2. **Open the characterization PR first**: corpus, golden file, generated spec and coverage
   report only, no Go. Branch: `devin/<ts>-<j>-characterization`.
3. **Port on a stacked branch** based on the characterization branch:
   `devin/<ts>-<j>-go-rules`.
   - Create `go-services/internal/rules/<j>/<j>.go` implementing `rules.Policy`, mirroring
     `rails-app/app/rules/jurisdictions/<j>.rb` method by method and constant by constant. Copy
     any CSV the Rails rules read next to the Go file and `go:embed` it.
   - Use `money` for every amount (integer cents, the same rounding mode as Rails: `round(half: :even)`
     is `money.HalfEven`, the default `round` is `money.HalfUp`) and `clock` for every date (Rails
     `Time.zone` is Pacific; check which zone the Rails rules use).
   - Register it in `go-services/internal/rules/registry/registry.go`.
   - Write table-driven tests in `<j>_test.go` covering each branch you ported.
4. **Prove it.** `make demo-check J=<j>` must pass (characterization check, parity, duplicate
   delivery with kill -9, PII check). Also run `make shadow J=<j>`: it must show 0 mismatches and
   0 Go real submissions. Fix the Go side until parity is exact.
5. **Open the port PR** against the characterization branch, attaching `reports/<j>/EVIDENCE.md`,
   `PARITY_REPORT.md`, `DUPLICATE_TEST.md`, `PII_CHECK.md`, `SHADOW.md` and the coverage-gap summary.
6. **Record the proof.** After `make demo-check J=<j>` passes, make the executive proof recording
   for this jurisdiction exactly as in `docs/recording.md` (steps 1 to 6): set the jurisdiction to
   `shadow` in a local copy of `deploy/facade/routes.yaml` for the recording only and never commit
   that change (`git checkout deploy/facade/routes.yaml` afterwards). Attach the video to the port
   PR and add the exact commands you ran. If the recording fails or cannot be made, say so on the
   port PR with what failed; never block the port on it.

## PR description sections

Use exactly these headings:

- **Summary**: what moved and what did not (the route stays `rails`).
- **How it maps from Rails**: a table from each Rails method or constant to its Go counterpart.
- **Evidence**: demo-check result and duration, parity counts, shadow counters, duplicate-test
  table, PII result; link the CI run and the uploaded `reports-<j>` artifact, and the proof recording
  (or why it could not be made).
- **Coverage gaps**: unreached branches and why each cannot be reached for this jurisdiction.
- **Behaviour questions**: each suspected bug, dead branch, outdated fee or security issue, with
  the file and line, what Rails does, and the owner it is addressed to.
- **Open questions for reviewers**: anything else needing a decision.

## Useful commands

| Command | What it does |
| --- | --- |
| `make up` / `make down` | Start or stop the stack |
| `make parity J=<j>` | Go vs golden only (fast; no stack needed beyond images) |
| `make test` | RSpec and Go unit tests |
| `make kafka-ui` | Kafka UI on http://localhost:8081 |
| http://localhost:8080/shadow | Shadow comparison page |
