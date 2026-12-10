# WA duplicate-delivery test

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2008 deals, every `deal.delivered` event delivered twice (4016 events), `registration-svc` killed with SIGKILL (kill -9) 5 times and restarted. Took 45 s.

Expected submissions come from the Rails golden output; observed submissions are the mock services' ledgers (the mocks never deduplicate, so every POST is counted).

| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Temporary tags | 1979 | 1979 | 0 | 0 | 29 | 0 |
| Lien filings | 752 | 752 | 0 | 0 | 1256 | 0 |
| Registration applications | 1723 | 1723 | 0 | 0 | 285 | 0 |
| Title applications | 1723 | 1723 | 0 | 0 | 285 | 0 |

## Kill points

Seed `20250707`; a work item is a stored packet or a sent submission (8185 in total).

| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 557 | 410 | 311 | 13 |
| 2 | 848 | 410 | 529 | 25 |
| 3 | 2494 | 931 | 1735 | 17 |
| 4 | 7072 | 2008 | 5176 | 17 |
| 5 | 7312 | 2008 | 5403 | 13 |

## Final state

- Packets stored: 2008 of 2008
- Outbox rows failed: 0; DLQ records: 0
