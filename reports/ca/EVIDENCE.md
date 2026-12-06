# CA demo-check evidence

Demo environment. Synthetic data. Rule values are invented.

**PASS** in 104 s. `make demo-check J=ca` runs the steps below; the slower shadow run is `make shadow J=ca` (`reports/ca/SHADOW.md`).

| Step | Result | Time | Detail | Report |
| --- | --- | ---: | --- | --- |
| Characterization check (Rails reproduces golden output) | PASS | 39 s | 2004 examples, 0 failures | [COVERAGE.md](COVERAGE.md) |
| Parity (Go vs Rails golden output) | PASS | 2 s | parity CA: PASS (0 different, 0 missing) | [PARITY_REPORT.md](PARITY_REPORT.md) |
| Duplicate delivery and kill -9 | PASS | 52 s | duplicate-test CA: PASS | [DUPLICATE_TEST.md](DUPLICATE_TEST.md) |
| PII check | PASS | 12 s | pii-check CA: PASS (0 hits) | [PII_CHECK.md](PII_CHECK.md) |

Branch coverage of the Rails rules by the corpus: [COVERAGE.md](COVERAGE.md); HTML in `coverage/`.
