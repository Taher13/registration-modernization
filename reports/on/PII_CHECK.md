# ON PII check

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 0 hits in 13673 scanned records.

Rules come from `go-services/pii.yaml` and `rails-app/pii.yaml`: personal fields must be HMAC tokens, SSN-shaped strings, full dates of birth and driver's licence numbers must not appear, every corpus buyer name, street and licence number is searched for verbatim, and no record may be a whole deal.

| Source | Records scanned |
| --- | ---: |
| Go service logs | 2008 |
| DLQ (registration.dlq) | 0 |
| topic deal.delivered | 2005 |
| table shadow_packets | 2005 |
| table shadow_submissions | 3645 |
| table shadow_rails | 2005 |
| table shadow_comparisons | 2005 |

Detector self-test (planted licence number, SSN and whole deal are caught): passed.

## Hits

None.
