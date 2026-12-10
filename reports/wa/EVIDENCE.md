# WA demo-check evidence

Demo environment. Synthetic data. Rule values are invented.

**PASS** in 79 s. `make demo-check J=wa` runs the steps below; the slower shadow run is `make shadow J=wa` (`reports/wa/SHADOW.md`).

| Step | Result | Time | Detail | Report |
| --- | --- | ---: | --- | --- |
| Characterization check (Rails reproduces golden output) | PASS | 22 s | 2008 examples, 0 failures | [COVERAGE.md](COVERAGE.md) |
| Parity (Go vs Rails golden output) | PASS | 2 s | parity WA: PASS (0 different, 0 missing) | [PARITY_REPORT.md](PARITY_REPORT.md) |
| Duplicate delivery and kill -9 | PASS | 46 s | duplicate-test WA: PASS | [DUPLICATE_TEST.md](DUPLICATE_TEST.md) |
| PII check | PASS | 10 s | pii-check WA: PASS (0 hits) | [PII_CHECK.md](PII_CHECK.md) |

Branch coverage of the Rails rules by the corpus: [COVERAGE.md](COVERAGE.md); HTML in `coverage/`.
