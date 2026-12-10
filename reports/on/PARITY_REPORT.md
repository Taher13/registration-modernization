# ON parity: Go vs Rails golden output

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2012 of 2012 deals identical (canonical JSON of packet and submissions). Took 1.3 s.

| Count | Value |
| --- | ---: |
| Corpus deals (corpus/on/base.jsonl, corpus/on/targeted.jsonl) | 2012 |
| Golden records (`golden/on/golden.jsonl`) | 2012 |
| Go results | 2012 |
| Identical | 2012 |
| Different | 0 |
| Missing from Go | 0 |
| Unexpected in Go | 0 |

## Edge cases

| Case | Deals | Different | Example deal |
| --- | ---: | ---: | --- |
| Lease | 318 | 0 | `ON-00007` |
| Lien method: none | 1131 | 0 | `ON-00001` |
| Lien method: ppsa | 881 | 0 | `ON-00005` |
| Out-of-jurisdiction buyer | 314 | 0 | `ON-00045` |
| Rounding: exact half cent at a 0.65% rate | 2 | 0 | `ON-T0003` |
| Rounding: fractional cents at a 0.65% rate | 1998 | 0 | `ON-00001` |
| Timezone: UTC date differs from Pacific date | 984 | 0 | `ON-00002` |

## Differences (up to 20 deals)

None.
