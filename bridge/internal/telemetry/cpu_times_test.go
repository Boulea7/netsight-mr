package telemetry

import "testing"

func TestCPUIntervalAvailability(t *testing.T) {
	var sampler cpuInterval
	for _, step := range []struct {
		name      string
		times     processorTimes
		readOK    bool
		want      float64
		available bool
	}{
		{"first read", processorTimes{30, 50, 50}, true, 0, false},
		{"no elapsed ticks", processorTimes{30, 50, 50}, true, 0, false},
		{"kernel includes idle", processorTimes{90, 130, 70}, true, 40, true},
		{"fully idle", processorTimes{100, 140, 70}, true, 0, true},
		{"fully busy", processorTimes{100, 150, 80}, true, 100, true},
		{"counters reset", processorTimes{1, 3, 4}, true, 0, false},
		{"idle exceeds kernel", processorTimes{6, 5, 8}, true, 0, false},
		{"API failure", processorTimes{}, false, 0, false},
		{"baseline after failure", processorTimes{30, 50, 50}, true, 0, false},
		{"recovered", processorTimes{60, 100, 100}, true, 70, true},
	} {
		got, available := sampler.utilization(step.times, step.readOK)
		if got != step.want || available != step.available {
			t.Fatalf("%s: got (%v, %v), want (%v, %v)", step.name, got, available, step.want, step.available)
		}
	}
}
