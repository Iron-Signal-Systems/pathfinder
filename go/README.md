# Pathfinder Go Runtime

Phase 1.1 validated the initial Pathfinder runtime with Go 1.25.

The current command lives at:

```text
cmd/pathfinder/
```

Validate from this directory:

```sh
gofmt -w cmd/pathfinder/*.go
go vet ./...
go test ./...
```

Build the FreeBSD runtime candidate on the supported FreeBSD build environment:

```sh
CGO_ENABLED=0 go build \
    -trimpath \
    -o pathfinder \
    ./cmd/pathfinder
```

The installed runtime appliance does not retain the Go toolchain after the validated binary is installed.

Phase 1 installation automation must own installing any temporary build toolchain, validating the candidate, installing the final artifact, and removing temporary build dependencies from the runtime jail.

## V6 evidence backend

Build from the full checkout with the shared wire module. Runtime commands: `cmd/sensor-receiver` and `cmd/sensor-c1-live` (independent A/B processes). Use the source-pinned C220 package and [deployment instructions](../deploy/sensor-v6-c220/INSTALL.md). PostgreSQL 18 integration tests are required. Migrations 0011–0014 are explicit guarded development-clone steps, not automatic canonical migrations.
