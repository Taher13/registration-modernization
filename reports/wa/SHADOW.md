# WA shadow run

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2008 of 2008 deals compared, 0 mismatches, 0 Go real submissions. Took 133 s.

WA was routed `shadow` in `tmp/facade/routes.yaml` for the run (the committed `deploy/facade/routes.yaml` is unchanged). Every deal was created and registered through the facade: Rails answered and made the real submissions, the Go core computed the same deal and recorded what it would send in `shadow_submissions`, and the comparator diffed both sides.

| Counter | Value |
| --- | ---: |
| Deals replayed | 2008 |
| Replay rate | 19.6 deals/s (target 20) |
| Request errors | 0 |
| Deals mirrored (Rails side captured) | 2008 |
| Go shadow packets | 2008 |
| Compared | 2008 |
| Matched | 2008 |
| Mismatched | 0 |
| Go real submissions (mock ledgers, Go client, WA) | 0 |

Mismatches, if any, are listed side by side at http://localhost:8080/shadow while the stack is up.
