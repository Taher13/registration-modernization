# FL PII check

Demo environment. Synthetic data. Rule values are invented.

**PASS**: 0 hits in 21030 scanned records.

Rules come from `go-services/pii.yaml` and `rails-app/pii.yaml`: personal fields must be HMAC tokens, SSN-shaped strings, full dates of birth and driver's licence numbers must not appear, every corpus buyer name, street and licence number is searched for verbatim, and no record may be a whole deal.

| Source | Records scanned |
| --- | ---: |
| Go service logs | 12234 |
| DLQ (registration.dlq) | 0 |
| topic deal.delivered | 4032 |
| topic lien.filing.submitted | 758 |
| topic registration.packet.prepared | 2016 |
| topic temp_tag.issued | 1990 |
| table shadow_packets | 0 |
| table shadow_submissions | 0 |
| table shadow_rails | 0 |
| table shadow_comparisons | 0 |

Detector self-test (planted licence number, SSN and whole deal are caught): passed.

## Hits

None.
