package capture

import "io"

// Options controls live observation capture.
type Options struct {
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
