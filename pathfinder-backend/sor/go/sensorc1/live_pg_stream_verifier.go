package sensorc1

import "errors"

// Missing committed evidence is a scheduling deferral, not an acceptance.
var errLiveOriginalNotCommitted=errors.New("C1 live B: original not committed in snapshot")
