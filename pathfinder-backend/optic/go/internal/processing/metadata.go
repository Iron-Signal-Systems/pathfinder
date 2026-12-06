package processing

import "time"

// ProviderMetadata is distinct from assertion semantics and validity.
// CoverageDate is a calendar date, not a release or observation timestamp.
type ProviderMetadata struct{
 Count int64
 ReleasedAt *time.Time
 CoverageDate string
}
