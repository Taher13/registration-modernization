# CA shadow run

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2004 of 2004 deals compared, 0 mismatches, 0 Go real submissions. Took 135 s.

CA was routed `shadow` in `tmp/facade/routes.yaml` for the run (the committed `deploy/facade/routes.yaml` is unchanged). Every deal was created and registered through the facade: Rails answered and made the real submissions, the Go core computed the same deal and recorded what it would send in `shadow_submissions`, and the comparator diffed both sides.

| Counter | Value |
| --- | ---: |
| Deals replayed | 2004 |
| Replay rate | 17.7 deals/s (target 20) |
| Request errors | 0 |
| Deals mirrored (Rails side captured) | 2004 |
| Go shadow packets | 2004 |
| Compared | 2004 |
| Matched | 2004 |
| Mismatched | 0 |
| Go real submissions (mock ledgers, Go client, CA) | 0 |

Mismatches, if any, are listed side by side at http://localhost:8080/shadow while the stack is up.
