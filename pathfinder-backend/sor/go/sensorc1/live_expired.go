package sensorc1

import "errors"

// The shared discovery path recognizes this disposition without treating it
// as normal indexed evidence. A proof must already exist before reporting it.
var errLiveExpiredDisposition=errors.New("C1 live: original independently verified as expired, not indexed")
