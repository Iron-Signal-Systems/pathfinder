package capture

import (
 "io"
 "github.com/Iron-Signal-Systems/pathfinder/pathfinder-sensors/unifi/udm-pro/go/internal/interfaces"
)

// Options controls live observation capture.
type Options struct {
 // Dynamic opts into supervised native Ethernet interfaces. The managed
 // deployment remains fixed until sender-owned exclusion is integrated.
 Dynamic *interfaces.SupervisorConfig
 WorkerEvent func(interfaces.WorkerEvent)
 UploadRegistry *UploadRegistry
 SelfExclusions []SelfExclusion
	// ObservationSchema is empty/5, 6, or 7 (candidate diagnostic output).
 // Promiscuous requests socket-scoped AF_PACKET membership, not global interface mutation.
 Promiscuous bool
	ObservationSchema string

	Count             int
	Interfaces        []string
	Metrics           *Metrics
	ObservationQueue  int
 ObservationWriteBytes int // zero retains one-record writes
	Output            io.Writer
	SocketBufferBytes int
}
