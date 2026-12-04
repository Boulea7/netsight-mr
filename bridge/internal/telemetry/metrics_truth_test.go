package telemetry

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
)

const sampleLinuxMemInfo = `MemTotal:       16384000 kB
MemFree:         1234567 kB
MemAvailable:    8192000 kB
Buffers:          100000 kB
Cached:          3000000 kB
SwapTotal:       2097152 kB
SwapFree:        2097152 kB
`

func TestParseLinuxMemInfoReportsRealPercent(t *testing.T) {
	totalGB, usedGB, pct, available := parseLinuxMemInfo(sampleLinuxMemInfo)
	if !available {
		t.Fatal("MemAvailable present must report available=true")
	}
	if math.Abs(totalGB-15.625) > 0.01 {
		t.Fatalf("totalGB = %.3f, want ~15.625", totalGB)
	}
	// used = 16384000 - 8192000 = 8192000 kB -> 7.8125 GiB, 50%.
	if math.Abs(usedGB-7.8125) > 0.01 {
		t.Fatalf("usedGB = %.3f, want ~7.8125", usedGB)
	}
	if math.Abs(pct-50.0) > 0.1 {
		t.Fatalf("pct = %.2f, want ~50", pct)
	}
}

func TestParseLinuxMemInfoMissingAvailableDoesNotFabricate100(t *testing.T) {
	// Older/minimal kernels or containers may omit MemAvailable. The old code
	// treated availKB=0 as fully used and reported ram_percent=100 (T15/M2).
	raw := "MemTotal:        8192000 kB\nMemFree:         1000000 kB\n"
	totalGB, usedGB, pct, available := parseLinuxMemInfo(raw)
	if available {
		t.Fatal("missing MemAvailable must report available=false")
	}
	if totalGB <= 0 {
		t.Fatal("MemTotal is real and must still be reported")
	}
	if usedGB != 0 || pct != 0 {
		t.Fatalf("missing MemAvailable must yield zero used/pct, got usedGB=%v pct=%v", usedGB, pct)
	}
}

func TestParseLinuxMemInfoEmptyAndInvalid(t *testing.T) {
	if _, _, _, ok := parseLinuxMemInfo(""); ok {
		t.Fatal("empty meminfo must be unavailable")
	}
	weird := "MemTotal:       1000 kB\nMemAvailable: 999999 kB\n"
	if _, _, _, ok := parseLinuxMemInfo(weird); ok {
		t.Fatal("MemAvailable larger than MemTotal must be unavailable")
	}
}

func floatPtr(v float64) *float64 { return &v }

func TestHostEngineMetricsNullForUnavailableCounters(t *testing.T) {
	// Unavailable frame: pointers nil (JSON null), flags false.
	h := HostTelemetry{CPUAvailable: false, RAMAvailable: false}
	m := hostEngineMetrics(h)
	if m["cpu_available"] != false || m["ram_available"] != false {
		t.Fatalf("availability flags wrong: %+v", m)
	}
	if v, ok := m["cpu_percent"]; !ok || v != nil {
		t.Fatalf("unavailable cpu_percent must be explicit nil, got %#v (ok=%v)", v, ok)
	}
	if v, ok := m["ram_percent"]; !ok || v != nil {
		t.Fatalf("unavailable ram_percent must be explicit nil, got %#v (ok=%v)", v, ok)
	}

	// Available frame carries the measured rounded values.
	h2 := HostTelemetry{
		CPUAvailable: true, CPUPercent: floatPtr(12.3),
		RAMAvailable: true, RAMPercent: floatPtr(45.6),
	}
	m2 := hostEngineMetrics(h2)
	if m2["cpu_percent"] != 12.3 || m2["ram_percent"] != 45.6 {
		t.Fatalf("available percents not mapped: %+v", m2)
	}
}

func TestHostTelemetryJSONNullWhenUnavailable(t *testing.T) {
	raw, err := json.Marshal(HostTelemetry{OS: "darwin/arm64"})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s := string(raw)
	for _, want := range []string{`"cpu_percent":null`, `"ram_percent":null`, `"gpu_percent":null`} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %s in %s", want, s)
		}
	}

	ok := HostTelemetry{OS: "linux/arm64", CPUAvailable: true, CPUPercent: floatPtr(7.5), RAMAvailable: true, RAMPercent: floatPtr(33.3)}
	rawOK, err := json.Marshal(ok)
	if err != nil {
		t.Fatalf("marshal available: %v", err)
	}
	sOK := string(rawOK)
	if !strings.Contains(sOK, `"cpu_percent":7.5`) || !strings.Contains(sOK, `"ram_percent":33.3`) {
		t.Fatalf("available percents must serialize as numbers: %s", sOK)
	}
}
