# Retired correlation custody — archival gates

The experimental observation, correlation and assessment data remain in the independent OPTIC database, isolated from the active runtime. No physical removal is authorized by this procedure.

## Read-only inventory
From the verified revision 29 package inside the dedicated OPTIC jail, run `sh report-retired-custody.sh` and retain output with the package SHA. This reports retired relation sizes, row estimates, cross-schema foreign keys, catalog dependency edges, potential stored-routine references, disabled bindings and pinned assertion identities. Estimated rows and textual routine matches do not establish full dependency or custody coverage.

## Preservation and removal boundary
1. Use the existing upgrade procedure's complete, consistent database dump, configuration backup and checksum manifest. Include actual artifact custody and keys in the separately verified consistent backup. Do not substitute a two-schema-only dump: foreign keys, semantic identities and source provenance span schemas.
2. Restore the complete dump into an isolated disposable PostgreSQL 18 instance without provider network access, verify exact counts and evidence joins against the quiesced source, and record the restore proof and archive custody location. No source tables may be deleted on the strength of a dump list or estimated counts.
3. Review inventory dependencies and source-level references before any removal migration. Prove provider acquisition, publication, lifecycle, expiry, artifact retirement, startup and restricted grants continue without the retired schemas. Preserve necessary identities/pins until verified archive references are independently resolvable. Fresh installs must also pass the complete migration chain.
4. Only a separately reviewed forward migration, with an explicit verified archive and approved rollback, may remove retired live relations. No CASCADE removal, source SoR mutation, or new runtime integration is authorized here.

The existing CI runs this inventory against the migrated disposable database. Live inventory, archive restore and removal acceptance remain separate C220 gates.
