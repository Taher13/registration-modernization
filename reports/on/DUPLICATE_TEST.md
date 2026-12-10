# ON duplicate-delivery test

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2012 deals, every `deal.delivered` event delivered twice (4024 events), `registration-svc` killed with SIGKILL (kill -9) 5 times and restarted. Took 43 s.

Expected submissions come from the Rails golden output; observed submissions are the mock services' ledgers (the mocks never deduplicate, so every POST is counted).

| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Temporary tags | 1140 | 1140 | 0 | 0 | 872 | 0 |
| Lien filings | 881 | 881 | 0 | 0 | 1131 | 0 |
| Registration applications | 0 | 0 | 0 | 0 | 2012 | 0 |
| Title applications | 0 | 0 | 0 | 0 | 2012 | 0 |

## Kill points

Seed `20250707`; a work item is a stored packet or a sent submission (5667 in total).

| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 1312 | 874 | 604 | 25 |
| 2 | 1414 | 874 | 659 | 3 |
| 3 | 1770 | 874 | 964 | 25 |
| 4 | 4093 | 1925 | 2372 | 20 |
| 5 | 4863 | 1925 | 3020 | 13 |

## Final state

- Packets stored: 2012 of 2012
- Outbox rows failed: 0; DLQ records: 0
