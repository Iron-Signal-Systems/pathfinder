# Pathfinder V6 durable sender containers — isolated development

The active managed bulk mode uses one durable shared container pool. Each
independent producer publishes raw immutable releases continuously. At
five-minute rollover the corresponding sender lane verifies the source,
compresses it once into bounded sequential scratch, publishes the exact
wire-format container, then retires the original release names. No
individual compressed .batch artifacts are created in steady state.

The ceiling is configurable, initially 256 MiB including manifest and
framing; independent limits of 4096 members, 8 GiB decoded bytes and
10 million records still apply. Containers may be smaller. The single
sender streams each stored container oldest first over authenticated
HTTPS with endpoint-wide retry backoff. No reconstruction on retry.
Receiver custody validates the original member bytes and publishes
READY in groups; A and B remain independent, unchanged consumers.
Receiver ACK proves custody, not SQL indexing or B acceptance.

An aggregate receipt is persisted before unlinking the body. Receipt
compaction requires all original producer replay fences to close and
all source names to be absent. One exclusive pool lock excludes other
format owners. Logical pool admission includes reserved ACK allowance;
physical free-space admission includes scratch, publication and settlement.

Existing managed installations must stop only the sender, preserve all
custody, and run the explicit --migrate-container-pool command with the
same validated config and root. It verifies exact original encoded
hashes without decoding/recompression, preserves original identities
and prior authenticated receipt provenance, publishes before retiring
legacy names, and is resumable. After any successful migration the old
binary must not be restarted on the converted directory. Normal bulk
startup refuses a mixed-format pool.

Shutdown cancels in-flight HTTPS work and retains unacknowledged
containers. An authenticated receipt transaction already admitted
may finish. Local kernel disk I/O is not forcibly interruptible.
Migration and runtime are still development-only until real hardware
acceptance, exact A/B evidence, capacity and final-lag tests pass.
