# ON duplicate-delivery test

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2005 deals, every `deal.delivered` event delivered twice (4010 events), `registration-svc` killed with SIGKILL (kill -9) 5 times and restarted. Took 43 s.

Expected submissions come from the Rails golden output; observed submissions are the mock services' ledgers (the mocks never deduplicate, so every POST is counted).

| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Temporary tags | 1137 | 1137 | 0 | 0 | 868 | 0 |
| Lien filings | 879 | 879 | 0 | 0 | 1126 | 0 |
| Registration applications | 0 | 0 | 0 | 0 | 2005 | 0 |
| Title applications | 0 | 0 | 0 | 0 | 2005 | 0 |

## Kill points

Seed `20250707`; a work item is a stored packet or a sent submission (5650 in total).

| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 1311 | 878 | 599 | 14 |
| 2 | 1413 | 878 | 639 | 25 |
| 3 | 1769 | 878 | 962 | 20 |
| 4 | 4092 | 1901 | 2395 | 6 |
| 5 | 4862 | 1901 | 3050 | 23 |

## Final state

- Packets stored: 2005 of 2005
- Outbox rows failed: 0; DLQ records: 0
