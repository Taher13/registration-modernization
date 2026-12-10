# ON demo-check evidence

Demo environment. Synthetic data. Rule values are invented.

**PASS** in 87 s. `make demo-check J=on` runs the steps below; the slower shadow run is `make shadow J=on` (`reports/on/SHADOW.md`).

| Step | Result | Time | Detail | Report |
| --- | --- | ---: | --- | --- |
| Characterization check (Rails reproduces golden output) | PASS | 25 s | 2012 examples, 0 failures | [COVERAGE.md](COVERAGE.md) |
| Parity (Go vs Rails golden output) | PASS | 1 s | parity ON: PASS (0 different, 0 missing) | [PARITY_REPORT.md](PARITY_REPORT.md) |
| Duplicate delivery and kill -9 | PASS | 51 s | duplicate-test ON: PASS | [DUPLICATE_TEST.md](DUPLICATE_TEST.md) |
| PII check | PASS | 10 s | pii-check ON: PASS (0 hits) | [PII_CHECK.md](PII_CHECK.md) |

Branch coverage of the Rails rules by the corpus: [COVERAGE.md](COVERAGE.md); HTML in `coverage/`.
