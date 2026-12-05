module github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/archive/go

go 1.27.4

require (
 github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go v0.0.0
 github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go v0.0.0
)

replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/receiver/go => ../../receiver/go
replace github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go => ../../../pathfinder-framework/go
