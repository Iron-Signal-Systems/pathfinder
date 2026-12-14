# Pathfinder OPTIC — deployed development baseline

Independent provider intelligence engine in the C220 pathfinder-optic jail. Source pin [b0ea38892f96cd0d4e3b57a831f712f813834ded](https://github.com/Iron-Signal-Systems/pathfinder/commit/b0ea38892f96cd0d4e3b57a831f712f813834ded); FreeBSD amd64; PostgreSQL 18.7; runtime/schema revision 27 with 27 applied migrations, confirmed December 14, 2026. Installed pathfinder-optic executable SHA256 5b2f0e96aefcb554cf7691ef5af095feb7b760220969cf898c213501c74da384 matches original package /usr/local/bin/.optic-upgrade-b0ea38892f96. Build disables VCS stamping; use the package manifest for provenance.

This integration preserves deployed revision 27 source, not later untested revisions 28/29. The newer independent OPTIC development branch is preserved. No production release, activation, database migration or configuration change is authorized. Earlier revision-27 experimental observation publisher, correlation and assessment functionality is present in the source for exact deployed lineage; its presence does not authorize use or establish active deployment. The planned threat-only/no-inference reconciliation remains independent work. Do not activate retired or unapproved features.

## Operation and validation

- [Deployment and upgrade instructions](deploy/freebsd/INSTALL.md) — isolated installation/upgrade only, never rerun on current runtime without authorization.
- [Architecture](docs/OPTIC-ARCHITECTURE.md) — original revision-27 design; treat proposed features as unaccepted unless separately verified.
- [Foundation config](docs/examples/optic-foundation.json), [runtime config](docs/examples/optic-runtime.json) — examples, not deployed settings.
- Independent CI tests Go, FreeBSD package integrity, and PostgreSQL migrations 1–27 using disposable fixtures. Native provider acceptance and full feature activation are separate.

Read-only deployed database check:

    jexec -U postgres pathfinder-optic /usr/local/bin/psql -X -h /var/run/pathfinder-optic-pg -p 5432 -d pathfinder_optic -c 'SELECT optic_runtime.runtime_revision();'

Keep original package and source pin for exact reproduction. Do not reset live database or replace the binary during repository integration.
