# Cold archive writer foundation

Development only; not an installable service or receiver retirement authority.

Default Zstandard level 8, configurable positive levels 1–22, one compression worker initially. Default executable /usr/bin/zstd; trusted administrator-provisioned canonical executable. The cold root must be a dedicated pre-created archive-writer-owned mode 0750 dataset directory. Configure a nonzero free-space reserve; provision separately from receiver and SoR storage. The writer holds an exclusive process lock, serializes archive operations, and reserves worst-case encoded bytes plus the free-space floor before each new object. This is a conservative admission check, not a guarantee against external allocation or a substitute for a dataset quota. No dataset creation or live deployment is performed.

Layout:
```
<cold-root>/
  .writer.lock
  .staging/                       # private, same dataset
  <key-prefix>/<ready-key>/
    manifest.json                 # exact receipt, receipt SHA256, codec/version/level, encoded length/digest
    original.ndjson.zst           # original decoded receiver payload, lossless
```

The key is derived from the existing receiver sensor/stream/wire batch identity. Hourly cohort membership is independent; a cross-hour original is archived once. No caller-controlled path component. Stage and sync payload and manifest, sync directory, atomically rename into the key shard and sync both parent directories. No replacement. A repeat validates receipt identity and decompresses/checks existing bytes; a different configured level applies only to new archives. Startup reclaims only private abandoned staging and rejects unexpected entries. This requires one writer process, trusted root ownership, local filesystem atomic rename and directory fsync, and no separate dataset mounted inside the archive root.

The writer's successful publication is NOT an independently verified archive receipt. Separate verifier identity, proof publication, durable catalog/feed, receiver retirement/recovery gate, service discovery and deployment are still required. Existing receiver behavior is unchanged. No cold expiration is implemented.

## Evidence benchmark

C220 FreeBSD, Zstandard CLI 1.5.7, observed original 379804226 bytes / 488222 records, SHA256 2abd9982e8f15aa348232b04c77564cb240aade8deed3d4a828c435ff00a0a6b. Each test passed SHA256 and byte-for-byte restoration. Scratch work pool, not cold pool. Levels 3/5/8 respectively: encoded 4873883/4196569/3419000 bytes; compression elapsed .38/1.18/1.89 seconds; compression peak RSS 38924/40852/43372 KiB; decode elapsed .17/.18/.15 seconds; decode RSS 7336/7460/7592 KiB. Level 8 saves 29.85% versus level 3 with ~4.34 MiB extra peak compressor RSS on this sample. Operator approved level 8 as configurable default. At 1367 records/s this sample projects ~23.11 GiB per 30 days; measure all streams, cold physical I/O, sustained concurrency and archive metadata before treating this as capacity planning. No claim of a sustained end-to-end acceptance test.
