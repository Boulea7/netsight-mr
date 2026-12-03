package stream

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
)

func makeTestJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{12, 180, 220, 255})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode test jpeg: %v", err)
	}
	return buf.Bytes()
}

func TestNonVideoDeviceReturnsHonestErrorNotProceduralFakeJPEG(t *testing.T) {
	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 1.0},
		Devices: []config.DeviceConfig{
			{
				ID:       "smart-plug-1",
				Name:     "Desk Plug",
				Kind:     "smart_node",
				Protocol: "matter",
			},
		},
	}
	cfg.ApplyDefaults()
	engine := actions.NewEngine(actions.Options{Config: cfg})
	mgr := NewManager(Options{Engine: engine})

	// Snapshot MUST return 404 JSON, NEVER a procedural fake JPEG!
	snapRec := httptest.NewRecorder()
	snapReq := httptest.NewRequest(http.MethodGet, "/api/v1/devices/smart-plug-1/snapshot.jpg", nil)
	mgr.ServeSnapshot(snapRec, snapReq, "smart-plug-1")
	if snapRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for device with no video source, got %d", snapRec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(snapRec.Body.Bytes(), &body); err != nil || body["error"] != "no_video_source" {
		t.Fatalf("expected JSON no_video_source error, got %q", snapRec.Body.String())
	}

	// MJPEG MUST also return 404 JSON
	mjpegRec := httptest.NewRecorder()
	mjpegReq := httptest.NewRequest(http.MethodGet, "/stream/smart-plug-1.mjpeg", nil)
	mgr.ServeMJPEG(mjpegRec, mjpegReq, "smart-plug-1")
	if mjpegRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on MJPEG for non-video device, got %d", mjpegRec.Code)
	}
}

func TestRealUpstreamMJPEGRelayAndSnapshotPassthrough(t *testing.T) {
	sampleJPEG := makeTestJPEG(t, 64, 48)
	var gotAuth atomic.Value
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth.Store(r.Header.Get("Authorization"))
		if r.URL.Path == "/snapshot" {
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(sampleJPEG)
			return
		}
		w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=upframe")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for i := 0; i < 8; i++ {
			_, _ = fmt.Fprintf(w, "--upframe\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(sampleJPEG))
			_, _ = w.Write(sampleJPEG)
			_, _ = io.WriteString(w, "\r\n")
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}))
	defer upstream.Close()

	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 1.0},
		Devices: []config.DeviceConfig{
			{ID: "cam-1", Name: "Entry Cam", Kind: "camera", Protocol: "onvif"},
		},
	}
	cfg.ApplyDefaults()
	engine := actions.NewEngine(actions.Options{Config: cfg})
	mgr := NewManager(Options{Engine: engine})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr.StartRelay(ctx)

	if err := mgr.RegisterSource("cam-1", SourceConfig{
		StreamURL:   upstream.URL + "/stream",
		SnapshotURL: upstream.URL + "/snapshot",
		BearerToken: "ha-test-bearer",
	}); err != nil {
		t.Fatalf("RegisterSource failed: %v", err)
	}

	// Verify real MJPEG streaming over ServeMJPEG
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stream/cam-1.mjpeg?fps=30&max_frames=3", nil)
	mgr.ServeMJPEG(rec, req, "cam-1")

	resp := rec.Result()
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK from real MJPEG relay, got %d (%s)", resp.StatusCode, rec.Body.String())
	}
	mediaType, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/x-mixed-replace" || params["boundary"] != MultipartBoundary {
		t.Fatalf("unexpected MJPEG Content-Type: %q", resp.Header.Get("Content-Type"))
	}
	mr := multipart.NewReader(resp.Body, params["boundary"])
	count := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("NextPart[%d] error: %v", count, err)
		}
		data, _ := io.ReadAll(part)
		_ = part.Close()
		ic, err := jpeg.DecodeConfig(bytes.NewReader(data))
		if err != nil || ic.Width != 64 || ic.Height != 48 {
			t.Fatalf("frame %d decode mismatch: %+v err=%v", count, ic, err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("expected 3 real relayed MJPEG frames, got %d", count)
	}
	if got, _ := gotAuth.Load().(string); got != "Bearer ha-test-bearer" {
		t.Fatalf("expected Bearer auth forwarded to upstream proxy, got %q", got)
	}
}
