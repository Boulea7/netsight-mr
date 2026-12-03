//go:build !windows

package telemetry

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"time"
)

type cpuSampler struct{}

func (*cpuSampler) sample() (cpuPct, load1m float64, available bool) {
	cpus := float64(runtime.NumCPU())
	if cpus <= 0 {
		cpus = 1
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) > 0 {
				if l, err := strconv.ParseFloat(fields[0], 64); err == nil {
					load1m = l
					cpuPct = clamp((l/cpus)*100.0, 0, 100)
					available = true
				}
			}
		}
		return cpuPct, load1m, available
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "vm.loadavg").Output(); err == nil {
			s := strings.Trim(strings.TrimSpace(string(out)), "{}")
			if fields := strings.Fields(s); len(fields) > 0 {
				if l, err := strconv.ParseFloat(fields[0], 64); err == nil {
					load1m = l
					available = true
				}
			}
		}
		// Measure real aggregate instantaneous process CPU usage divided by logical cores
		if out, err := exec.CommandContext(ctx, "ps", "-A", "-o", "%cpu").Output(); err == nil {
			var sum float64
			for i, line := range strings.Split(string(out), "\n") {
				if i == 0 {
					continue
				}
				if v, err := strconv.ParseFloat(strings.TrimSpace(line), 64); err == nil {
					sum += v
					available = true
				}
			}
			cpuPct = clamp(sum/cpus, 0, 100)
			return cpuPct, load1m, available
		}
		if load1m > 0 {
			cpuPct = clamp((load1m/cpus)*100.0, 0, 100)
		}
	}
	return cpuPct, load1m, available
}

func sampleRealMemory() (totalGB, usedGB, pct float64, available bool) {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
			var totalKB, availKB float64
			var haveAvailable bool
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "MemTotal:") {
					if f := strings.Fields(line); len(f) >= 2 {
						totalKB, _ = strconv.ParseFloat(f[1], 64)
					}
				} else if strings.HasPrefix(line, "MemAvailable:") {
					if f := strings.Fields(line); len(f) >= 2 {
						var err error
						availKB, err = strconv.ParseFloat(f[1], 64)
						haveAvailable = err == nil
					}
				}
			}
			if totalKB > 0 {
				totalGB = totalKB / (1024 * 1024)
				usedGB = (totalKB - availKB) / (1024 * 1024)
				pct = clamp((usedGB/totalGB)*100.0, 0, 100)
				return totalGB, usedGB, pct, haveAvailable && availKB >= 0 && availKB <= totalKB
			}
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.memsize").Output(); err == nil {
			if bytesVal, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && bytesVal > 0 {
				totalGB = bytesVal / (1024 * 1024 * 1024)
				if vmOut, err := exec.CommandContext(ctx, "vm_stat").Output(); err == nil {
					used := parseDarwinVMStatUsedBytes(string(vmOut))
					if used > 0 {
						usedGB = used / (1024 * 1024 * 1024)
						pct = clamp((usedGB/totalGB)*100.0, 0, 100)
						return totalGB, usedGB, pct, true
					}
				}
				return totalGB, 0, 0, false
			}
		}
	}
	return 0, 0, 0, false
}
