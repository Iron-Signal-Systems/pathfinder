# receiver — trust and durable custody

The current C220 receiver listens on 172.20.10.11:9443 using TLS 1.3 with dedicated client CA, client-auth EKU, registered URI SAN to logical sensor mapping, and exact request sensor identity. Validate current complete direct client-issuer CRLs at handshake and request, including established connections. Persist signed CRL state against rollback. Optional HTTPS refresh uses separately configured distribution trust, no redirects, no authorization beyond signed validity. Preserve PKI and state across restart.

Adaptive admission 1–8, 75% CPU growth threshold. Saturation gives retryable 503 without decompressing the request. Validate observations (schema 6), conntrack and identity (schema 1), and health (schema 2). Exact original ID, length, SHA-256, record count and supported schema are checked. Stream large originals through bounded buffers into private pending custody, publish immutable READY only after complete validation and durability. Small batches may use bounded buffered admission. Return authenticated custody receipt only after durable preservation. Exact replay returns the same identity; conflicting replay fails.

READY is receiver-owned; A/B only read its nullfs view. A commit alone never permits deletion. B independently compares the original to every committed typed row, publishes durable proof, and receiver matches that proof to the exact receipt before retiring payload. Keep durable retired receipts to recognize replay. A/B checkpoint/proof cleanup follows retirement. No age-based expiration or unverified deletion.

See [backend flow](../../docs/EVIDENCE-BACKEND-ARCHITECTURE.md), [C220 install/boot](../../dev/deploy/c220/INSTALL.md), [acceptance](../../docs/SENSOR-SOR-ACCEPTANCE.md).
