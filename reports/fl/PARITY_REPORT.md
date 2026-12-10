# FL parity: Go vs Rails golden output

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2016 of 2016 deals identical (canonical JSON of packet and submissions). Took 1.2 s.

| Count | Value |
| --- | ---: |
| Corpus deals (corpus/fl/base.jsonl, corpus/fl/targeted.jsonl) | 2016 |
| Golden records (`golden/fl/golden.jsonl`) | 2016 |
| Go results | 2016 |
| Identical | 2016 |
| Different | 0 |
| Missing from Go | 0 |
| Unexpected in Go | 0 |

## Edge cases

| Case | Deals | Different | Example deal |
| --- | ---: | ---: | --- |
| Lease | 318 | 0 | `FL-00024` |
| Lien method: elt | 758 | 0 | `FL-00002` |
| Lien method: none | 1258 | 0 | `FL-00001` |
| Out-of-jurisdiction buyer | 315 | 0 | `FL-00003` |
| Rounding: exact half cent at a 0.65% rate | 4 | 0 | `FL-00362` |
| Rounding: fractional cents at a 0.65% rate | 2002 | 0 | `FL-00001` |
| Timezone: UTC date differs from Pacific date | 916 | 0 | `FL-00002` |

## Differences (up to 20 deals)

None.
