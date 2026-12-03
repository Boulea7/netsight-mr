package stream

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
)

const (
	// MultipartBoundary is the canonical MJPEG multipart boundary exposed in Content-Type.
	MultipartBoundary = "netsightframe"
)

// ErrNoVideoSource indicates the target device has no real live video feed or capture source.
var ErrNoVideoSource = errors.New("device has no live video source configured")

// SourceConfig describes a real video/snapshot relay source for one device.
type SourceConfig struct {
	StreamURL   string // rtsp://, rtsps://, http:// (MJPEG/FLV), or https://
	SnapshotURL string // optional direct JPEG snapshot URL (e.g. ONVIF GetSnapshotUri / HA camera_proxy)
	BearerToken string // optional Authorization: Bearer header for upstream HA proxy
	Username    string // optional Basic Auth username for ONVIF snapshots
	Password    string // optional Basic Auth password for ONVIF snapshots
}

// Options configures the real live video stream Manager (ZERO procedural fake JPEGs!).
type Options struct {
	Engine        *actions.Engine
	HomeAssistant *adapters.HomeAssistantAdapter
	CaptureInput  string // macOS AVFoundation input, default "Capture screen 0:none"
	FLVURL        string
	FLVDeviceID   string
	RTSPURL       string
	RTSPDeviceID  string
	RelaySources  map[string]SourceConfig
}

type relayCache struct {
	frame []byte
	at    time.Time
	err   string
}

type activeRelay struct {
	cancel context.CancelFunc
	src    SourceConfig
}

// Manager serves real live Mac screen/camera capture, RTSP/ONVIF relays, Home Assistant camera
// streams/snapshots, and WHEP WebRTC SDP exchange — NEVER procedural fake JPEGs.
type Manager struct {
	engine       *actions.Engine
	ha           *adapters.HomeAssistantAdapter
	captureInput string
	httpClient   *http.Client

	mu          sync.RWMutex
	baseCtx     context.Context
	sources     map[string]SourceConfig
	relays      map[string]*activeRelay
	frames      map[string]*relayCache

	captureMu      sync.Mutex
	captureCancel  context.CancelFunc
	captureRunning bool
	captureLastUse time.Time
	captureFrame   []byte
	captureAt      time.Time
}

// NewManager creates a real-only live video Manager.
func NewManager(opts Options) *Manager {
	capInput := strings.TrimSpace(opts.CaptureInput)
	if capInput == "" {
		capInput = "Capture screen 0:none"
	}
	sources := make(map[string]SourceConfig)
	for devID, src := range opts.RelaySources {
		if src.StreamURL != "" {
			if err := config.ValidateStreamURL(src.StreamURL); err == nil {
				sources[devID] = src
			}
		} else if src.SnapshotURL != "" {
			if err := config.ValidateStreamURL(src.SnapshotURL); err == nil {
				sources[devID] = src
			}
		}
	}
	if u := strings.TrimSpace(opts.FLVURL); u != "" {
		if err := config.ValidateStreamURL(u); err == nil {
			dev := opts.FLVDeviceID
			if dev == "" {
				dev = "local-host"
			}
			sources[dev] = SourceConfig{StreamURL: u}
		}
	}
	if u := strings.TrimSpace(opts.RTSPURL); u != "" {
		if err := config.ValidateStreamURL(u); err == nil {
			dev := opts.RTSPDeviceID
			if dev == "" {
				dev = "camera-rtsp"
			}
			sources[dev] = SourceConfig{StreamURL: u}
		}
	}
	return &Manager{
		engine:       opts.Engine,
		ha:           opts.HomeAssistant,
		captureInput: capInput,
		httpClient:   &http.Client{Timeout: 6 * time.Second},
		baseCtx:      context.Background(),
		sources:      sources,
		relays:       make(map[string]*activeRelay),
		frames:       make(map[string]*relayCache),
	}
}

// StartRelay binds the lifecycle context and starts background relays for pre-registered sources.
func (m *Manager) StartRelay(ctx context.Context) {
	m.mu.Lock()
	m.baseCtx = ctx
	ids := make([]string, 0, len(m.sources))
	for devID := range m.sources {
		ids = append(ids, devID)
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.ensureRelayStarted(id)
	}
}

// RegisterSource dynamically binds a real RTSP/ONVIF/HTTP/HA stream source to deviceID.
func (m *Manager) RegisterSource(deviceID string, src SourceConfig) error {
	if strings.TrimSpace(deviceID) == "" {
		return errors.New("device_id is required")
	}
	if src.StreamURL != "" {
		if err := config.ValidateStreamURL(src.StreamURL); err != nil {
			return err
		}
	}
	if src.SnapshotURL != "" {
		if err := config.ValidateStreamURL(src.SnapshotURL); err != nil {
			return err
		}
	}
	m.mu.Lock()
	if prev, ok := m.relays[deviceID]; ok {
		prev.cancel()
		delete(m.relays, deviceID)
	}
	m.sources[deviceID] = src
	m.mu.Unlock()
	return nil
}

// UnregisterSource removes and stops any active relay for deviceID.
func (m *Manager) UnregisterSource(deviceID string) {
	m.mu.Lock()
	if prev, ok := m.relays[deviceID]; ok {
		prev.cancel()
		delete(m.relays, deviceID)
	}
	delete(m.sources, deviceID)
	delete(m.frames, deviceID)
	m.mu.Unlock()
}

// HasRealSource reports whether deviceID has an actual live camera, relay, or host capture source.
func (m *Manager) HasRealSource(deviceID string) bool {
	m.mu.RLock()
	_, hasSrc := m.sources[deviceID]
	m.mu.RUnlock()
	if hasSrc {
		return true
	}
	if m.engine != nil {
		if dev, ok := m.engine.Device(deviceID); ok {
			if dev.ID == "local-host" && runtime.GOOS == "darwin" {
				return true
			}
			if dev.Protocol == "home_assistant" && dev.Kind == "camera" && m.ha != nil {
				return true
			}
			return dev.HasVideo && dev.RTSPURL != ""
		}
	}
	return false
}

// FrameJPEG returns a REAL JPEG frame from a relay, snapshot URI, HA camera proxy,
// or macOS AVFoundation/screencapture — NEVER a procedural fake image!
func (m *Manager) FrameJPEG(ctx context.Context, deviceID string) ([]byte, error) {
	dev, ok := m.engine.Device(deviceID)
	if !ok {
		return nil, fmt.Errorf("unknown device %q", deviceID)
	}

	// 1. Registered upstream RTSP / ONVIF / HTTP-FLV / MJPEG / Snapshot source
	m.mu.RLock()
	src, hasSrc := m.sources[deviceID]
	m.mu.RUnlock()

	if !hasSrc && dev.Protocol == "home_assistant" && dev.Kind == "camera" && m.ha != nil {
		if entityID := m.engine.EntityIDForDevice(deviceID); entityID != "" {
			if stURL, snURL, tok, ok := m.ha.CameraProxyInfo(entityID); ok {
				src = SourceConfig{StreamURL: stURL, SnapshotURL: snURL, BearerToken: tok}
				hasSrc = true
				_ = m.RegisterSource(deviceID, src)
			}
		}
	}

	if hasSrc {
		if src.StreamURL != "" {
			m.ensureRelayStarted(deviceID)
			if frame := m.latestRelayFrame(deviceID); len(frame) > 0 {
				return frame, nil
			}
		}
		if src.SnapshotURL != "" {
			if frame, err := m.fetchDirectSnapshot(ctx, src); err == nil && len(frame) > 0 {
				m.setRelayFrame(deviceID, frame)
				return frame, nil
			}
		}
		// Give a newly-started ffmpeg/MJPEG relay a brief window to deliver its first keyframe
		if src.StreamURL != "" {
			deadline := time.Now().Add(2500 * time.Millisecond)
			for time.Now().Before(deadline) {
				if frame := m.latestRelayFrame(deviceID); len(frame) > 0 {
					return frame, nil
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(100 * time.Millisecond):
				}
			}
		}
		return nil, fmt.Errorf("live video source for %q is currently unreachable", deviceID)
	}

	// 2. Real macOS live display / camera capture for local-host
	if (deviceID == "local-host" || dev.Protocol == "local_host") && runtime.GOOS == "darwin" {
		m.ensureLocalCaptureStarted()
		if frame := m.latestCaptureFrame(); len(frame) > 0 {
			return frame, nil
		}
		// Fallback to real macOS screencapture JPEG if AVFoundation hasn't emitted first frame yet
		if frame, err := m.captureMacScreencaptureOnce(ctx); err == nil && len(frame) > 0 {
			return frame, nil
		}
		return nil, errors.New("macOS live screen capture unavailable (grant Screen Recording permission to terminal/netdeck-bridge)")
	}

	return nil, ErrNoVideoSource
}

// ServeSnapshot serves GET /api/v1/devices/:id/snapshot.jpg with real JPEG bytes or truthful JSON error.
func (m *Manager) ServeSnapshot(w http.ResponseWriter, r *http.Request, deviceID string) {
	jpg, err := m.FrameJPEG(r.Context(), deviceID)
	if err != nil {
		status := http.StatusServiceUnavailable
		errCode := "video_source_unavailable"
		if errors.Is(err, ErrNoVideoSource) || strings.Contains(err.Error(), "unknown device") {
			status = http.StatusNotFound
			errCode = "no_video_source"
		}
		writeStreamErrorJSON(w, status, errCode, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "no-store, no-cache, must-revalidate")
	w.Header().Set("Content-Length", strconv.Itoa(len(jpg)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(jpg)
}

// ServeMJPEG serves GET /stream/:deviceId.mjpeg using ONLY real frames (returns JSON error if unavailable).
func (m *Manager) ServeMJPEG(w http.ResponseWriter, r *http.Request, deviceID string) {
	if !m.engine.HasDevice(deviceID) {
		writeStreamErrorJSON(w, http.StatusNotFound, "device_not_found", "unknown device id: "+deviceID)
		return
	}

	// Fetch first real frame BEFORE committing HTTP 200 multipart headers so failures return clean HTTP 404/503 JSON!
	firstFrame, err := m.FrameJPEG(r.Context(), deviceID)
	if err != nil {
		status := http.StatusServiceUnavailable
		errCode := "video_source_unavailable"
		if errors.Is(err, ErrNoVideoSource) {
			status = http.StatusNotFound
			errCode = "no_video_source"
		}
		writeStreamErrorJSON(w, status, errCode, err.Error())
		return
	}

	fps := 15
	if rawFPS := r.URL.Query().Get("fps"); rawFPS != "" {
		if parsed, err := strconv.Atoi(rawFPS); err == nil {
			if parsed < 1 {
				parsed = 1
			}
			if parsed > 30 {
				parsed = 30
			}
			fps = parsed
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
	writeFrame := func(jpg []byte) bool {
		header := fmt.Sprintf("--%s\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", MultipartBoundary, len(jpg))
		if _, err := io.WriteString(w, header); err != nil {
			return false
		}
		if _, err := w.Write(jpg); err != nil {
			return false
		}
		if _, err := io.WriteString(w, "\r\n"); err != nil {
			return false
		}
		if flusher != nil {
			flusher.Flush()
		}
		return true
	}

	if !writeFrame(firstFrame) {
		return
	}
	sent := 1
	if maxFrames > 0 && sent >= maxFrames {
		_, _ = io.WriteString(w, fmt.Sprintf("--%s--\r\n", MultipartBoundary))
		if flusher != nil {
			flusher.Flush()
		}
		return
	}

	ticker := time.NewTicker(time.Second / time.Duration(fps))
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-ticker.C:
		}
		jpg, err := m.FrameJPEG(r.Context(), deviceID)
		if err != nil {
			return
		}
		if !writeFrame(jpg) {
			return
		}
		sent++
		if maxFrames > 0 && sent >= maxFrames {
			_, _ = io.WriteString(w, fmt.Sprintf("--%s--\r\n", MultipartBoundary))
			if flusher != nil {
				flusher.Flush()
			}
			return
		}
	}
}

// ServeWHEP handles POST /api/v1/devices/:id/whep (application/sdp WebRTC offer -> answer via HA camera/webrtc_offer).
func (m *Manager) ServeWHEP(w http.ResponseWriter, r *http.Request, deviceID string) {
	if r.Method != http.MethodPost {
		writeStreamErrorJSON(w, http.StatusMethodNotAllowed, "method_not_allowed", "expected POST with SDP offer")
		return
	}
	offerBytes, err := io.ReadAll(io.LimitReader(r.Body, 256<<10))
	if err != nil || len(bytes.TrimSpace(offerBytes)) == 0 {
		writeStreamErrorJSON(w, http.StatusBadRequest, "invalid_sdp", "non-empty WebRTC SDP offer required")
		return
	}

	if m.ha != nil && m.engine != nil {
		if entityID := m.engine.EntityIDForDevice(deviceID); strings.HasPrefix(entityID, "camera.") {
			answer, werr := m.ha.CameraWebRTCOffer(r.Context(), entityID, string(offerBytes))
			if werr != nil {
				writeStreamErrorJSON(w, http.StatusBadGateway, "webrtc_offer_failed", werr.Error())
				return
			}
			w.Header().Set("Content-Type", "application/sdp")
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, answer)
			return
		}
	}
	writeStreamErrorJSON(w, http.StatusNotImplemented, "webrtc_unavailable", "device has no WebRTC/WHEP signaling backend; use rtsp_url or stream_url")
}

func (m *Manager) ensureRelayStarted(deviceID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, running := m.relays[deviceID]; running {
		return
	}
	src, ok := m.sources[deviceID]
	if !ok || src.StreamURL == "" {
		return
	}
	ctx, cancel := context.WithCancel(m.baseCtx)
	m.relays[deviceID] = &activeRelay{cancel: cancel, src: src}
	go m.relayLoop(ctx, deviceID, src)
}

func (m *Manager) ensureLocalCaptureStarted() {
	m.captureMu.Lock()
	m.captureLastUse = time.Now()
	if m.captureRunning {
		m.captureMu.Unlock()
		return
	}
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		m.captureMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(m.baseCtx)
	m.captureCancel = cancel
	m.captureRunning = true
	m.captureMu.Unlock()

	go m.runAVFoundationCapture(ctx)
}

func (m *Manager) runAVFoundationCapture(ctx context.Context) {
	defer func() {
		m.captureMu.Lock()
		m.captureRunning = false
		m.captureCancel = nil
		m.captureMu.Unlock()
	}()

	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Auto-stop capture after 12s of zero client requests so idle bridge consumes 0% CPU
	go func() {
		t := time.NewTicker(3 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-cmdCtx.Done():
				return
			case <-t.C:
				m.captureMu.Lock()
				idle := time.Since(m.captureLastUse) > 12*time.Second
				m.captureMu.Unlock()
				if idle {
					cancel()
					return
				}
			}
		}
	}()

	cmd := exec.CommandContext(cmdCtx, "ffmpeg",
		"-hide_banner", "-loglevel", "error",
		"-f", "avfoundation",
		"-framerate", "15",
		"-capture_cursor", "1",
		"-i", m.captureInput,
		"-vf", "scale=1280:-1",
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-q:v", "6",
		"-",
	)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()

	_ = readJPEGStream(stdout, func(frame []byte) {
		cp := make([]byte, len(frame))
		copy(cp, frame)
		m.captureMu.Lock()
		m.captureFrame = cp
		m.captureAt = time.Now()
		m.captureMu.Unlock()
	})
}

func (m *Manager) latestCaptureFrame() []byte {
	m.captureMu.Lock()
	defer m.captureMu.Unlock()
	m.captureLastUse = time.Now()
	if len(m.captureFrame) == 0 || time.Since(m.captureAt) > 5*time.Second {
		return nil
	}
	cp := make([]byte, len(m.captureFrame))
	copy(cp, m.captureFrame)
	return cp
}

func (m *Manager) captureMacScreencaptureOnce(ctx context.Context) ([]byte, error) {
	m.captureMu.Lock()
	if time.Since(m.captureAt) < 250*time.Millisecond && len(m.captureFrame) > 0 {
		cp := make([]byte, len(m.captureFrame))
		copy(cp, m.captureFrame)
		m.captureMu.Unlock()
		return cp, nil
	}
	m.captureMu.Unlock()

	tmpFile, err := os.CreateTemp("", "netsight-screen-*.jpg")
	if err != nil {
		return nil, err
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer func() { _ = os.Remove(tmpPath) }()

	cmdCtx, cancel := context.WithTimeout(ctx, 2500*time.Millisecond)
	defer cancel()
	if err := exec.CommandContext(cmdCtx, "screencapture", "-x", "-t", "jpg", tmpPath).Run(); err != nil {
		return nil, err
	}
	data, err := os.ReadFile(tmpPath)
	if err != nil || len(data) < 4 {
		return nil, fmt.Errorf("empty screencapture output")
	}
	m.captureMu.Lock()
	m.captureFrame = data
	m.captureAt = time.Now()
	m.captureMu.Unlock()
	return data, nil
}

func (m *Manager) fetchDirectSnapshot(ctx context.Context, src SourceConfig) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.SnapshotURL, nil)
	if err != nil {
		return nil, err
	}
	if src.BearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+src.BearerToken)
	} else if src.Username != "" {
		req.SetBasicAuth(src.Username, src.Password)
	}
	resp, err := m.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("snapshot HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil || len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errors.New("upstream snapshot did not return valid JPEG bytes")
	}
	return data, nil
}

func (m *Manager) latestRelayFrame(deviceID string) []byte {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rc, ok := m.frames[deviceID]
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
	m.mu.Lock()
	rc, ok := m.frames[deviceID]
	if !ok {
		rc = &relayCache{}
		m.frames[deviceID] = rc
	}
	rc.frame = cp
	rc.at = time.Now()
	rc.err = ""
	m.mu.Unlock()
}

func (m *Manager) relayLoop(ctx context.Context, deviceID string, src SourceConfig) {
	for {
		if ctx.Err() != nil {
			return
		}
		err := m.consumeUpstream(ctx, deviceID, src)
		if err != nil {
			m.mu.Lock()
			rc, ok := m.frames[deviceID]
			if !ok {
				rc = &relayCache{}
				m.frames[deviceID] = rc
			}
			rc.err = err.Error()
			m.mu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
}

func (m *Manager) consumeUpstream(ctx context.Context, deviceID string, src SourceConfig) error {
	if err := config.ValidateStreamURL(src.StreamURL); err != nil {
		return err
	}
	lower := strings.ToLower(src.StreamURL)
	isRTSP := strings.HasPrefix(lower, "rtsp://") || strings.HasPrefix(lower, "rtsps://")

	if !isRTSP {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.StreamURL, nil)
		if err != nil {
			return err
		}
		if src.BearerToken != "" {
			req.Header.Set("Authorization", "Bearer "+src.BearerToken)
		} else if src.Username != "" {
			req.SetBasicAuth(src.Username, src.Password)
		}
		resp, err := (&http.Client{}).Do(req)
		if err != nil {
			return err
		}
		ct := resp.Header.Get("Content-Type")
		mediaType, params, _ := mime.ParseMediaType(ct)

		// Direct upstream MJPEG multipart passthrough (zero transcoding overhead!)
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

	// Low-latency RTSP/ONVIF or OBS HTTP-FLV relay via ffmpeg
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return fmt.Errorf("ffmpeg not found on PATH for RTSP/FLV relay")
	}
	ffArgs := []string{"-hide_banner", "-loglevel", "error", "-fflags", "nobuffer", "-flags", "low_delay"}
	if isRTSP {
		ffArgs = append(ffArgs, "-rtsp_transport", "tcp")
	}
	ffArgs = append(ffArgs,
		"-i", src.StreamURL,
		"-vf", "scale=960:-1",
		"-r", "15",
		"-f", "image2pipe",
		"-vcodec", "mjpeg",
		"-q:v", "5",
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

func writeStreamErrorJSON(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"ok":      false,
		"error":   code,
		"message": msg,
	})
}
