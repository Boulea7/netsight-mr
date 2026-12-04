package telemetry

import (
	"strconv"
	"strings"
)

// parseLinuxMemInfo parses the subset of /proc/meminfo used for host RAM
// readings. It is a pure function so the missing-MemAvailable case is testable
// on every platform.
//
// Truthfulness rule (T15/M2): when MemAvailable is absent or unparseable, the
// function reports available=false with zero used/percent instead of treating
// availKB=0 as "all memory used" and emitting a fabricated 100%. MemTotal is
// still reported because it is a real counter.
func parseLinuxMemInfo(raw string) (totalGB, usedGB, pct float64, available bool) {
	var totalKB, availKB float64
	haveAvailable := false
	for _, line := range strings.Split(raw, "\n") {
		switch {
		case strings.HasPrefix(line, "MemTotal:"):
			if f := strings.Fields(line); len(f) >= 2 {
				totalKB, _ = strconv.ParseFloat(f[1], 64)
			}
		case strings.HasPrefix(line, "MemAvailable:"):
			if f := strings.Fields(line); len(f) >= 2 {
				if v, err := strconv.ParseFloat(f[1], 64); err == nil {
					availKB = v
					haveAvailable = true
				}
			}
		}
	}
	if totalKB <= 0 {
		return 0, 0, 0, false
	}
	totalGB = totalKB / (1024 * 1024)
	if !haveAvailable || availKB < 0 || availKB > totalKB {
		return totalGB, 0, 0, false
	}
	usedKB := totalKB - availKB
	usedGB = usedKB / (1024 * 1024)
	pct = clamp((usedKB/totalKB)*100.0, 0, 100)
	return totalGB, usedGB, pct, true
}
