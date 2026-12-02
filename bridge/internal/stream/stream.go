package stream

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

const (
	// MultipartBoundary is the canonical MJPEG multipart boundary exposed in Content-Type.
	MultipartBoundary = "netsightframe"
	frameWidth        = 640
	frameHeight       = 360
)

var (
	colBgDark    = color.RGBA{9, 14, 22, 255}
	colPanelBg   = color.RGBA{16, 26, 40, 220}
	colGridLine  = color.RGBA{26, 48, 70, 140}
	colCyan      = color.RGBA{56, 224, 255, 255}
	colCyanSoft  = color.RGBA{56, 224, 255, 85}
	colAmber     = color.RGBA{255, 184, 56, 255}
	colAmberSoft = color.RGBA{255, 184, 56, 95}
	colGreen     = color.RGBA{52, 232, 158, 255}
	colRed       = color.RGBA{255, 82, 102, 255}
	colWhite     = color.RGBA{236, 244, 252, 255}
	colMuted     = color.RGBA{138, 162, 186, 255}
)

// Options configures the MJPEG/snapshot frame provider.
type Options struct {
	Engine       *actions.Engine
	Collector    *telemetry.Collector
	DemoMode     bool
	LiveScreen   bool
	FLVURL       string
	FLVDeviceID  string
	RTSPURL      string
	RTSPDeviceID string
	RelaySources map[string]string // deviceID -> http/https/rtsp/rtsps URL
	JPEGQuality  int
}

type relayCache struct {
	frame []byte
	at    time.Time
	err   string
}

// Manager produces live procedural, macOS screencapture, or OBS FLV / RTSP relay JPEG frames.
type Manager struct {
	engine       *actions.Engine
	collector    *telemetry.Collector
	demoMode     bool
	liveScreen   bool
	relaySources map[string]string
	quality      int
	frameSeq     atomic.Uint64

	relayMu    sync.RWMutex
	relayState map[string]*relayCache

	screenMu    sync.Mutex
	screenFrame []byte
	screenAt    time.Time
}

// NewManager creates a new stream Manager.
func NewManager(opts Options) *Manager {
	q := opts.JPEGQuality
	if q <= 0 || q > 100 {
		q = 80
	}
	sources := make(map[string]string)
	for devID, src := range opts.RelaySources {
		if err := config.ValidateStreamURL(src); err == nil {
			sources[devID] = strings.TrimSpace(src)
		}
	}
	if u := strings.TrimSpace(opts.FLVURL); u != "" {
		if err := config.ValidateStreamURL(u); err == nil {
			dev := opts.FLVDeviceID
			if dev == "" {
				dev = "workstation-mac"
			}
			sources[dev] = u
		}
	}
	if u := strings.TrimSpace(opts.RTSPURL); u != "" {
		if err := config.ValidateStreamURL(u); err == nil {
			dev := opts.RTSPDeviceID
			if dev == "" {
				dev = "camera-uplink"
			}
			sources[dev] = u
		}
	}
	return &Manager{
		engine:       opts.Engine,
		collector:    opts.Collector,
		demoMode:     opts.DemoMode,
		liveScreen:   opts.LiveScreen,
		relaySources: sources,
		relayState:   make(map[string]*relayCache),
		quality:      q,
	}
}

// StartRelay launches background relay loops for configured --flv-url, --rtsp-url, or YAML stream_source entries.
func (m *Manager) StartRelay(ctx context.Context) {
	for devID, srcURL := range m.relaySources {
		go m.relayLoop(ctx, devID, srcURL)
	}
}

// FrameJPEG returns a single fresh JPEG frame for deviceID.
func (m *Manager) FrameJPEG(ctx context.Context, deviceID string) ([]byte, error) {
	dev, ok := m.engine.Device(deviceID)
	if !ok {
		return nil, fmt.Errorf("unknown device %q", deviceID)
	}

	// 1. Optional upstream OBS FLV / RTSP / MJPEG relay for targeted device
	if _, hasRelay := m.relaySources[deviceID]; hasRelay {
		if frame := m.latestRelayFrame(deviceID); len(frame) > 0 {
			return frame, nil
		}
	}

	// 2. Optional macOS screencapture for live workstation feed
	if !m.demoMode && m.liveScreen && runtime.GOOS == "darwin" && dev.Kind == "workstation" {
		if frame, err := m.captureMacScreen(ctx); err == nil && len(frame) > 0 {
			return frame, nil
		}
	}

	// 3. Crisp procedural animated Go JPEG HUD frame
	return m.renderProceduralJPEG(dev)
}

// ServeSnapshot serves GET /api/v1/devices/:id/snapshot.jpg.
func (m *Manager) ServeSnapshot(w http.ResponseWriter, r *http.Request, deviceID string) {
	jpg, err := m.FrameJPEG(r.Context(), deviceID)
	if err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Content-Length", strconv.Itoa(len(jpg)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(jpg)
}

// ServeMJPEG serves GET /stream/:deviceId.mjpeg with multipart/x-mixed-replace JPEG frames.
func (m *Manager) ServeMJPEG(w http.ResponseWriter, r *http.Request, deviceID string) {
	if !m.engine.HasDevice(deviceID) {
		http.Error(w, "device not found", http.StatusNotFound)
		return
	}
	fps := 8
	if rawFPS := r.URL.Query().Get("fps"); rawFPS != "" {
		if parsed, err := strconv.Atoi(rawFPS); err == nil {
			fps = minInt(maxInt(parsed, 1), 30)
		}
	}
	maxFrames := 0
	if rawMax := r.URL.Query().Get("max_frames"); rawMax != "" {
		if parsed, err := strconv.Atoi(rawMax); err == nil && parsed > 0 {
			maxFrames = parsed
		}
	}

	w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary="+MultipartBoundary)
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("Connection", "close")
	w.WriteHeader(http.StatusOK)

	flusher, _ := w.(http.Flusher)
	interval := time.Second / time.Duration(fps)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	sent := 0
	for {
		jpg, err := m.FrameJPEG(r.Context(), deviceID)
		if err != nil {
			return
		}
		header := fmt.Sprintf("--%s\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", MultipartBoundary, len(jpg))
		if _, err := io.WriteString(w, header); err != nil {
			return
		}
		if _, err := w.Write(jpg); err != nil {
			return
		}
		if _, err := io.WriteString(w, "\r\n"); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
		sent++
		if maxFrames > 0 && sent >= maxFrames {
			_, _ = io.WriteString(w, fmt.Sprintf("--%s--\r\n", MultipartBoundary))
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
	}
}

func (m *Manager) renderProceduralJPEG(dev actions.DeviceNode) ([]byte, error) {
	seq := m.frameSeq.Add(1)
	now := time.Now()
	phase := float64(now.UnixMilli()%60000) / 1000.0
	host := m.collector.SampleHost()
	budget := m.engine.RAMBudget()

	img := image.NewRGBA(image.Rect(0, 0, frameWidth, frameHeight))
	fillRect(img, 0, 0, frameWidth, frameHeight, colBgDark)

	// Subtle grid + tactical scanlines
	for x := 0; x < frameWidth; x += 32 {
		drawLine(img, x, 0, x, frameHeight-1, color.RGBA{18, 34, 52, 90})
	}
	for y := 0; y < frameHeight; y += 32 {
		drawLine(img, 0, y, frameWidth-1, y, color.RGBA{18, 34, 52, 90})
	}
	for y := 0; y < frameHeight; y += 4 {
		drawLine(img, 0, y, frameWidth-1, y, color.RGBA{0, 0, 0, 35})
	}

	accent := colCyan
	if dev.Status == "isolated" || dev.Status == "locked" {
		accent = colRed
	} else if dev.Kind == "smart_node" {
		accent = colAmber
	}

	// Tactical corner reticle brackets
	drawCornerBrackets(img, 10, 10, frameWidth-20, frameHeight-20, 22, 2, accent)

	// Top HUD header bar
	fillRect(img, 18, 18, frameWidth-36, 36, colPanelBg)
	strokeRect(img, 18, 18, frameWidth-36, 36, 1, color.RGBA{accent.R, accent.G, accent.B, 140})
	drawText(img, 28, 29, fmt.Sprintf("NETSIGHT // %s", dev.Name), 2, colWhite)

	statusCol := colGreen
	statusTxt := strings.ToUpper(dev.Status)
	if dev.Status == "isolated" || dev.Status == "locked" {
		statusCol = colRed
	}
	drawCircle(img, frameWidth-128, 36, 5, statusCol)
	drawText(img, frameWidth-116, 30, statusTxt, 2, statusCol)

	// Device-specific live animated visual payload
	switch dev.Kind {
	case "workstation":
		renderWorkstationPanel(img, dev, host, phase, seq)
	case "media":
		renderMediaConsolePanel(img, dev, host, phase)
	case "smart_node":
		renderSmartNodePanel(img, dev, phase)
	case "camera":
		renderCameraUplinkPanel(img, dev, phase, seq)
	default:
		renderWorkstationPanel(img, dev, host, phase, seq)
	}

	// Bottom telemetry strip
	fillRect(img, 18, frameHeight-44, frameWidth-36, 26, colPanelBg)
	footer := fmt.Sprintf("ID:%s  RAM:%d/%d  SIG:%d%%  %s",
		dev.ID, budget.AvailableInt, budget.Max, dev.SignalStrength, now.UTC().Format("15:04:05"))
	drawText(img, 28, frameHeight-35, footer, 1, colMuted)

	// State overlays for interactive visual confirmation when actions trigger
	if dimmed, _ := dev.State["dimmed"].(bool); dimmed {
		fillRect(img, 0, 0, frameWidth, frameHeight, color.RGBA{4, 8, 14, 130})
		fillRect(img, frameWidth/2-115, frameHeight/2-22, 230, 44, color.RGBA{12, 20, 32, 230})
		strokeRect(img, frameWidth/2-115, frameHeight/2-22, 230, 44, 2, colAmber)
		drawText(img, frameWidth/2-96, frameHeight/2-7, "MR DIM ACTIVE 25%", 2, colAmber)
	}
	if locked, _ := dev.State["locked"].(bool); locked {
		fillRect(img, 0, 0, frameWidth, frameHeight, color.RGBA{30, 8, 14, 150})
		fillRect(img, frameWidth/2-130, frameHeight/2-24, 260, 48, color.RGBA{24, 8, 12, 240})
		strokeRect(img, frameWidth/2-130, frameHeight/2-24, 260, 48, 2, colRed)
		drawText(img, frameWidth/2-110, frameHeight/2-7, "TERMINAL LOCKED", 2, colRed)
	}
	if isolated, _ := dev.State["isolated"].(bool); isolated {
		fillRect(img, 0, 0, frameWidth, frameHeight, color.RGBA{36, 10, 14, 155})
		fillRect(img, frameWidth/2-130, frameHeight/2-24, 260, 48, color.RGBA{26, 8, 14, 240})
		strokeRect(img, frameWidth/2-130, frameHeight/2-24, 260, 48, 2, colRed)
		drawText(img, frameWidth/2-104, frameHeight/2-7, "NODE ISOLATED", 2, colRed)
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: m.quality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderWorkstationPanel(img *image.RGBA, dev actions.DeviceNode, host telemetry.HostTelemetry, phase float64, seq uint64) {
	// Left terminal pane
	fillRect(img, 24, 66, 352, 236, colPanelBg)
	strokeRect(img, 24, 66, 352, 236, 1, colCyanSoft)
	drawText(img, 36, 76, "> TELEMETRY TERMINAL // LIVE", 1, colCyan)

	lines := []string{
		fmt.Sprintf("HOST APP : %s", host.ActiveApp),
		fmt.Sprintf("CPU LOAD : %5.1f%%  [NOMINAL]", host.CPUPercent),
		fmt.Sprintf("MEM USED : %4.1f / %.0f GB (%.1f%%)", host.RAMUsedGB, host.RAMTotalGB, host.RAMPercent),
		fmt.Sprintf("GPU PIPE : %5.1f%%  THERM: %.1fC", host.GPUPercent, host.ThermalC),
		fmt.Sprintf("DISPLAY  : BRIGHT %d%%  FRAME #%d", host.DisplayBrightness, seq),
		"LINK     : MDNS _NETSIGHT._TCP OK",
		"GUARD    : ALLOWLIST ENFORCED",
	}
	if last, ok := dev.State["last_action"].(string); ok && last != "" {
		lines = append(lines, fmt.Sprintf("LAST ACT : %s", strings.ToUpper(last)))
	}
	for i, line := range lines {
		c := colWhite
		if i == 0 || i == len(lines)-1 {
			c = colAmber
		}
		drawText(img, 36, 98+i*18, line, 1, c)
	}

	// Scrolling wave sparkline inside terminal bottom
	baseY := 274
	for x := 0; x < 326; x += 3 {
		v := math.Sin(phase*2.2+float64(x)*0.045)*14 + math.Cos(phase*1.1+float64(x)*0.09)*6
		py := baseY - int(v)
		fillRect(img, 36+x, py, 2, 2, colCyan)
	}

	// Right metrics meters
	fillRect(img, 388, 66, 228, 236, colPanelBg)
	strokeRect(img, 388, 66, 228, 236, 1, colAmberSoft)
	drawText(img, 400, 76, "HOST RESOURCES", 1, colAmber)

	drawMeter(img, 400, 102, 200, "CPU", host.CPUPercent, colCyan)
	drawMeter(img, 400, 148, 200, "RAM", host.RAMPercent, colAmber)
	drawMeter(img, 400, 194, 200, "GPU", host.GPUPercent, colGreen)
	drawMeter(img, 400, 240, 200, "TEMP", host.ThermalC, colRed)
}

func renderMediaConsolePanel(img *image.RGBA, dev actions.DeviceNode, host telemetry.HostTelemetry, phase float64) {
	playing, _ := dev.State["media_playing"].(bool)
	muted, _ := dev.State["muted"].(bool)
	route, _ := dev.State["audio_route"].(string)
	if route == "" {
		route = "HEADSET SPATIAL"
	}

	fillRect(img, 24, 66, 592, 236, colPanelBg)
	strokeRect(img, 24, 66, 592, 236, 1, colCyanSoft)

	stateLabel := "PLAYING"
	stateCol := colGreen
	if muted {
		stateLabel = "MUTED"
		stateCol = colRed
	} else if !playing {
		stateLabel = "PAUSED"
		stateCol = colAmber
	}

	drawText(img, 38, 80, fmt.Sprintf("DECK // %s", host.ActiveTrack), 2, colWhite)
	drawText(img, 38, 106, fmt.Sprintf("BUS: %s   STATE: %s", route, stateLabel), 1, stateCol)

	// 24-band spectrum analyzer
	bars := 24
	barW := 18
	gap := 5
	startX := 42
	baseY := 272
	for i := 0; i < bars; i++ {
		amp := 0.12
		if playing && !muted {
			amp = 0.25 + 0.65*math.Abs(math.Sin(phase*3.4+float64(i)*0.42)*math.Cos(phase*1.7-float64(i)*0.23))
		}
		h := int(amp * 130)
		if h < 6 {
			h = 6
		}
		c := colCyan
		if i%4 == 0 {
			c = colAmber
		}
		if muted {
			c = colMuted
		}
		fillRect(img, startX+i*(barW+gap), baseY-h, barW, h, c)
		fillRect(img, startX+i*(barW+gap), baseY-h-4, barW, 2, colWhite)
	}
}

func renderSmartNodePanel(img *image.RGBA, dev actions.DeviceNode, phase float64) {
	power, _ := dev.State["power"].(string)
	brightness, _ := dev.State["brightness"].(int)
	lux := 340
	if l, ok := dev.Metrics["lux"].(int); ok {
		lux = l
	}

	fillRect(img, 24, 66, 592, 236, colPanelBg)
	strokeRect(img, 24, 66, 592, 236, 1, colAmberSoft)

	// Left ambient radial glow
	cx, cy := 170, 184
	if power != "off" {
		pulse := int(4 * math.Sin(phase*2.0))
		alpha := uint8(minInt(220, maxInt(40, brightness*2)))
		drawCircle(img, cx, cy, 78+pulse, color.RGBA{255, 184, 56, alpha / 4})
		drawCircle(img, cx, cy, 52+pulse/2, color.RGBA{255, 198, 86, alpha / 2})
		drawCircle(img, cx, cy, 26, color.RGBA{255, 224, 140, alpha})
	} else {
		drawCircle(img, cx, cy, 46, color.RGBA{40, 52, 68, 180})
	}
	drawText(img, 114, 276, fmt.Sprintf("AMBIENT %d LUX", lux), 1, colAmber)

	// Right node telemetry
	drawText(img, 310, 86, "ENVIRONMENT CONTROLLER", 2, colWhite)
	drawText(img, 310, 122, fmt.Sprintf("POWER CIRCUIT : %s", strings.ToUpper(power)), 1, colGreen)
	drawText(img, 310, 144, fmt.Sprintf("BRIGHTNESS    : %d%%", brightness), 1, colAmber)
	drawText(img, 310, 166, "PROTOCOL      : MATTER / HOME ASSISTANT", 1, colCyan)
	drawText(img, 310, 188, "ZONE TEMP     : 23.4 C  SNR 98%", 1, colMuted)
	drawMeter(img, 310, 222, 260, "DIMMER", float64(brightness), colAmber)
}

func renderCameraUplinkPanel(img *image.RGBA, dev actions.DeviceNode, phase float64, seq uint64) {
	fillRect(img, 24, 66, 592, 236, color.RGBA{8, 16, 20, 235})
	strokeRect(img, 24, 66, 592, 236, 1, colCyanSoft)

	// Perspective spatial floor grid
	horizonY := 148
	drawLine(img, 26, horizonY, 614, horizonY, colCyanSoft)
	for i := -4; i <= 4; i++ {
		drawLine(img, 320+i*24, horizonY, 320+i*92, 298, color.RGBA{40, 140, 170, 90})
	}
	for row := 1; row <= 4; row++ {
		y := horizonY + row*row*9
		if y < 298 {
			drawLine(img, 26, y, 614, y, color.RGBA{40, 140, 170, 75})
		}
	}

	// Animated moving tracking target box + reticle crosshair
	tx := 250 + int(110*math.Sin(phase*0.85))
	ty := 124 + int(28*math.Cos(phase*1.2))
	drawCornerBrackets(img, tx, ty, 96, 84, 16, 2, colAmber)
	drawLine(img, tx+48, ty-8, tx+48, ty+92, colAmberSoft)
	drawLine(img, tx-8, ty+42, tx+104, ty+42, colAmberSoft)
	drawText(img, tx, ty-14, "TGT-01 LOCKED", 1, colAmber)

	// Live REC dot + sweep scanline
	scanY := 68 + int(math.Mod(phase*95, 230))
	drawLine(img, 26, scanY, 614, scanY, color.RGBA{56, 224, 255, 110})

	if (seq/4)%2 == 0 {
		drawCircle(img, 44, 84, 5, colRed)
	}
	marks, _ := dev.State["bookmarks"].(int)
	drawText(img, 56, 78, fmt.Sprintf("REC // OPTIC-01  30FPS  MARKS:%d", marks), 1, colWhite)
}

func drawMeter(img *image.RGBA, x, y, w int, label string, pct float64, col color.RGBA) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	drawText(img, x, y, fmt.Sprintf("%s %5.1f%%", label, pct), 1, colWhite)
	barY := y + 14
	fillRect(img, x, barY, w, 12, color.RGBA{26, 40, 56, 255})
	fillW := int(float64(w) * pct / 100.0)
	if fillW > 0 {
		fillRect(img, x, barY, fillW, 12, col)
	}
	strokeRect(img, x, barY, w, 12, 1, color.RGBA{col.R, col.G, col.B, 140})
}

func drawCornerBrackets(img *image.RGBA, x, y, w, h, arm, thick int, col color.RGBA) {
	// Top-left
	fillRect(img, x, y, arm, thick, col)
	fillRect(img, x, y, thick, arm, col)
	// Top-right
	fillRect(img, x+w-arm, y, arm, thick, col)
	fillRect(img, x+w-thick, y, thick, arm, col)
	// Bottom-left
	fillRect(img, x, y+h-thick, arm, thick, col)
	fillRect(img, x, y+h-arm, thick, arm, col)
	// Bottom-right
	fillRect(img, x+w-arm, y+h-thick, arm, thick, col)
	fillRect(img, x+w-thick, y+h-arm, thick, arm, col)
}

func (m *Manager) captureMacScreen(ctx context.Context) ([]byte, error) {
	m.screenMu.Lock()
	defer m.screenMu.Unlock()
	if time.Since(m.screenAt) < 250*time.Millisecond && len(m.screenFrame) > 0 {
		return m.screenFrame, nil
	}
	tmpFile, err := os.CreateTemp("", "netsight-screen-*.jpg")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := exec.CommandContext(cmdCtx, "screencapture", "-x", "-t", "jpg", tmpPath).Run(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, err
	}
	m.screenFrame = data
	m.screenAt = time.Now()
	return data, nil
}

func (m *Manager) latestRelayFrame(deviceID string) []byte {
	m.relayMu.RLock()
	defer m.relayMu.RUnlock()
	rc, ok := m.relayState[deviceID]
	if !ok || len(rc.frame) == 0 || time.Since(rc.at) > 10*time.Second {
		return nil
	}
	out := make([]byte, len(rc.frame))
	copy(out, rc.frame)
	return out
}

func (m *Manager) setRelayFrame(deviceID string, jpg []byte) {
	cp := make([]byte, len(jpg))
	copy(cp, jpg)
	m.relayMu.Lock()
	rc, ok := m.relayState[deviceID]
	if !ok {
		rc = &relayCache{}
		m.relayState[deviceID] = rc
	}
	rc.frame = cp
	rc.at = time.Now()
	rc.err = ""
	m.relayMu.Unlock()
}

func (m *Manager) relayLoop(ctx context.Context, deviceID, srcURL string) {
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.consumeUpstream(ctx, deviceID, srcURL)
		if err != nil {
			m.relayMu.Lock()
			rc, ok := m.relayState[deviceID]
			if !ok {
				rc = &relayCache{}
				m.relayState[deviceID] = rc
			}
			rc.err = err.Error()
			m.relayMu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *Manager) consumeUpstream(ctx context.Context, deviceID, srcURL string) error {
	if err := config.ValidateStreamURL(srcURL); err != nil {
		return err
	}
	lower := strings.ToLower(srcURL)
	isRTSP := strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://")

	if !isRTSP {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
		if err != nil {
			return err
		}
		client := &http.Client{}
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		ct := resp.Header.Get("Content-Type")
		mediaType, params, _ := mime.ParseMediaType(ct)

		// Direct upstream MJPEG multipart passthrough (zero external tools needed)
		if strings.HasPrefix(mediaType, "multipart/") && params["boundary"] != "" {
			defer resp.Body.Close()
			mr := multipart.NewReader(resp.Body, params["boundary"])
			for {
				part, err := mr.NextPart()
				if err != nil {
					return err
				}
				frame, err := io.ReadAll(io.LimitReader(part, 8<<20))
				_ = part.Close()
				if err != nil {
					return err
				}
				if len(frame) > 2 && frame[0] == 0xFF && frame[1] == 0xD8 {
					m.setRelayFrame(deviceID, frame)
				}
			}
		}
		_ = resp.Body.Close()
	}

	// OBS HTTP-FLV or IP Camera RTSP relay via ffmpeg when installed on PATH
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found for FLV/RTSP relay")
	}
	ffArgs := []string{"-hide_banner", "-loglevel", "error"}
	if isRTSP {
		ffArgs = append(ffArgs, "-rtsp_transport", "tcp")
	}
	ffArgs = append(ffArgs,
		"-i", srcURL,
		"-vf", "scale=640:-1",
		"-r", "12",
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-q:v", "6",
		"-",
	)
	cmd := exec.CommandContext(ctx, "ffmpeg", ffArgs...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	return readJPEGStream(stdout, func(frame []byte) {
		m.setRelayFrame(deviceID, frame)
	})
}

func readJPEGStream(r io.Reader, onFrame func([]byte)) error {
	br := bufio.NewReaderSize(r, 64*1024)
	var buf bytes.Buffer
	inFrame := false
	var prev byte
	for {
		b, err := br.ReadByte()
		if err != nil {
			return err
		}
		if !inFrame {
			if prev == 0xFF && b == 0xD8 {
				buf.Reset()
				buf.WriteByte(0xFF)
				buf.WriteByte(0xD8)
				inFrame = true
			}
			prev = b
			continue
		}
		buf.WriteByte(b)
		if prev == 0xFF && b == 0xD9 {
			onFrame(buf.Bytes())
			inFrame = false
			buf.Reset()
		}
		if buf.Len() > 8<<20 {
			inFrame = false
			buf.Reset()
		}
		prev = b
	}
}
