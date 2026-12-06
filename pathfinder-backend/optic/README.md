# Pathfinder OPTIC

Independent pre-release Operational Threat Intelligence Engine on `dev/optic-engine-20261205`. No direct evidence SoR access. Not deployed or accepted.

- [Architecture and current implementation](docs/OPTIC-ARCHITECTURE.md)
- [Foundation configuration](docs/examples/optic-foundation.json)
- Go packages: `go/internal/`.
- Migrations and rollback-only fixtures: `go/internal/migrations/`.

## Independent validation

From `pathfinder-backend/optic/go`, with Go 1.27.4 and native `zstd`:

```sh
GOWORK=off go test -race -count=1 ./...
GOWORK=off go vet ./...
GOWORK=off CGO_ENABLED=0 GOOS=freebsd GOARCH=amd64 go build ./...
```

The independent branch workflow tests migrations 0001–0006 in disposable PostgreSQL 18. Run the revision 2 constraint fixture before migration 0003 and the revision 5 journal fixture after migration 0005; run the recovery fixture after migration 0006. No C220 or SoR access. There is no runtime executable or deployment package yet. Driver wiring, service identity/lock-directory provisioning, orphan reconciliation, provider provisioning and full acceptance remain pending. The recovery pass restores approved schedules and replays exact receipts; completed local receipts retire only after registration acknowledgement.

## Acquisition engine

`go/internal/engine` coordinates recovery, scheduler, resource admission and acquisition. `go/internal/resourcewire` provides the signed host sample publisher and jail reader. A real host publication service, pinned-key provisioning, runtime entrypoint and database driver are still required. No direct SoR connection or host command privileges are granted to the jail.
