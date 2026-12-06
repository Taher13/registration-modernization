# CA duplicate-delivery test

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2004 deals, every `deal.delivered` event delivered twice (4008 events), `registration-svc` killed with SIGKILL (kill -9) 5 times and restarted. Took 51 s.

Expected submissions come from the Rails golden output; observed submissions are the mock services' ledgers (the mocks never deduplicate, so every POST is counted).

| Submission | Due | Exactly one | Missing | Duplicated | Not due | Sent when not due |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Temporary tags | 1981 | 1981 | 0 | 0 | 23 | 0 |
| Lien filings | 763 | 763 | 0 | 0 | 1241 | 0 |
| Registration applications | 1697 | 1697 | 0 | 0 | 307 | 0 |
| Title applications | 1697 | 1697 | 0 | 0 | 307 | 0 |

## Kill points

Seed `20250707`; a work item is a stored packet or a sent submission (8142 in total).

| # | Work item | Packets stored | Submissions sent | Rows in flight at the kill |
| ---: | ---: | ---: | ---: | ---: |
| 1 | 755 | 489 | 449 | 23 |
| 2 | 985 | 489 | 619 | 15 |
| 3 | 2454 | 796 | 1815 | 12 |
| 4 | 2566 | 796 | 1867 | 13 |
| 5 | 5694 | 2004 | 3778 | 19 |

## Final state

- Packets stored: 2004 of 2004
- Outbox rows failed: 0; DLQ records: 0
