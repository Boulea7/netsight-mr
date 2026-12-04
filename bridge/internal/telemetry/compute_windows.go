package telemetry

import (
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32                     = windows.NewLazySystemDLL("kernel32.dll")
	getSystemTimes               = kernel32.NewProc("GetSystemTimes")
	getActiveProcessorGroupCount = kernel32.NewProc("GetActiveProcessorGroupCount")
	globalMemoryStatusEx         = kernel32.NewProc("GlobalMemoryStatusEx")
)

type cpuSampler struct {
	// mu protects the cumulative interval state; the Collector also coalesces
	// misses, but the sampler itself must be safe if called concurrently (T16).
	mu       sync.Mutex
	interval cpuInterval
}

func (s *cpuSampler) sample() (percent, load1m float64, available bool) {
	// GetSystemTimes covers only the calling thread's processor group on larger hosts.
	groups, _, _ := getActiveProcessorGroupCount.Call()
	if uint16(groups) != 1 {
		return 0, 0, false
	}
	var current processorTimes
	ok, _, _ := getSystemTimes.Call(
		uintptr(unsafe.Pointer(&current.idle)),
		uintptr(unsafe.Pointer(&current.kernel)),
		uintptr(unsafe.Pointer(&current.user)),
	)
	s.mu.Lock()
	defer s.mu.Unlock()
	percent, available = s.interval.utilization(current, ok != 0)
	return percent, 0, available
}

// memoryStatusEx follows the Win32 MEMORYSTATUSEX layout, including its trailing fields.
type memoryStatusEx struct {
	length, memoryLoad           uint32
	totalPhys, availPhys         uint64
	totalPageFile, availPageFile uint64
	totalVirtual, availVirtual   uint64
	availExtendedVirtual         uint64
}

func sampleRealMemory() (totalGB, usedGB, percent float64, available bool) {
	var status memoryStatusEx
	status.length = uint32(unsafe.Sizeof(status))
	ok, _, _ := globalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&status)))
	if ok == 0 || status.totalPhys == 0 || status.availPhys > status.totalPhys {
		return 0, 0, 0, false
	}
	const gib = 1 << 30
	used := status.totalPhys - status.availPhys
	return float64(status.totalPhys) / gib, float64(used) / gib, float64(used) * 100 / float64(status.totalPhys), true
}
