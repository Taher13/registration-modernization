# WA parity: Go vs Rails golden output

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 2008 of 2008 deals identical (canonical JSON of packet and submissions). Took 2.1 s.

| Count | Value |
| --- | ---: |
| Corpus deals (corpus/wa/base.jsonl, corpus/wa/targeted.jsonl) | 2008 |
| Golden records (`golden/wa/golden.jsonl`) | 2008 |
| Go results | 2008 |
| Identical | 2008 |
| Different | 0 |
| Missing from Go | 0 |
| Unexpected in Go | 0 |

## Edge cases

| Case | Deals | Different | Example deal |
| --- | ---: | ---: | --- |
| Lease | 282 | 0 | `WA-00009` |
| Lien method: elt | 752 | 0 | `WA-00001` |
| Lien method: none | 1256 | 0 | `WA-00002` |
| Out-of-jurisdiction buyer | 258 | 0 | `WA-00008` |
| Rounding: exact half cent at a 0.65% rate | 2 | 0 | `WA-00132` |
| Rounding: fractional cents at a 0.65% rate | 2002 | 0 | `WA-00001` |
| Timezone: UTC date differs from Pacific date | 962 | 0 | `WA-00004` |

## Differences (up to 20 deals)

None.
