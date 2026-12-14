# Sensor operational acceptance

**Backend integration status:** the current retained C220 pipeline and measured evidence acceptance are documented in [backend acceptance](../pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md). Backend acceptance does not certify sensor devices. Earlier candidate statements below describe their original test scope, not the active deployment.

Status: isolated development, not general release. Native C220 observations supplied by the operator on 2026-12-07 at 09:11 UTC:

| Sensor | Stream | Schema | Batches | Records | A indexed | Correlated |
| --- | --- | --- | ---: | ---: | ---: | ---: |
| Gateway | observations | 7 | 148 | 31,982,668 | 31,982,668 | 31,982,668 |
| Gateway | conntrack | 1 | 171 | 812,220 | 812,220 | n/a |
| Gateway | identity | 1 | 152 | 856 | 856 | n/a |
| Gateway | health | 2 | 153 | 857 | 857 | n/a |
| pi-zero2 | observations | 7 | 178 | 823,061 | 823,061 | 823,061 |
| pi-zero2 | health | 2 | 160 | 886 | 886 | n/a |

Gateway and Pi V7 binaries were built from 84794d42aab1198db96a43fe9c722ceb8846678f. Receiver V7 integration and A/B were deployed separately; A/B runtime b0c1b9a8e4a5d67e078f75327703e9c0d747a8ad. Retention runtime 7b2fc813a9ce526a8062ac8e731d029fdaa8d559. At 09:25 UTC all 41,048,508 retained V6/V7 observations were indexed and correlated. At 09:50 UTC automatic expiration was enabled, no cohorts due, no blockers; seven queued batches (175,390 records) correlated after maintenance restart. This is observed completeness, not a per-sensor B proof counter or a sustained throughput benchmark. Independent B and receiver retirement have been observed operationally; verify exact retirement per batch before claiming complete custody acceptance.

## Remaining gates

- Pi sender persistent startup/reboot recovery and native validation of any new packaged startup profile.
- Gateway receiver envelope/config alignment: example limits are intentionally conservative, live sender may use a larger envelope; test actual effective values.
- Sustained capacity, packet-drop rates, transport recovery and real tier movement/expiration over time.
- V7 protocol coverage depends on visible traffic. CI fixtures do not demonstrate every protocol on physical devices.
- Validate source-pinned package changes in CI; do not equate documentation or a build with hardware acceptance.
