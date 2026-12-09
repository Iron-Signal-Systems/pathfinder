# Wireless integration and native evidence — 2026-12-09

Development candidate only. Preserve both original branches and main.
- Main ancestor: 86a920476a38c9788d32be8358512c1070c103d2
- Native Pi source: 1a9fa0c9a2791826188ceee7ef8c99c8594462f0
- Pi reconciliation parent: 37a23a49d20acda4d4aa82bd46a68cfd6319f21e
- Backend authority parent: 3763742d1870fa0d0c9837c2833f7252900e1704
- Deployed backend: that authority plus Pi validator SHA256 1b3f073c290211ae6b5cf0a9f86084863c8d81da33367b1488810ab79285b500 and guarded cache-read SQL.
- Source selection: backend authority for receiver, A/B, maintenance, relational schema and canonical bulk framing; Pi authority for managed acquisition, sender, Linux deployment and explicit validator extension. The alternate raw diagnostic backend and combined bluetooth framing are deliberately not selected. Diagnostic probe types remain non-transport representations. The isolated backend sender wrappers are superseded by the actual managed sender; preserve historical commits.

## Reported native checkpoints (operator output, not a simulated test)

| Gate | Evidence |
|---|---|
| Pi staging and V7 drain | package hashes verified, old candidate archived, CRL handover passed |
| Startup | 2026-12-09 10:05:17 UTC; both new services active |
| First delivery | 7,950 records, five settled and compacted containers; no delivery failures |
| C220 restricted roles | initial SQLSTATE 42501 corrected by TEMP grant to pf-c1-sor only; pf-c1-verifier remains without TEMP |
| A/B recovery | 18 batches, 17,313 records each; aggregate cycle, not per-batch proof listing |
| Pi relational counts at 10:31 UTC | observations 36,417/5; health 22/4; Wi-Fi 115/4; Classic 29/4; LE 1,565/4; total 38,148/21, matching received/indexed |
| Cache provenance | all 115 Wi-Fi records cache_read/cached_report/api_report |
| Receiver retirement | continuing aggregate retirement logs; no batch-specific audit claimed |
| Boot configuration | V7 wants removed; both wireless units added to multi-user.target; both active |
| Reboot | PASS at Pi/receiver boundary: new boot ID f82507e5-15a9-451f-848a-246fdb4b90af; old V7 inactive, new sensor PID 606 and sender PID 1045 active, zero restarts |
| Boot-time dynamic interfaces | WLAN worker requested at 10:43:15 UTC; RTL8152 enumerated at 10:45:01, carrier on at 10:45:03, eth0 worker requested and promiscuous membership at 10:45:04; no manual restart |
| Radio recovery | initial Wi-Fi scan failed while network down; subsequent scan at 10:44:09 passed; all three radio lanes resumed writing; Bluetooth discovery active, not pairable/discoverable |
| Recovered custody | 4 pre-reboot releases (3,775,502 bytes); sender recovery passed in 1 ms; 3,204 records settled by 10:44:28 UTC |
| Post-reboot delivery | at 10:53:28 UTC: observations 10,227/2; health 15/3; Wi-Fi 47/2; Classic 8/1; LE 550/2; total 10,847/10 including recovered originals; all 10 settled/compacted, zero failures or pending containers |
| Post-reboot resources | 264,640 KiB available RAM, zero swap used, 51 GiB free storage, queue high-water 7/4096, zero blocked sends |
| Post-reboot SoR | specific relational and independent B acceptance of the new batches not yet verified |

## Reconciliation gates

- Both parents retained as merge ancestry; neither branch modified.
- Combined implementation commit 5b08edcc9c473cd91007f66e18580bc5e2569afb passed all six jobs: backend run 48284202736 and Pi run 48284202879. Includes canonical transport, restricted A/B PostgreSQL 18, ARM64 and FreeBSD packaging. Documentation-only follow-up requires its own final checks.
- Check canonical framing rejects combined bluetooth. No return to the obsolete raw diagnostic schema.
- Update field maps and source/target provenance; existing detailed canonical SQL map is not a generated checker.
- Pi/receiver reboot recovery passed; verify post-reboot SoR settlement and branch protection/review before main merge. Do not claim full stress, 12-hour outage, retention/correlation redesign or new-platform acceptance. No live configuration change by repository reconciliation.

Linux RX-drop attribution is not reopened in this pass, per operator direction. CRL source configuration/renewal remains a separate operational item.
