# ISS Pathfinder

<p align="center">
  <img src="docs/images/pathfinder.png" alt="Pathfinder — Infrastructure Operational Intelligence" width="100%">
</p>

**Infrastructure Operational Intelligence Platform — Iron Signal Systems**

*Observe. Preserve. Verify. Correlate.*

Pathfinder is designed as an on-premises platform for collecting, preserving, verifying, organizing and presenting attributable infrastructure observations and external intelligence. Its purpose is to give the Person in Charge (PIC) evidence and reproducible relationships for informed decisions.

**Pathfinder makes no inference.** It does not infer cause, intent, maliciousness, compromise or significance. Interpretation, inference, judgment and decisions belong to the PIC. External judgments remain attributable source claims. Deterministic correlation, explicit criteria matching and exact evidence consolidation are not judgments.

## Product direction

- Native network observation: V7 wired evidence and canonical wireless V1, including Wi-Fi and Bluetooth where supported.
- System observation: native events, exact OS/software audit, telemetry, hardware condition and role-specific service health. Discover and map real data before finalizing representations; preserve individual event occurrences using lossless structural encoding.
- Regular backend: authenticated receiver, temporary relational A, independent B verification, C retained evidence, reclamation, maintenance and tiered storage.
- Optic: independent provider intelligence acquisition, normalization, versioning and retention; no observation correlation or findings.
- Future independent correlation engine: reproducible domain and cross-domain evidence relationships, not inference.
- Future independent Exchange Engine: authorized bidirectional template-driven exchange, Security Onion initial development target only. No additional Pathfinder licensing for interoperability or customer data access.
- Frontend: infrastructure overview, evidence drill-down, governed administration and PIC workspace; no direct SQL access or independent analytical judgment.

Pathfinder is pre-release. The verified running backend and OPTIC source and the reconciled sensor baseline are integrated into main (PRs 14–16). Exact deployed sensor revisions remain pinned; the new common sensor build requires separate native replacement acceptance. The broader system, correlation, Exchange and frontend directions are planned, not claims of implemented capability. Backend C is retained evidence processing, not the future correlation engine. See the [roadmap](ROADMAP.md) and [development governance](docs/DEVELOPMENT-GOVERNANCE.md) for source lineage and outstanding work.

## Evidence and architecture

```mermaid
flowchart TD
 S["Native sensors"] --> R["Receiver / durable custody"]
 R --> A["A / temporary staging"]
 R --> B["B / independent verification"]
 A --> B
 B --> C["C / retained evidence"]
 C --> T["FAST / WARM / COLD"]
 T --> Q["Governed evidence interface"]
 O["Independent Optic"] -.-> K["Future independent correlation"]
 Q -.-> K
 Q -.-> U["Frontend"]
 K -.-> U
 E["Future Exchange"] <-.-> Q
 U --> P["PIC / interpretation and decisions"]
```

Target architecture; dashed links are planned. Keep original observations, source assertions, deterministic results and human assessments distinct. Correlation is not causation or identity. Coverage limitations, unknown values and conflicting claims must remain visible. Historical reprocessing must not rewrite original evidence. Honor governed retention and exact custody proof, not indefinite storage by implication.

## Development workflow

See [development governance](docs/DEVELOPMENT-GOVERNANCE.md) and [AGENTS.md](AGENTS.md). Protected main is the reviewed common foundation. Permanent development branches are `dev-sensor` for shared sensor work, `dev-sensor-udm`, `dev-sensor-linux`, `dev-backend`, `dev-optic`, and `dev-ui`. Create `dev-correlation` and `dev-exchange` when their independent engineering begins. Correct defects in the owning branch; CI and native operator acceptance are separate; no main merge without operator approval.

## Documentation

- [Roadmap](ROADMAP.md)
- [Operational intelligence architecture](docs/OPERATIONAL-INTELLIGENCE-ARCHITECTURE.md)
- [Documentation index](docs/README.md)
- [Backend architecture](pathfinder-backend/docs/EVIDENCE-BACKEND-ARCHITECTURE.md)
- [Deployed sensor source inventory](docs/DEPLOYED-SENSOR-BASELINE.md)
- [Sensor data map](docs/SENSOR-DATA-MAP.md)
- [Active retained dictionary](pathfinder-backend/sor/docs/RETENTION-CORRELATION-DATA-DICTIONARY.md)
- [Backend acceptance](pathfinder-backend/docs/SENSOR-SOR-ACCEPTANCE.md)
- [Observation retention](pathfinder-backend/docs/OBSERVATION-RETENTION.md)

Existing technical documents describe their own implementation scope. Older statements that authorize automated judgment or limit Pathfinder to threat-only observations are superseded by development governance; corresponding code and contracts require reconciliation before activation.

## Security

See [SECURITY.md](SECURITY.md).

## License

Pathfinder is proprietary source-available software, not open-source software. See [LICENSE](LICENSE) for evaluation use and restrictions.

## Repository ownership

- [Backend suite](pathfinder-backend/README.md)
- [Sensors](pathfinder-sensors/unifi/udm-pro/README.md)
- [Framework](pathfinder-framework/README.md)

The branch and product reconciliation does not authorize changes to deployed services, databases, custody or configuration.
