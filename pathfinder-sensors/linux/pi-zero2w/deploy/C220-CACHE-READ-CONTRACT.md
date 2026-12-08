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
