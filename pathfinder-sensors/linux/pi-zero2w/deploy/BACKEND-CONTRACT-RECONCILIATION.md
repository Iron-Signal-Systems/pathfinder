# Pi-to-C220 wireless contract reconciliation

Current status: initial native deployment accepted for the matched pinned Pi and C220 combination on December 9, 2026. Source and branch reconciliation are tracked in [the integration record](../../../../docs/WIRELESS-INTEGRATION-20261209.md). Persistent startup and native reboot delivery passed; post-reboot SoR settlement remains to be checked. The following checkpoints record earlier rejected or incomplete stages and must not be used as current cutover instructions.

## Historical checkpoints (superseded)
Backend reference: a49214d8126b550e70c6858ea48e30b3f56e135d
Staged Pi runtime: 3c86e484fdb9dfc82eb01f5216b86dd67e753fac.
**BLOCKED: do not activate the staged Pi wireless sender against this backend.**
The backend's canonical wirelessv1 contract is now copied verbatim to this
branch as the integration authority. The older wire/wireless package
remains a native diagnostic representation, not the live transport
authority. No runtime switch or backend schema change is included here.

| Native evidence | Backend contract | Required integration |
|---|---|---|
| Ethernet observations/7 and health/2 | Same stream versions | Preserve existing producers |
| nl80211 BSS cache, raw IE and freshness metadata | wifi/1 typed exact summaries | Preserve cache provenance and distinguish kernel observation time from cache retrieval; never count cache reads as fresh RF reports |
| Linux MGMT Device Found, BR/EDR address type 0 | bluetooth_classic/1 | Map only source-supported facts and explicit report kind; retain missing fields as null |
| Linux MGMT Device Found, LE types 1/2 | bluetooth_le/1 | Native management event can contain merged advertisement/scan response; don't guess which RF event produced it |
| Unknown address type | No authorized family | Explicit diagnostic counter, not inferred identity |
| Repeated reports | Canonical bounded aggregator | Exact-key grouping, count, extrema and representable integer measurements; no inferred presence |

The deployed backend uses integer schema_version, capture_instance,
scope, source, UTC window, first/last ns and Count. The Pi candidate
currently uses string schema_version, boot_id, acquisition_id and an
evidence object. Renaming streams or accepting a loose map is not a
compatible conversion. Wi-Fi last_seen_boot_ns is boot-relative; age
milliseconds are coarse; a cache read is not an observation timestamp.
Preserve these as diagnostic facts until the authoritative contract has
an explicit source-time representation. MGMT Device Found is a host
receive report, not proof of individual RF transmissions. Existing
wirelessv1 validators do not authorize a generic combined LE report
kind; coordinate a typed extension rather than fabricating an event.
The source adapter, aggregation and three-lane producer/sender roster
must share the backend's contract, with a same-revision end-to-end test
before deployment. Old staged custody is not to be activated or deleted.

## Bluetooth integration checkpoint
Canonical record, validator and aggregation files match backend branch
3763742d1870fa0d0c9837c2833f7252900e1704 byte-for-byte. Imported its HCI decoder and added monitor-ready
coordination with the existing BlueZ session scheduler, independent
Classic and LE summary buffers, exact window/capacity/idle flush, and
explicit pending/rejected report counts. HCI report kind comes from the
actual controller event. No MGMT report is guessed to be an advertisement
or scan response. The callbacks are a typed producer seam; the managed
three-lane custody roster and transport remain unconnected. Pending
in-memory summaries are not crash-durable. Cutover remains blocked.

## Managed Bluetooth custody checkpoint
The canonical Classic and LE streams replace combined Bluetooth in the
managed candidate, using the existing bounded active/release writers and
shared sender. The generic Wi-Fi typed writer is implemented, but the
Linux cache source is not authorized to invent UTC RF observation time.
The intermediate package is explicitly Bluetooth-only and the cutover
remains blocked. It is not the final Pi installation. The old staged
package must not be activated. Canonical streamed release validation
checks typed records during handoff/recovery; health/2 retains its
existing admitted lifecycle roster. Aggregation defaults are 4096 keys,
2 MiB of canonical keys per transport, 15-second flush and 300-second
UTC windows; these are initial configurable limits, not measured maxima.

Cross-branch CI now builds linked active writers, seals canonical records,
hands the releases into the real shared container pool, exports its actual
manifest-first wire bytes and tests them using the exact pinned C220 branch
receiver validator. The Wi-Fi fixture is synthetic canonical data, not a
claim of native Wi-Fi acquisition. Native acceptance and live A/B are separate.

The Wi-Fi cache-read adapter is now connected to its managed lane. It
publishes explicit cache samples, not RF sightings, and uses the shared
exact fact dictionary contract. Receiver compatibility checks require
unmodified C220 to reject the new cache kind while accepting Bluetooth,
then require the same receiver with the new validator to accept all three.
The live C220 validator and partitioned SoR check constraints must be
updated before the full Pi candidate can be activated. Cutover stays blocked.
