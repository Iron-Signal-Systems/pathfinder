# Explicit Wi-Fi cache-read extension (candidate only)
The native Pi adapter reports the exact nl80211 cache read time. It never
asserts that a cache entry was freshly seen, derives an RF time from age
or boot-clock readings, or guesses frame roles. The unchanged WiFiFacts
roster describes the exposed BSSID, primary IE descriptors, advertised
SSID/channel/security, reported frequency/capability and exactly integral
dBm values. Native cache-age/boot-time availability stays in diagnostic
cycle telemetry; raw IE/TSF/age are not claimed to be stored by this
canonical profile.

The added kind cache_read is valid only for Wi-Fi, with
capture_method=cached_report and timestamp_source=api_report. Count is
cache samples, not RF observations. Ordinary scan_result remains fenced
from cache retrieval time. Correlation RF claim extraction must exclude
cache_read; existing exact SoR rows preserve the source/time distinction.
The deployed backend must be upgraded using the matching validator and
additive SQL constraints before sender admission. The current Pi
candidate remains blocked until that matched migration is accepted.

The matching additive candidate SQL and independent readback fixture are
`c220-cache-read-admission.sql` and `c220_cache_read_postgres_test.go.txt`.
They are tested on an isolated worktree of the pinned authoritative C220
revision, not against the alternate diagnostic schema on this branch.
The migration changes only the canonical Wi-Fi kind/time checks and fences
cache reads out of the staged RF extractor; it does not enable correlation,
modify retention policy or alter existing custody. Upgrade the matching
receiver/SoR validator together with the SQL, before permitting this Pi
profile. No deployment or live service action is performed by CI.

## Native restricted-role admission correction (2026-12-09)

The first native C220 wireless ingestion failed with SQLSTATE 42501 because
the existing A role (pf-c1-sor) lacked database TEMP privilege. A uses
transaction-local COPY staging; B performs an independent read-only
comparison and must not receive this grant. The operator granted TEMPORARY
only to A and restarted A; subsequent A/B recovery completed 18 batches
and 17,313 records each. All five streams then had matching registered
and indexed counts (21 batches, 38,148 records).

The file c220-wireless-runtime-admission.sql is the pinned authoritative
runtime-admission SQL with the narrow writer-only TEMP grant added.
Use it for a fresh isolated wireless admission, not as a rerunnable
migration against the already activated database. Port that change into
the authoritative backend branch during reconciliation. For an existing
installation, apply only the explicit writer grant after validating the
configured writer identity. No Pi rebuild or service restart is required
for a database whose grant has already been corrected.

CI revokes PUBLIC TEMP before applying the corrected admission, then
executes actual typed A COPY under the restricted writer and B independent
readback under the restricted verifier. It retains the real admission
constraints and verifies that B cannot create temporary tables.
