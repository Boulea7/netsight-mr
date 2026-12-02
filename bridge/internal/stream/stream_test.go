package stream

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

func TestProceduralJPEGFramesAllDevicesAndStateMutation(t *testing.T) {
	cfg := config.DefaultDemoConfig()
	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "123456"})
	sess, _ := pairMgr.Claim("123456", "test", "cli")
	engine := actions.NewEngine(actions.Options{Config: cfg, Pairing: pairMgr, DemoMode: true})
	collector := telemetry.NewCollector(engine, true, nil)
	mgr := NewManager(Options{Engine: engine, Collector: collector, DemoMode: true})

	for _, dev := range engine.Devices() {
		jpg, err := mgr.FrameJPEG(context.Background(), dev.ID)
		if err != nil {
			t.Fatalf("FrameJPEG(%s) failed: %v", dev.ID, err)
		}
		if len(jpg) < 1000 || jpg[0] != 0xFF || jpg[1] != 0xD8 {
			t.Fatalf("device %s produced invalid JPEG header/size (%d bytes)", dev.ID, len(jpg))
		}
		ic, err := jpeg.DecodeConfig(bytes.NewReader(jpg))
		if err != nil {
			t.Fatalf("jpeg.DecodeConfig(%s) failed: %v", dev.ID, err)
		}
		if ic.Width != frameWidth || ic.Height != frameHeight {
			t.Fatalf("device %s expected %dx%d, got %dx%d", dev.ID, frameWidth, frameHeight, ic.Width, ic.Height)
		}
	}

	// Mutate workstation-mac state via trigger-dim and confirm a valid updated frame renders cleanly
	if _, err := engine.Execute(context.Background(), sess.ID, actions.ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "trigger-dim",
	}); err != nil {
		t.Fatalf("trigger-dim failed: %v", err)
	}
	dimFrame, err := mgr.FrameJPEG(context.Background(), "workstation-mac")
	if err != nil {
		t.Fatalf("FrameJPEG after dim failed: %v", err)
	}
	if _, err := jpeg.Decode(bytes.NewReader(dimFrame)); err != nil {
		t.Fatalf("dimmed JPEG failed full decode: %v", err)
	}
}

func TestServeMJPEGMultipartBoundaries(t *testing.T) {
	cfg := config.DefaultDemoConfig()
	engine := actions.NewEngine(actions.Options{Config: cfg, DemoMode: true})
	collector := telemetry.NewCollector(engine, true, nil)
	mgr := NewManager(Options{Engine: engine, Collector: collector, DemoMode: true})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/stream/console-deck.mjpeg?fps=30&max_frames=3", nil)
	mgr.ServeMJPEG(rec, req, "console-deck")

	resp := rec.Result()
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	mediaType, params, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil {
		t.Fatalf("parse Content-Type failed: %v", err)
	}
	if mediaType != "multipart/x-mixed-replace" || params["boundary"] != MultipartBoundary {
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
		if part.Header.Get("Content-Type") != "image/jpeg" {
			t.Fatalf("part %d unexpected Content-Type %q", count, part.Header.Get("Content-Type"))
		}
		data, err := io.ReadAll(part)
		_ = part.Close()
		if err != nil {
			t.Fatalf("read part %d failed: %v", count, err)
		}
		if _, err := jpeg.Decode(bytes.NewReader(data)); err != nil {
			t.Fatalf("part %d failed JPEG decode: %v", count, err)
		}
		count++
	}
	if count != 3 {
		t.Fatalf("expected exactly 3 multipart JPEG frames, got %d", count)
	}
}

func TestUpstreamMJPEGRelayPassthrough(t *testing.T) {
	// Create a distinct 64x48 test JPEG from mock upstream relay
	srcImg := image.NewRGBA(image.Rect(0, 0, 64, 48))
	fillRect(srcImg, 0, 0, 64, 48, color.RGBA{12, 180, 220, 255})
	var sampleBuf bytes.Buffer
	if err := jpeg.Encode(&sampleBuf, srcImg, &jpeg.Options{Quality: 85}); err != nil {
		t.Fatalf("encode sample jpeg: %v", err)
	}
	sampleJPEG := sampleBuf.Bytes()

	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=upframe")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)
		for i := 0; i < 5; i++ {
			_, _ = fmt.Fprintf(w, "--upframe\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(sampleJPEG))
			_, _ = w.Write(sampleJPEG)
			_, _ = io.WriteString(w, "\r\n")
			if flusher != nil {
				flusher.Flush()
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(30 * time.Millisecond):
			}
		}
	}))
	defer upstream.Close()

	cfg := config.DefaultDemoConfig()
	engine := actions.NewEngine(actions.Options{Config: cfg, DemoMode: true})
	collector := telemetry.NewCollector(engine, true, nil)
	mgr := NewManager(Options{
		Engine:      engine,
		Collector:   collector,
		DemoMode:    true,
		FLVURL:      upstream.URL,
		FLVDeviceID: "workstation-mac",
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	mgr.StartRelay(ctx)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		jpg, err := mgr.FrameJPEG(ctx, "workstation-mac")
		if err == nil {
			ic, derr := jpeg.DecodeConfig(bytes.NewReader(jpg))
			if derr == nil && ic.Width == 64 && ic.Height == 48 {
				return
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for upstream MJPEG relay frame (64x48)")
}
