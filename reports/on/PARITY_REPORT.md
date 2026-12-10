# ON parity: Go vs Rails golden output

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2005 of 2005 deals identical (canonical JSON of packet and submissions). Took 1.3 s.

| Count | Value |
| --- | ---: |
| Corpus deals (corpus/on/base.jsonl, corpus/on/targeted.jsonl) | 2005 |
| Golden records (`golden/on/golden.jsonl`) | 2005 |
| Go results | 2005 |
| Identical | 2005 |
| Different | 0 |
| Missing from Go | 0 |
| Unexpected in Go | 0 |

## Edge cases

| Case | Deals | Different | Example deal |
| --- | ---: | ---: | --- |
| Lease | 316 | 0 | `ON-00007` |
| Lien method: none | 1126 | 0 | `ON-00001` |
| Lien method: ppsa | 879 | 0 | `ON-00005` |
| Out-of-jurisdiction buyer | 313 | 0 | `ON-00045` |
| Rounding: fractional cents at a 0.65% rate | 1998 | 0 | `ON-00001` |
| Timezone: UTC date differs from Pacific date | 983 | 0 | `ON-00002` |

## Differences (up to 20 deals)

None.
