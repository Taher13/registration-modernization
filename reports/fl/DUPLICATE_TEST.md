# FL duplicate-delivery test

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2016 deals, every `deal.delivered` event delivered twice (4032 events), `registration-svc` killed with SIGKILL (kill -9) 5 times and restarted. Took 49 s.

Expected submissions come from the Rails golden output; observed submissions are the mock services' ledgers (the mocks never deduplicate, so every POST is counted).

| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Temporary tags | 1990 | 1990 | 0 | 0 | 26 | 0 |
| Lien filings | 758 | 758 | 0 | 0 | 1258 | 0 |
| Registration applications | 1678 | 1678 | 0 | 0 | 338 | 0 |
| Title applications | 1678 | 1678 | 0 | 0 | 338 | 0 |

## Kill points

Seed `20250707`; a work item is a stored packet or a sent submission (8120 in total).

| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 1576 | 916 | 876 | 24 |
| 2 | 2759 | 916 | 1940 | 24 |
| 3 | 3230 | 916 | 2419 | 25 |
| 4 | 4938 | 1663 | 3459 | 15 |
| 5 | 6940 | 1919 | 5249 | 8 |

## Final state

- Packets stored: 2016 of 2016
- Outbox rows failed: 0; DLQ records: 0
