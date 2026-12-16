package sensorc1

import "errors"

// Shared discovery recognizes a control-partition deferral without
// treating it as successful original processing.
var errLiveControlPending=errors.New("C1 live: waiting for control partitions")
