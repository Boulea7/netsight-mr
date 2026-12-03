package telemetry

// Windows reports cumulative kernel time including idle time, in 100 ns units.
type processorTimes struct {
	idle, kernel, user uint64
}

type cpuInterval struct {
	previous processorTimes
	primed   bool
}

func (s *cpuInterval) utilization(current processorTimes, readOK bool) (percent float64, available bool) {
	previous, primed := s.previous, s.primed
	s.previous, s.primed = current, readOK
	// A failed read or counter reset starts a fresh interval.
	if !readOK || !primed || current.kernel < previous.kernel ||
		current.user < previous.user || current.idle < previous.idle {
		return 0, false
	}
	kernel, user, idle := current.kernel-previous.kernel, current.user-previous.user, current.idle-previous.idle
	if idle > kernel || (kernel == 0 && user == 0) {
		return 0, false
	}
	total := float64(kernel) + float64(user)
	return (float64(kernel-idle) + float64(user)) * 100 / total, true
}
