package storage

import "errors"

// ErrAdmissionTimeout means exactly zero bytes of a record were admitted
// after bounded capacity waiting. Only this explicit outcome permits a
// streaming collector to count the lost record and continue. All uncertain
// or partial writes remain terminal errors.
var ErrAdmissionTimeout=errors.New("record admission capacity wait expired or cancelled")
