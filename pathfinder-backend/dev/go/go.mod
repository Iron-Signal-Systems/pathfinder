module github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/dev/go

go 1.27.4

require (
	github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go v0.0.0 // indirect
	github.com/jackc/pgpassfile v1.0.0 // indirect
	github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
	github.com/jackc/pgx/v5 v5.11.0 // indirect
	golang.org/x/text v0.41.0 // indirect
)

replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go => ../../receiver/go

replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go => ../../sor/go

require (
	github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go v0.0.0
	github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/sor/go v0.0.0
)

replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go => ../../../pathfinder-framework/go
