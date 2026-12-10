# ON shadow run

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2005 of 2005 deals compared, 0 mismatches, 0 Go real submissions. Took 136 s.

ON was routed `shadow` in `tmp/facade/routes.yaml` for the run (the committed `deploy/facade/routes.yaml` is unchanged). Every deal was created and registered through the facade: Rails answered and made the real submissions, the Go core computed the same deal and recorded what it would send in `shadow_submissions`, and the comparator diffed both sides.

| Counter | Value |
| --- | ---: |
| Deals replayed | 2005 |
| Replay rate | 19.5 deals/s (target 20) |
| Request errors | 0 |
| Deals mirrored (Rails side captured) | 2005 |
| Go shadow packets | 2005 |
| Compared | 2005 |
| Matched | 2005 |
| Mismatched | 0 |
| Go real submissions (mock ledgers, Go client, ON) | 0 |

Mismatches, if any, are listed side by side at http://localhost:8080/shadow while the stack is up.
