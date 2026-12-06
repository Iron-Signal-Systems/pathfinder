# Managed sensor self-exclusion

Optional producer configuration: `self_exclusions` (default empty).
Each rule requires a configured capture interface, exact local unicast MAC
and IP, and exactly one TCP service selector: local_port (local listener)
or remote_port (remote service, also requires remote_ip). A remote_ip may
also narrow a local listener. Both traffic directions are matched;
fragmented and non-TCP observations are retained. Only explicitly configured
endpoints are excluded. Rules are validated before custody starts.
Use actual local interface addresses; do not configure blanket port filters.

Example (illustrative addresses only):
```json
"self_exclusions": [
  {"interface":"eth0","local_mac":"00:11:22:33:44:55","local_ip":"192.0.2.7","local_port":22},
  {"interface":"eth0","local_mac":"00:11:22:33:44:55","local_ip":"192.0.2.7","remote_ip":"192.0.2.9","remote_port":9443}
]
```

Managed diagnostics report cumulative intentionally excluded frames in
PATHFINDER_CAPTURE_SELF_EXCLUSION. This does not change the health wire
schema; userspace frame counts include excluded frames, while decoded
and queued counters describe retained observations. The counter resets
on process restart. No existing producer configuration changes behavior.
This is endpoint-based metadata filtering, not process attribution.
