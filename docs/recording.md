# Recording the proof for a jurisdiction

A 2 to 3 minute screen recording for an executive audience that shows, on real runs, why a
jurisdiction is safe to move from Rails to Go. The CA recording was made this way; every port
records its own (see step 6 of `.agents/skills/port-jurisdiction/SKILL.md`). `J` is the
lower-case code, `JJ` the upper-case one.

## Setup (not recorded)

```sh
make up
docker compose --profile ui up -d kafka-ui        # the `ui` profile: Kafka UI on :8081
make baseline-coverage J=<j>                      # "before": existing specs only -> tmp/baseline-coverage/<j>/
sed -i 's/^  JJ: .*/  JJ: shadow/' deploy/facade/routes.yaml   # local only; never commit this
python3 -m venv ~/.venvs/md && ~/.venvs/md/bin/pip install rich
alias show='~/.venvs/md/bin/python -m rich.markdown'          # renders the reports in the terminal
```

- One terminal window, monospace font at 16 pt or more, light text on a dark background.
- Browser tabs, zoomed so text is readable when the video is scaled to 1024x768:
  `tmp/baseline-coverage/<j>/index.html`, http://localhost:8081 (Topics), http://localhost:8080/shadow.
- Do one off-camera run of the commands below first, so a failure is found before recording.

## What to record, in order

| # | Do | Annotation |
| ---: | --- | --- |
| 1 | Baseline report: open `<j>.rb`, scroll through covered (green) and missed (red) branches | "Today's tests cover N% of this state's rules" (overall branch %) |
| 2 | `make characterize J=<j>`; open `reports/<j>/coverage/index.html` on a file with misses; `show reports/<j>/COVERAGE.md` | "Every rule branch now pinned by a test" or "N branches left, each listed for a person" |
| 3 | `make shadow J=<j>`; once replay starts, Kafka UI `deal.delivered` messages (`"shadow": true`) | "Go core receives each delivered car and prepares its paperwork" |
| 4 | `/shadow`: counters rising, 0 mismatched, "Go real submissions" 0; open `/shadow/deals/<deal_id>` for a matched deal | "Rails still answers; Go runs alongside and is compared; Go sends nothing to the state" |
| 5 | `make duplicate-test J=<j>` (kill -9 lines and restarts visible); Kafka UI `registration.packet.prepared` and `temp_tag.issued`; `show reports/<j>/DUPLICATE_TEST.md` | "Every event delivered twice, service killed 5 times: still one temp tag and one lien filing per car" |
| 6 | `make parity J=<j> && make pii-check J=<j>`; `show reports/<j>/PARITY_REPORT.md`, `show reports/<j>/PII_CHECK.md` | "Zero differences from Rails; no personal data in logs or events" |

In shadow mode the Go core only writes shadow tables, so `registration.packet.prepared` and
`temp_tag.issued` are produced only when Go runs for real; that is why step 5, not step 3, shows them.
`pii-check` runs after `duplicate-test`, which resets Go state, so its shadow-table rows are 0.

## Rules

- Everything on screen is a real run from the same session. If a step fails, stop recording, report
  it, fix it as a normal code change and record again from step 1. Never re-stage or edit output.
- Do not skip or shorten harness steps for the video; idle time is compressed afterwards.

## Teardown

```sh
git checkout deploy/facade/routes.yaml
```
