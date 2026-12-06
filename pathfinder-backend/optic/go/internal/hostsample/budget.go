package hostsample

import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-backend/optic/go/internal/budget"

// RefreshBudget applies measured allocatable space as an additional bound.
// Caller must stop acquisition dispatch and drain all leases before taking
// this sample, and validate orphan custody. A read does not reclaim space.
func(r Reading)RefreshBudget(b *budget.Budget)error{
 return b.RefreshMeasured(r.Storage,budget.Availability{Parent:r.Parent.Available,Staging:r.Staging.Available,Artifacts:r.Artifacts.Available})
}
