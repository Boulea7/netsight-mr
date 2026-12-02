package telemetry

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
)

// HostTelemetry summarizes live or simulated host compute and media metrics.
type HostTelemetry struct {
	CPUPercent        float64 `json:"cpu_percent"`
	RAMPercent        float64 `json:"ram_percent"`
	RAMUsedGB         float64 `json:"ram_used_gb"`
	RAMTotalGB        float64 `json:"ram_total_gb"`
	GPUPercent        float64 `json:"gpu_percent"`
	ThermalC          float64 `json:"thermal_c"`
	ThermalState      string  `json:"thermal_state"`
	ActiveApp         string  `json:"active_app"`
	ActiveTrack       string  `json:"active_track"`
	MediaPlaying      bool    `json:"media_playing"`
	DisplayBrightness int     `json:"display_brightness"`
	UptimeSec         int64   `json:"uptime_sec"`
}

// Payload is the canonical telemetry payload delivered over WS /ws/telemetry.
type Payload struct {
	Mode         string                `json:"mode"`
	Host         HostTelemetry         `json:"host"`
	RAMBudget    actions.RamBudget     `json:"ram_budget"`
	Devices      []actions.DeviceNode  `json:"devices"`
	RecentEvents []actions.ActionEvent `json:"recent_events"`
}

// Envelope wraps every WebSocket server message.
type Envelope struct {
	Type      string `json:"type"`
	Seq       uint64 `json:"seq"`
	Timestamp string `json:"timestamp"`
	Payload   any    `json:"payload"`
}

// Collector samples host telemetry (live OS metrics or organic SimGrid waveforms in --demo mode).
type Collector struct {
	engine    *actions.Engine
	demoMode  bool
	startedAt time.Time
	now       func() time.Time

	mu          sync.Mutex
	lastSample  time.Time
	cachedHost  HostTelemetry
	liveAppName string
}

// NewCollector builds a telemetry collector wired to the Signal Action engine.
func NewCollector(engine *actions.Engine, demoMode bool, nowFn func() time.Time) *Collector {
	if nowFn == nil {
		nowFn = time.Now
	}
	return &Collector{
		engine:    engine,
		demoMode:  demoMode,
		startedAt: nowFn(),
		now:       nowFn,
	}
}

// SampleHost returns current host metrics (synthetic in demo mode, OS-backed in live mode).
func (c *Collector) SampleHost() HostTelemetry {
	now := c.now()
	uptime := int64(math.Max(1, now.Sub(c.startedAt).Seconds()))
	brightness, mediaPlaying, muted, locked := c.engine.HostStateOverlay()

	if c.demoMode {
		t := now.Sub(c.startedAt).Seconds()
		cpu := round1(26.0 + 11.5*math.Sin(t*0.45) + 4.2*math.Cos(t*1.15))
		ramTotal := 32.0
		ramPct := round1(56.0 + 4.8*math.Sin(t*0.21))
		ramUsed := round1(ramTotal * ramPct / 100.0)
		gpu := round1(19.0 + 9.0*math.Sin(t*0.62+1.2))
		temp := round1(49.5 + 3.8*math.Sin(t*0.18) + (cpu-25.0)*0.12)

		app := "NetSight Spatial Deck"
		if locked {
			app = "Terminal Lock Screen"
		}
		track := "Neon Grid // Signal 04"
		if muted {
			track = "Muted // Output Suppressed"
		} else if !mediaPlaying {
			track = "Paused // Neon Grid"
		}

		return HostTelemetry{
			CPUPercent:        clamp(cpu, 4, 98),
			RAMPercent:        clamp(ramPct, 12, 95),
			RAMUsedGB:         ramUsed,
			RAMTotalGB:        ramTotal,
			GPUPercent:        clamp(gpu, 3, 96),
			ThermalC:          clamp(temp, 34, 92),
			ThermalState:      thermalState(temp),
			ActiveApp:         app,
			ActiveTrack:       track,
			MediaPlaying:      mediaPlaying && !muted,
			DisplayBrightness: brightness,
			UptimeSec:         uptime,
		}
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.lastSample.IsZero() && now.Sub(c.lastSample) < 1500*time.Millisecond {
		h := c.cachedHost
		h.UptimeSec = uptime
		h.DisplayBrightness = brightness
		h.MediaPlaying = mediaPlaying && !muted
		return h
	}

	h := sampleLiveHost(uptime, brightness, mediaPlaying && !muted)
	c.cachedHost = h
	c.lastSample = now
	return h
}

// Snapshot builds a full telemetry Payload ready for REST or WebSocket delivery.
func (c *Collector) Snapshot() Payload {
	mode := "live"
	if c.demoMode {
		mode = "demo"
	}
	return Payload{
		Mode:         mode,
		Host:         c.SampleHost(),
		RAMBudget:    c.engine.RAMBudget(),
		Devices:      c.engine.Devices(),
		RecentEvents: c.engine.RecentEvents(),
	}
}

func sampleLiveHost(uptime int64, brightness int, mediaPlaying bool) HostTelemetry {
	var memStats runtime.MemStats
	runtime.ReadMemStats(&memStats)

	cpuPct := sampleLoadCPUPercent()
	ramTotalGB, ramUsedGB, ramPct := sampleSystemMemory()
	tempC := sampleThermalC(cpuPct)
	activeApp := sampleActiveApp()

	return HostTelemetry{
		CPUPercent:        round1(cpuPct),
		RAMPercent:        round1(ramPct),
		RAMUsedGB:         round1(ramUsedGB),
		RAMTotalGB:        round1(ramTotalGB),
		GPUPercent:        round1(clamp(cpuPct*0.55, 2, 95)),
		ThermalC:          round1(tempC),
		ThermalState:      thermalState(tempC),
		ActiveApp:         activeApp,
		ActiveTrack:       "Host Audio Bus",
		MediaPlaying:      mediaPlaying,
		DisplayBrightness: brightness,
		UptimeSec:         uptime,
	}
}

func sampleLoadCPUPercent() float64 {
	cpus := float64(runtime.NumCPU())
	if cpus <= 0 {
		cpus = 1
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/loadavg"); err == nil {
			fields := strings.Fields(string(raw))
			if len(fields) > 0 {
				if load1, err := strconv.ParseFloat(fields[0], 64); err == nil {
					return clamp((load1/cpus)*100.0, 2, 99)
				}
			}
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "sysctl", "-n", "vm.loadavg").Output()
		if err == nil {
			s := strings.Trim(strings.TrimSpace(string(out)), "{}")
			fields := strings.Fields(s)
			if len(fields) > 0 {
				if load1, err := strconv.ParseFloat(fields[0], 64); err == nil {
					return clamp((load1/cpus)*100.0, 2, 99)
				}
			}
		}
	}
	return 18.0
}

func sampleSystemMemory() (totalGB, usedGB, pct float64) {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
			var totalKB, availKB float64
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "MemTotal:") {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						totalKB, _ = strconv.ParseFloat(fields[1], 64)
					}
				} else if strings.HasPrefix(line, "MemAvailable:") {
					fields := strings.Fields(line)
					if len(fields) >= 2 {
						availKB, _ = strconv.ParseFloat(fields[1], 64)
					}
				}
			}
			if totalKB > 0 {
				totalGB = totalKB / (1024 * 1024)
				usedGB = (totalKB - availKB) / (1024 * 1024)
				pct = clamp((usedGB/totalGB)*100.0, 1, 99)
				return totalGB, usedGB, pct
			}
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.memsize").Output(); err == nil {
			if bytesVal, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64); err == nil && bytesVal > 0 {
				totalGB = bytesVal / (1024 * 1024 * 1024)
				// Estimate used memory from vm_stat when available
				if vmOut, err := exec.CommandContext(ctx, "vm_stat").Output(); err == nil {
					used := parseDarwinVMStatUsedBytes(string(vmOut))
					if used > 0 {
						usedGB = used / (1024 * 1024 * 1024)
						pct = clamp((usedGB/totalGB)*100.0, 5, 98)
						return totalGB, usedGB, pct
					}
				}
				return totalGB, totalGB * 0.52, 52.0
			}
		}
	}
	return 16.0, 7.2, 45.0
}

func parseDarwinVMStatUsedBytes(text string) float64 {
	var pageSize float64 = 16384
	var active, wired, compressed float64
	for _, line := range strings.Split(text, "\n") {
		if strings.Contains(line, "page size of ") {
			parts := strings.Split(line, "page size of ")
			if len(parts) == 2 {
				f := strings.Fields(parts[1])
				if len(f) > 0 {
					if ps, err := strconv.ParseFloat(f[0], 64); err == nil && ps > 0 {
						pageSize = ps
					}
				}
			}
			continue
		}
		if strings.HasPrefix(line, "Pages active:") {
			active = parseTrailingNumber(line)
		} else if strings.HasPrefix(line, "Pages wired down:") {
			wired = parseTrailingNumber(line)
		} else if strings.HasPrefix(line, "Pages occupied by compressor:") {
			compressed = parseTrailingNumber(line)
		}
	}
	return (active + wired + compressed) * pageSize
}

func parseTrailingNumber(line string) float64 {
	idx := strings.IndexByte(line, ':')
	if idx < 0 {
		return 0
	}
	val := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line[idx+1:]), "."))
	n, _ := strconv.ParseFloat(val, 64)
	return n
}

func sampleThermalC(cpuPct float64) float64 {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
			if milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && milli > 0 {
				if milli > 1000 {
					return milli / 1000.0
				}
				return milli
			}
		}
	}
	return 44.0 + cpuPct*0.28
}

func sampleActiveApp() string {
	return fmt.Sprintf("netdeck-bridge (%s/%s)", runtime.GOOS, runtime.GOARCH)
}

func thermalState(tempC float64) string {
	switch {
	case tempC >= 82:
		return "critical"
	case tempC >= 70:
		return "elevated"
	default:
		return "nominal"
	}
}

func clamp(v, minV, maxV float64) float64 {
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}

// Hub fans out periodic telemetry frames and real-time action events to WebSocket subscribers.
type Hub struct {
	collector *Collector
	interval  time.Duration
	seq       atomic.Uint64

	mu      sync.RWMutex
	nextID  int
	clients map[int]chan Envelope
}

// NewHub constructs a telemetry broadcast hub.
func NewHub(collector *Collector, engine *actions.Engine, interval time.Duration) *Hub {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	h := &Hub{
		collector: collector,
		interval:  interval,
		clients:   make(map[int]chan Envelope),
	}
	if engine != nil {
		engine.AddEventListener(func(evt actions.ActionEvent) {
			h.BroadcastActionEvent(evt)
		})
	}
	return h
}

// NextEnvelope creates a stamped envelope with a monotonically increasing sequence number.
func (h *Hub) NextEnvelope(msgType string, payload any) Envelope {
	return Envelope{
		Type:      msgType,
		Seq:       h.seq.Add(1),
		Timestamp: time.Now().UTC().Format(time.RFC3339),
		Payload:   payload,
	}
}

// SnapshotEnvelope returns an immediate telemetry envelope for newly connected clients.
func (h *Hub) SnapshotEnvelope() Envelope {
	return h.NextEnvelope("telemetry", h.collector.Snapshot())
}

// Subscribe registers a subscriber channel and returns an unsubscribe cleanup function.
func (h *Hub) Subscribe() (<-chan Envelope, func()) {
	h.mu.Lock()
	h.nextID++
	id := h.nextID
	ch := make(chan Envelope, 16)
	h.clients[id] = ch
	h.mu.Unlock()

	unsub := func() {
		h.mu.Lock()
		if c, ok := h.clients[id]; ok {
			delete(h.clients, id)
			close(c)
		}
		h.mu.Unlock()
	}
	return ch, unsub
}

// SubscriberCount reports the number of connected telemetry subscribers.
func (h *Hub) SubscriberCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients)
}

// BroadcastActionEvent pushes an action_event envelope followed by an updated telemetry snapshot.
func (h *Hub) BroadcastActionEvent(evt actions.ActionEvent) {
	h.broadcast(h.NextEnvelope("action_event", evt))
	h.broadcast(h.SnapshotEnvelope())
}

// Run ticks periodic telemetry broadcasts until ctx is cancelled.
func (h *Hub) Run(ctx context.Context) {
	ticker := time.NewTicker(h.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if h.SubscriberCount() == 0 {
				continue
			}
			h.broadcast(h.SnapshotEnvelope())
		}
	}
}

func (h *Hub) broadcast(env Envelope) {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, ch := range h.clients {
		select {
		case ch <- env:
		default:
			// Drop oldest frame for lagging client rather than stalling hub.
		}
	}
}
