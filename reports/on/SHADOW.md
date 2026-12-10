# ON shadow run

Demo environment. Synthetic data. Rule values are invented.

**FAIL**: 2005 of 2005 deals compared, 1629 mismatches, 0 Go real submissions. Took 123 s.

ON was routed `shadow` in `tmp/facade/routes.yaml` for the run (the committed `deploy/facade/routes.yaml` is unchanged). Every deal was created and registered through the facade: Rails answered and made the real submissions, the Go core computed the same deal and recorded what it would send in `shadow_submissions`, and the comparator diffed both sides.

| Counter | Value |
| --- | ---: |
| Deals replayed | 2005 |
| Replay rate | 19.8 deals/s (target 20) |
| Request errors | 0 |
| Deals mirrored (Rails side captured) | 2005 |
| Go shadow packets | 2005 |
| Compared | 2005 |
| Matched | 376 |
| Mismatched | 1629 |
| Go real submissions (mock ledgers, Go client, ON) | 0 |

Mismatches, if any, are listed side by side at http://localhost:8080/shadow while the stack is up.
