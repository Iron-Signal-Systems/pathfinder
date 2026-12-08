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
