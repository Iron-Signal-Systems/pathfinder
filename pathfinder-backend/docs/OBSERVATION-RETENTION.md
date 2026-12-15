# Sensor observation storage and retention

C owns retained evidence; A and receiver are temporary. External intelligence preservation is separate.

| Tier | Target cumulative UTC observation age | Tablespace |
| --- | --- | --- |
| FAST | 0–7 days | pg_default |
| WARM | 7–14 days | pf_warm |
| COLD | 14–90 days | pf_cold |
| Expire | >=90 days, explicitly enabled only | Governed removal |

Accepted lab target 7/14/90, expiration disabled. Verify actual maintenance JSON before operations. Cohorts use source UTC day; closed cohorts move at exclusive upper bound, not per-row exact age. Provision historical eligible demand; absent destination defers rather than silently expires. Durable expired-day disposition prevents resurrection. Dictionary cleanup cannot remove referenced facts. C accounts for summarized, individual and explicit expired source records; wireless also conserves reports. A slot release and receiver retirement are not age-based expiration. No destructive action authorized. Native populated tier transitions, expiry, historical admission and reboot remain acceptance gates. See [architecture](EVIDENCE-BACKEND-ARCHITECTURE.md) and [acceptance](SENSOR-SOR-ACCEPTANCE.md).
