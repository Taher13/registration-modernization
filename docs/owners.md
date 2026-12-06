# Owners

Who answers questions about each part of the registration platform. Names are fictional.

Questions found while porting a jurisdiction go in the PR's **Behaviour questions** section and are
routed to the owner below by mentioning their GitHub handle (fictional handles are listed; replace
them with real ones when the repository is used outside the demo).

| Area | Owner | Handle | Ask them about |
| --- | --- | --- | --- |
| California (CA) rules | Maya Okafor, West region compliance | `@west-registration-rules` | CA fees, county table, temporary tags, ELT deadlines |
| Washington (WA) rules | Lars Whitfield, West region compliance | `@west-registration-rules` | WA fee schedules and the 2025-07-01 change, transit-district ZIPs |
| Florida (FL) rules | Priya Castellano, East region compliance | `@east-registration-rules` | FL county surcharges, plate transfer, banker's rounding |
| Ontario (ON) rules | Tomas Reyes-Baird, East region compliance | `@east-registration-rules` | Ontario permits, plate portability, PPSA liens, postal codes |
| Shared Go seams (`internal/money`, `internal/clock`, `internal/adapters`, `internal/outbox`) | Platform core team | `@registration-platform-core` | Any change here; needs its own human-reviewed PR |
| Facade and routing (`deploy/facade/routes.yaml`) | Platform core team | `@registration-platform-core` | Moving a jurisdiction to `shadow` or `go` |
| Rails monolith (`rails-app/`) | Legacy registration team | `@registration-legacy` | Why Rails behaves the way it does; Rails changes |
| Security and personal data | Application security | `@registration-appsec` | Suspected security issues, personal data in logs or events |
| External services (DMV, ELT, PPSA contracts) | Integrations team | `@registration-integrations` | Payload fields, idempotency, deadlines |
