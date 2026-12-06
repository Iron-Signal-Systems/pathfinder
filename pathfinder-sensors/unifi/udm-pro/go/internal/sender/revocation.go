package sender

import "github.com/Iron-Signal-Systems/pathfinder/pathfinder-framework/go/wire/revocation"

// Shared direct issuer CRL contract used by both transport endpoints.
type RevocationPolicy = revocation.RevocationPolicy
var ErrRevocation = revocation.ErrRevocation
var ParseRevocationPolicy = revocation.ParseRevocationPolicy
var ParseHistoricalRevocationPolicy = revocation.ParseHistoricalRevocationPolicy
var ParseCABundle = revocation.ParseCABundle
