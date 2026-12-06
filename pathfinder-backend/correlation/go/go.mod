module github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/correlation/go

go 1.27.4

require (
 github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go v0.0.0
 github.com/jackc/pgx/v5 v5.11.0
 github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go v0.0.0
 github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go v0.0.0
)

replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go => ../../archive/go
replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go => ../../receiver/go
replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go => ../../../pathfinder-framework/go

require (
 github.com/jackc/pgpassfile v1.0.0 // indirect
 github.com/jackc/pgservicefile v0.0.0-20240606120523-5a60cdf6a761 // indirect
 golang.org/x/text v0.41.0 // indirect
)
