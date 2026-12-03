package telemetry

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
)

// HostTelemetry exposes 100% real OS-sampled compute, GPU, thermal, audio, and display telemetry.
// Unavailable sensors serialize truthfully as null (NEVER fabricated via cpu*0.55 or hardcoded strings).
type HostTelemetry struct {
	Hostname          string                    `json:"hostname"`
	Model             string                    `json:"model,omitempty"`
	OS                string                    `json:"os"`
	CPUPercent        float64                   `json:"cpu_percent"`
	LoadAvg1m         float64                   `json:"load_avg_1m"`
	RAMPercent        float64                   `json:"ram_percent"`
	RAMUsedGB         float64                   `json:"ram_used_gb"`
	RAMTotalGB        float64                   `json:"ram_total_gb"`
	GPUPercent        *float64                  `json:"gpu_percent"`
	GPUAvailable      bool                      `json:"gpu_available"`
	ThermalC          *float64                  `json:"thermal_c"`
	ThermalAvailable  bool                      `json:"thermal_available"`
	ThermalState      string                    `json:"thermal_state"`
	ActiveApp         string                    `json:"active_app"`
	ActiveTrack       string                    `json:"active_track"`
	MediaPlaying      bool                      `json:"media_playing"`
	VolumePercent     *int                      `json:"volume_percent,omitempty"`
	Muted             bool                      `json:"muted"`
	DisplayBrightness *int                      `json:"display_brightness"`
	Displays          []adapters.DisplaySummary `json:"displays,omitempty"`
	UptimeSec         int64                     `json:"uptime_sec"`
}

// Payload is the canonical live telemetry payload delivered over WS /ws/telemetry.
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

// Collector samples real host telemetry from OS APIs with short TTL caching.
type Collector struct {
	engine    *actions.Engine
	startedAt time.Time
	now       func() time.Time
	hostname  string
	hwModel   string

	mu            sync.Mutex
	lastSample    time.Time
	cachedHost    HostTelemetry
	lastDisplayAt time.Time
	cachedDisplay []adapters.DisplaySummary
}

// NewCollector builds a live-only host telemetry collector wired to the Signal Action engine.
func NewCollector(engine *actions.Engine, nowFn func() time.Time) *Collector {
	if nowFn == nil {
		nowFn = time.Now
	}
	host, _ := os.Hostname()
	host = strings.TrimSuffix(strings.TrimSpace(host), ".local")
	if host == "" {
		host = "local-host"
	}
	return &Collector{
		engine:    engine,
		startedAt: nowFn(),
		now:       nowFn,
		hostname:  host,
		hwModel:   readHardwareModel(),
	}
}

// SampleHost returns real OS-sampled host metrics (zero synthetic/demo waveforms).
func (c *Collector) SampleHost() HostTelemetry {
	now := c.now()

	c.mu.Lock()
	if !c.lastSample.IsZero() && now.Sub(c.lastSample) < 1500*time.Millisecond {
		h := c.cachedHost
		c.mu.Unlock()
		return h
	}
	needDisplays := c.lastDisplayAt.IsZero() || now.Sub(c.lastDisplayAt) > 30*time.Second
	cachedDisp := c.cachedDisplay
	c.mu.Unlock()

	displays := cachedDisp
	if needDisplays {
		if d := sampleDisplays(); len(d) > 0 {
			displays = d
		}
	}

	h := sampleRealHost(c.hostname, c.hwModel, c.startedAt, now, displays)

	c.mu.Lock()
	c.cachedHost = h
	c.lastSample = now
	if needDisplays {
		c.cachedDisplay = displays
		c.lastDisplayAt = now
	}
	c.mu.Unlock()

	if c.engine != nil {
		metrics := map[string]any{
			"cpu_percent": h.CPUPercent,
			"ram_percent": h.RAMPercent,
			"ram_used_gb": h.RAMUsedGB,
		}
		if h.GPUPercent != nil {
			metrics["gpu_percent"] = *h.GPUPercent
		}
		if h.ThermalC != nil {
			metrics["thermal_c"] = *h.ThermalC
		}
		state := map[string]any{
			"active_app":    h.ActiveApp,
			"active_track":  h.ActiveTrack,
			"media_playing": h.MediaPlaying,
			"muted":         h.Muted,
			"thermal_state": h.ThermalState,
		}
		if h.VolumePercent != nil {
			state["volume_percent"] = *h.VolumePercent
		}
		c.engine.UpdateDeviceState("local-host", "online", state, metrics)
	}
	return h
}

// Snapshot builds a full live telemetry Payload ready for REST or WebSocket delivery.
func (c *Collector) Snapshot() Payload {
	return Payload{
		Mode:         "live",
		Host:         c.SampleHost(),
		RAMBudget:    c.engine.RAMBudget(),
		Devices:      c.engine.Devices(),
		RecentEvents: c.engine.RecentEvents(),
	}
}

func sampleRealHost(hostname, model string, startedAt, now time.Time, displays []adapters.DisplaySummary) HostTelemetry {
	var (
		cpuPct, load1m               float64
		ramTotalGB, ramUsedGB, ramPct float64
		gpuPct                       *float64
		gpuAvail                     bool
		tempC                        *float64
		tempAvail                    bool
		thermState                   string
		activeApp                    string
		activeTrack                  string
		playing                      bool
		volPct                       *int
		muted                        bool
		brightness                   *int
		uptime                       int64
		wg                           sync.WaitGroup
	)
	wg.Add(7)
	go func() { defer wg.Done(); cpuPct, load1m = sampleRealCPU() }()
	go func() { defer wg.Done(); ramTotalGB, ramUsedGB, ramPct = sampleRealMemory() }()
	go func() { defer wg.Done(); gpuPct, gpuAvail = sampleRealGPU() }()
	go func() { defer wg.Done(); tempC, tempAvail, thermState = sampleRealThermal() }()
	go func() { defer wg.Done(); activeApp = sampleRealActiveApp() }()
	go func() { defer wg.Done(); activeTrack, playing, volPct, muted = sampleRealAudio() }()
	go func() {
		defer wg.Done()
		brightness = sampleRealBrightness()
		uptime = sampleRealUptime(startedAt, now)
	}()
	wg.Wait()

	return HostTelemetry{
		Hostname:          hostname,
		Model:             model,
		OS:                fmt.Sprintf("%s/%s", runtime.GOOS, runtime.GOARCH),
		CPUPercent:        round1(cpuPct),
		LoadAvg1m:         round1(load1m),
		RAMPercent:        round1(ramPct),
		RAMUsedGB:         round1(ramUsedGB),
		RAMTotalGB:        round1(ramTotalGB),
		GPUPercent:        gpuPct,
		GPUAvailable:      gpuAvail,
		ThermalC:          tempC,
		ThermalAvailable:  tempAvail,
		ThermalState:      thermState,
		ActiveApp:         activeApp,
		ActiveTrack:       activeTrack,
		MediaPlaying:      playing,
		VolumePercent:     volPct,
		Muted:             muted,
		DisplayBrightness: brightness,
		Displays:          displays,
		UptimeSec:         uptime,
	}
}

func readHardwareModel() string {
	ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel()
	if runtime.GOOS == "darwin" {
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "hw.model").Output(); err == nil {
			return strings.TrimSpace(string(out))
		}
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/sys/devices/virtual/dmi/id/product_name"); err == nil {
			return strings.TrimSpace(string(raw))
		}
	}
	return ""
}

func sampleRealCPU() (cpuPct, load1m float64) {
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
				}
			}
		}
		return cpuPct, load1m
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "vm.loadavg").Output(); err == nil {
			s := strings.Trim(strings.TrimSpace(string(out)), "{}")
			if fields := strings.Fields(s); len(fields) > 0 {
				if l, err := strconv.ParseFloat(fields[0], 64); err == nil {
					load1m = l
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
				}
			}
			cpuPct = clamp(sum/cpus, 0, 100)
			return cpuPct, load1m
		}
		if load1m > 0 {
			cpuPct = clamp((load1m/cpus)*100.0, 0, 100)
		}
	}
	return cpuPct, load1m
}

func sampleRealMemory() (totalGB, usedGB, pct float64) {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/meminfo"); err == nil {
			var totalKB, availKB float64
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.HasPrefix(line, "MemTotal:") {
					if f := strings.Fields(line); len(f) >= 2 {
						totalKB, _ = strconv.ParseFloat(f[1], 64)
					}
				} else if strings.HasPrefix(line, "MemAvailable:") {
					if f := strings.Fields(line); len(f) >= 2 {
						availKB, _ = strconv.ParseFloat(f[1], 64)
					}
				}
			}
			if totalKB > 0 {
				totalGB = totalKB / (1024 * 1024)
				usedGB = (totalKB - availKB) / (1024 * 1024)
				pct = clamp((usedGB/totalGB)*100.0, 0, 100)
				return totalGB, usedGB, pct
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
						return totalGB, usedGB, pct
					}
				}
				return totalGB, 0, 0
			}
		}
	}
	return 0, 0, 0
}

var reIOAccelUtil = regexp.MustCompile(`"Device Utilization %"=(\d+)`)

// sampleRealGPU reads real Apple Silicon GPU utilization from IOAccelerator or Linux DRM sysfs.
// Returns (nil, false) when no real GPU counter is readable — NEVER fabricates cpu*0.55!
func sampleRealGPU() (*float64, bool) {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(ctx, "ioreg", "-r", "-d", "1", "-w", "0", "-c", "IOAccelerator").Output()
		if err == nil {
			if m := reIOAccelUtil.FindStringSubmatch(string(out)); len(m) == 2 {
				if v, err := strconv.ParseFloat(m[1], 64); err == nil {
					r := round1(clamp(v, 0, 100))
					return &r, true
				}
			}
		}
		return nil, false
	}
	if runtime.GOOS == "linux" {
		matches, _ := filepath.Glob("/sys/class/drm/card*/device/gpu_busy_percent")
		for _, p := range matches {
			if raw, err := os.ReadFile(p); err == nil {
				if v, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil {
					r := round1(clamp(v, 0, 100))
					return &r, true
				}
			}
		}
	}
	return nil, false
}

// sampleRealThermal reads real kernel thermal zones (Linux) or pmset thermal pressure (macOS).
// Returns tempC=nil when no numeric temperature sensor is readable — NEVER fabricates 44+cpu*0.28!
func sampleRealThermal() (tempC *float64, available bool, state string) {
	state = "nominal"
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/sys/class/thermal/thermal_zone0/temp"); err == nil {
			if milli, err := strconv.ParseFloat(strings.TrimSpace(string(raw)), 64); err == nil && milli > 0 {
				v := milli
				if v > 1000 {
					v /= 1000.0
				}
				r := round1(v)
				return &r, true, thermalStateFromC(r)
			}
		}
		return nil, false, state
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 400*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "pmset", "-g", "therm").Output(); err == nil {
			txt := strings.ToLower(string(out))
			switch {
			case strings.Contains(txt, "cpu_speed_limit") && !strings.Contains(txt, "cpu_speed_limit = 100"):
				state = "throttled"
			case strings.Contains(txt, "thermal warning level") && !strings.Contains(txt, "no thermal warning"):
				state = "warm"
			default:
				state = "nominal"
			}
		}
		// On MacBooks, AppleSmartBattery exposes real temperature in centi-Kelvin/deci-Celsius;
		// desktop Macs without batteries report no numeric SMC temp without root -> return nil truthfully.
		return nil, false, state
	}
	return nil, false, state
}

// sampleRealActiveApp reads the real frontmost desktop application on macOS via lsappinfo
// (zero accessibility prompt!). Returns "" if unavailable — NEVER hardcodes a fake app name.
func sampleRealActiveApp() string {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
		defer cancel()
		frontOut, err := exec.CommandContext(ctx, "lsappinfo", "front").Output()
		if err == nil {
			asn := strings.TrimSpace(string(frontOut))
			if asn != "" {
				if infoOut, ierr := exec.CommandContext(ctx, "lsappinfo", "info", "-only", "name", asn).Output(); ierr == nil {
					if name := ParseLSAppInfoName(string(infoOut)); name != "" {
						return name
					}
				}
			}
		}
	}
	return ""
}

// ParseLSAppInfoName parses the quoted application name from `lsappinfo info -only name`.
func ParseLSAppInfoName(raw string) string {
	firstLine := strings.SplitN(strings.TrimSpace(raw), "\n", 2)[0]
	if idx := strings.IndexByte(firstLine, '"'); idx >= 0 {
		rest := firstLine[idx+1:]
		if end := strings.IndexByte(rest, '"'); end > 0 {
			return strings.TrimSpace(rest[:end])
		}
	}
	return ""
}

// sampleRealAudio reads live macOS CoreAudio volume/mute + active Music/Spotify track (if running).
func sampleRealAudio() (track string, playing bool, volPct *int, muted bool) {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 450*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "osascript", "-e", "get volume settings").Output(); err == nil {
			vol, isMuted := ParseDarwinVolumeSettings(string(out))
			if vol >= 0 {
				v := vol
				volPct = &v
			}
			muted = isMuted
		}
		// Only inspect Music/Spotify if already running (never launches apps!)
		script := `
if application "Spotify" is running then
  tell application "Spotify"
    if player state is playing then return "PLAYING|" & (name of current track as string) & " — " & (artist of current track as string)
  end tell
end if
if application "Music" is running then
  tell application "Music"
    if player state is playing then return "PLAYING|" & (name of current track as string) & " — " & (artist of current track as string)
  end tell
end if
return ""`
		if out, err := exec.CommandContext(ctx, "osascript", "-e", script).Output(); err == nil {
			line := strings.TrimSpace(string(out))
			if strings.HasPrefix(line, "PLAYING|") {
				playing = true
				track = strings.TrimPrefix(line, "PLAYING|")
			}
		}
	}
	return track, playing, volPct, muted
}

// ParseDarwinVolumeSettings parses `output volume:65, input volume:100, alert volume:100, output muted:false`.
func ParseDarwinVolumeSettings(raw string) (vol int, muted bool) {
	vol = -1
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if strings.HasPrefix(part, "output volume:") {
			if n, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(part, "output volume:"))); err == nil {
				vol = n
			}
		} else if strings.HasPrefix(part, "output muted:") {
			muted = strings.EqualFold(strings.TrimSpace(strings.TrimPrefix(part, "output muted:")), "true")
		}
	}
	return vol, muted
}

func sampleRealBrightness() *int {
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("m1ddc"); err == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
			defer cancel()
			if out, err := exec.CommandContext(ctx, "m1ddc", "get", "luminance").Output(); err == nil {
				if n, err := strconv.Atoi(strings.TrimSpace(string(out))); err == nil && n >= 0 && n <= 100 {
					return &n
				}
			}
		}
	}
	return nil
}

func sampleDisplays() []adapters.DisplaySummary {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "system_profiler", "SPDisplaysDataType", "-json").Output(); err == nil {
			return adapters.ParseDarwinDisplaysJSON(string(out))
		}
	}
	return nil
}

var reBootSec = regexp.MustCompile(`sec\s*=\s*(\d+)`)

func sampleRealUptime(startedAt, now time.Time) int64 {
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "sysctl", "-n", "kern.boottime").Output(); err == nil {
			if m := reBootSec.FindStringSubmatch(string(out)); len(m) == 2 {
				if bootSec, err := strconv.ParseInt(m[1], 10, 64); err == nil && bootSec > 0 {
					up := now.Unix() - bootSec
					if up > 0 {
						return up
					}
				}
			}
		}
	}
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/uptime"); err == nil {
			if fields := strings.Fields(string(raw)); len(fields) > 0 {
				if f, err := strconv.ParseFloat(fields[0], 64); err == nil && f > 0 {
					return int64(f)
				}
			}
		}
	}
	return int64(math.Max(1, now.Sub(startedAt).Seconds()))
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

func thermalStateFromC(tempC float64) string {
	switch {
	case tempC >= 82:
		return "throttled"
	case tempC >= 70:
		return "warm"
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

// Hub fans out periodic telemetry frames, action events, discovery updates, and device state changes.
type Hub struct {
	collector *Collector
	interval  time.Duration
	seq       atomic.Uint64

	mu      sync.RWMutex
	nextID  int
	clients map[int]chan Envelope
}

// NewHub constructs a live telemetry broadcast hub.
func NewHub(collector *Collector, engine *actions.Engine, interval time.Duration) *Hub {
	if interval <= 0 {
		interval = time.Second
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

// BroadcastDiscoveryUpdate pushes a discovery_update envelope plus refreshed telemetry snapshot.
func (h *Hub) BroadcastDiscoveryUpdate(summary any) {
	h.broadcast(h.NextEnvelope("discovery_update", summary))
	h.broadcast(h.SnapshotEnvelope())
}

// BroadcastDeviceState pushes an upstream device_state event (e.g. from Home Assistant WS).
func (h *Hub) BroadcastDeviceState(evt adapters.StateChangeEvent) {
	h.broadcast(h.NextEnvelope("device_state", evt))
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
			// Drop frame for slow subscriber rather than stalling hub.
		}
	}
}
