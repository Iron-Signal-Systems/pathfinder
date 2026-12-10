# Public provider readiness — 2026-12-06

No provider is enabled by default or installed. The provider catalog records technical candidates, not deployment approval. Recheck provider terms and endpoint behavior before activation. Preserve the original artifact, including provider metadata, attribution and copyright. No redistribution or automated enforcement is authorized.

| Dataset | Review | Decision |
|---|---|---|
| Spamhaus DROP IPv4 and IPv6 | Official documentation describes JSON-lines CIDR/SBL records and trailing metadata. Product use is described as free, with attribution and date/copyright retention; fair-use terms restrict commercial materials and do not grant intellectual-property rights. | Implement strict parser candidates. Local usage approval, exact live format verification, policy/profile approval and attribution presentation required before activation. |
| Feodo Tracker recommended IP list | abuse.ch terms section 3.4 permits commercial use under CC0 principles; endpoint header last updated 2026-03-04. | Hold: stale source; do not represent as live current threat intelligence. |
| SSLBL C2 endpoint CSV | Same CC0 exception, but endpoint explicitly states deprecation on 2025-01-03. | Hold: deprecated. Certificate list uses SHA-1, not the current SHA-256 certificate profile. |
| CISA KEV official mirror | CC0 repository; CSV observed 2026-12-06 contains quoted multiline records and a forensicTriage column. | Candidate parser implemented: bounded logical CSV framing with exact provenance. No runtime activation. |
| URLhaus, ThreatFox, MalwareBazaar | abuse.ch terms section 4 describes possible paid commercial access. | Hold pending commercial license. |

## Source references

- https://www.spamhaus.org/blocklists/do-not-route-or-peer/
- https://www.spamhaus.org/blocklists/drop-fair-use-policy/
- https://abuse.ch/terms-of-use/ (updated 2026-10-21)
- https://feodotracker.abuse.ch/downloads/ipblocklist_recommended.txt
- https://sslbl.abuse.ch/blacklist/sslipblacklist.csv
- https://github.com/cisagov/kev-data
- https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.csv

## DROP candidates

Use the published IPv4 and IPv6 endpoints separately. Minimum candidate schedule AND retry interval: 86400 seconds, conservatively consistent with the daily-download guidance. No automatic fallback, credential, arbitrary endpoint, or repeated test downloads. The live JSON endpoints could not be retrieved by the research browser, so schema behavior is based on provider documentation and synthetic fixtures, not a live acceptance run.

The parser requires a trailing metadata object with generation time, record count, copyright and terms. It rejects duplicate/unknown keys, mismatched counts, incorrect address families, invalid prefixes and invalid SBL IDs. Original metadata remains in preserved artifacts. A footer's timestamp is not an individual assertion's first seen or expiry. An empty complete file is never withdrawal authority. Provider semantics are advisory reported ranges, not proof of a malicious local event.

The candidates are compiled into the executable; selection requires exact configuration, reviewed PostgreSQL binding and readiness. Cadence and freshness checks are implemented. The shared dispatcher supports per-artifact parser sessions and metadata validation before sealing, including multiline KEV CSV. Live feed format and attribution validation remain necessary.

## CISA KEV candidate — 2026-12-06

The official mirror CSV header was verified on 2026-12-06: cveID,vendorProject,product,vulnerabilityName,dateAdded,shortDescription,requiredAction,dueDate,knownRansomwareCampaignUse,forensicTriage,notes,cwes. The parser requires this profile and rejects unknown header changes, duplicate CVEs, malformed records and empty/header-only files. Embedded quoted newlines are supported. The original logical record includes its line ending and is hashed before interpretation. The initial mapping preserves membership plus the ransomware and forensic-triage flags in classification; other descriptive fields, notes and date-only values remain raw source evidence. Latest dateAdded is coverage metadata, not the release time. CSV has no catalog generation timestamp or independent advertised count; neither structural completion nor a recent fetch proves current source freshness or authorizes withdrawal. The JSON catalog metadata can support a future independent release/count check. The candidate uses a conservative daily retrieval and retry minimum. Exact candidate binding and separate retrieval/release freshness are persisted and wired into activation. No live download was executed by the service. Synthetic fixtures validate framing and interpretation; full live catalog acceptance is outstanding.

## Database approval boundary

Revisions 11–12 seed all three candidates as not ready. Only the owner/configuration authority may record readiness after live-format, terms and attribution review, create a versioned collection policy, and invoke `optic_runtime.register_provider_binding` using the exact Go `json.Marshal(source.Collection)` bytes with enabled=true and separately reviewed freshness thresholds. Registration creates or preserves the durable acquisition schedule; it does not run the service or fetch a URL. Do not run the disposable CI approval fixtures outside the test database. Quiesce the service before policy changes; revoking readiness immediately blocks future database admissions. Metadata-bearing candidates must use `MetadataSession` and the token-bound `SealProvider` path. The default runtime configuration selects no providers. Explicit configuration and database approval are mandatory. Owner-only `SELECT * FROM optic_runtime.provider_status ORDER BY provider_key,collection_key;` reports persisted acquisition/acceptance evidence and independent freshness. KEV CSV release freshness remains UNVERIFIED in the absence of a separately proven release timestamp.

Use `pathfinder-opticctl candidates` and `approval-sql` as described in the [installation guide](../deploy/freebsd/INSTALL.md). The generated SQL references an existing reviewed policy; the tool does not fabricate readiness or policy rights.

## 2026-12-08 candidate expansion review (not activation)

The existing three collections remain the live acceptance target. The following candidates are queued independently of Pathfinder integration. No credentials, feed downloads, commercial approvals or active bindings are created by this review.

| Candidate | Value | Admission decision |
|---|---|---|
| CISA KEV JSON | Same upstream exploited-vulnerability catalog; explicit release and count metadata | Priority: versioned JSON parser candidate. Treat as an alternate authoritative format, not an independent source or second active copy of KEV. Preserve current CSV lineage; prove full count, exact CVE uniqueness, schema, release time and atomic membership before switch. |
| FIRST EPSS daily CSV | Forecast probability and percentile for CVEs | Candidate only. Public daily CSV is documented; explicit commercial product use/redistribution rights still need review. Preserve model version and scoring date as typed numeric measurements. Do not classify a forecast as confirmed exploitation or rewrite every unchanged CVE unnecessarily. Use bulk daily CSV rather than repeated API lookups. |
| ThreatFox / URLhaus / MalwareBazaar | IP, domain, URL and hash intelligence | Hold for explicit commercial terms and credentials. Provider documents potential paid commercial access; do not assume free public access authorizes inclusion in ISS products. Never download malware or dereference indicators. |

References checked 2026-12-08:
- CISA KEV mirror and CC0 license: https://github.com/cisagov/kev-data and https://github.com/cisagov/kev-data/blob/develop/LICENSE
- FIRST EPSS access and semantics: https://www.first.org/epss/data and https://www.first.org/epss/faq
- ThreatFox terms guidance: https://threatfox.abuse.ch/faq/ and https://threatfox.abuse.ch/api/
- URLhaus and MalwareBazaar: https://urlhaus.abuse.ch/api/ and https://bazaar.abuse.ch/api/

EPSS is not an IOC feed and should not use membership withdrawal as proof of reduced threat. Daily scores need a separate compact typed time-series design and explicit retention bounds before enabling. New candidates must pass source rights, exact endpoint and bounded parser review, snapshot semantics, replay, malformed/truncated data rejection, measured resource use and an owner-approved binding. No new runtime interface or SoR access is included.

## KEV JSON offline candidate — 2026-12-09

Implemented `cisa-kev-json-v1` as a bounded, offline complete-catalog parser, not a registered runtime adapter. Official schema: https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities_schema.json. Candidate endpoint: https://raw.githubusercontent.com/cisagov/kev-data/develop/known_exploited_vulnerabilities.json. The published schema supplies the catalog version, release timestamp, advertised count and vulnerability array. The strict local profile requires both classification flags even though the upstream schema permits omission. Reject count mismatches, duplicate CVEs/keys, unknown fields, malformed/truncated JSON, future release/coverage dates and missing/invalid flags. Capture exact per-object source byte offsets and SHA-256 plus original artifact digest. Limit candidate artifact to 16 MiB, object to 64 KiB, and entries to 100,000 or lower caller limits. On any failure return no partial catalog. JSON shares the CSV identity and semantic mapping, so equivalent claims have the same digest in the same collection. Release metadata never becomes assertion validity or a per-CVE publication time. No live feed fetch, database profile migration, active binding, dispatcher framing, or membership transition is authorized by this offline candidate. The next admission step must preserve existing collection identity and source lineage, prove exact-byte framing and atomic publication, and compare actual equivalent CSV/JSON snapshots before switching the approved profile. Do not run both as independent sources.
