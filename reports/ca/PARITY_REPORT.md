# CA parity: Go vs Rails golden output

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2004 of 2004 deals identical (canonical JSON of packet and submissions). Took 1.4 s.

| Count | Value |
| --- | ---: |
| Corpus deals (corpus/ca/base.jsonl, corpus/ca/targeted.jsonl) | 2004 |
| Golden records (`golden/ca/golden.jsonl`) | 2004 |
| Go results | 2004 |
| Identical | 2004 |
| Different | 0 |
| Missing from Go | 0 |
| Unexpected in Go | 0 |

## Edge cases

| Case | Deals | Different | Example deal |
| --- | ---: | ---: | --- |
| Lease | 318 | 0 | `CA-00001` |
| Lien method: elt | 763 | 0 | `CA-00004` |
| Lien method: none | 1241 | 0 | `CA-00001` |
| Out-of-jurisdiction buyer | 287 | 0 | `CA-00001` |
| Rounding: exact half cent at a 0.65% rate | 2 | 0 | `CA-T0003` |
| Rounding: fractional cents at a 0.65% rate | 2000 | 0 | `CA-00001` |
| Timezone: UTC date differs from Pacific date | 931 | 0 | `CA-00006` |

## Differences (up to 20 deals)

None.
