# Continuous retained dispatch

Base: e0c8a1b55f8fa83089cf71b848d8331c8bc3b696. Preserve receiver, native reclamation, relational A/B/C processing and SQL exactly. Change only retained READY discovery and worker growth. No schema or binding changes.

READY reconciliation continues while originals execute; an in-memory ownership set prevents duplicate scheduling across scans. Queue capacity remains bounded by the configured max worker count. Checkpoints and receipts remain the durable authority. B/C proof cleanup has at most one outstanding job per stage and no synchronous completion barrier. Discovery poll is one second; proof cleanup retains its configured interval.

Retained pool growth uses sustained queue pressure and known CPU headroom with one-second probe pacing. Whole-original completion counts no longer veto growth. The existing CPU threshold, ceiling, and idle-only retirement remain. Other pools retain their original behavior. Queue demand is a scheduling signal, not a guarantee that every candidate has passed its predecessor gate.

C220 operator-approved limits: A max 6, B max 6, C max 8. Existing minima, SQL, retention and custody unchanged. The live config is changed explicitly at deployment, not overwritten with sample files. Acceptance requires sustained per-stage rates, backlog and CPU measurement; CI does not establish the hardware throughput target.
