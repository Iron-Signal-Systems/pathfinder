package capture

import "io"

// Options controls live observation capture.
type Options struct {
	// ObservationSchema is empty/5 for V5, or 6 for experimental output.
	ObservationSchema string

	Count             int
	Interfaces        []string
	Metrics           *Metrics
	ObservationQueue  int
	Output            io.Writer
	SocketBufferBytes int
}
