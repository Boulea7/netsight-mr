package server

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
	"strings"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

type stubServerAdapter struct {
	name      string
	protocols []string
}

func (a stubServerAdapter) Name() string        { return a.name }
func (a stubServerAdapter) Protocols() []string { return a.protocols }
func (a stubServerAdapter) Status() adapters.AdapterStatus {
	return adapters.AdapterStatus{Name: a.name, Configured: true, Connected: true}
}
func (a stubServerAdapter) Execute(_ context.Context, target adapters.DeviceTarget, action string, _ map[string]any) (*adapters.ActionResult, error) {
	return &adapters.ActionResult{
		Output: "ok:" + target.ID + ":" + action,
		State:  map[string]any{"last_verb": action},
	}, nil
}

type testHarness struct {
	ts      *httptest.Server
	srv     *Server
	pairMgr *pairing.Manager
	engine  *actions.Engine
	stream  *stream.Manager
	store   *store.Store
	cancel  context.CancelFunc
}

func newTestHarness(t *testing.T) *testHarness {
	t.Helper()
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 1.0},
		Devices: []config.DeviceConfig{
			{
				ID:       "local-host",
				Name:     "Test Workstation",
				Kind:     "workstation",
				Protocol: "local_host",
				Actions: []config.ActionConfig{
					{ID: "inspect", Label: "Inspect", Tier: 1, RAMCost: 2, CooldownSec: 2, Handler: "local_host", Args: []string{"telemetry"}},
					{ID: "mute", Label: "Mute", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "local_host", Args: []string{"mute_toggle"}},
					{ID: "lock-screen", Label: "Lock Screen", Tier: 3, RAMCost: 6, CooldownSec: 15, RequiresConfirm: true, Handler: "local_host", Args: []string{"lock_screen"}},
				},
			},
			{
				ID:       "plug-1",
				Name:     "Desk Plug",
				Kind:     "smart_node",
				Protocol: "matter",
				Actions: []config.ActionConfig{
					{ID: "toggle", Label: "Toggle", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "matter", Args: []string{"toggle"}},
				},
			},
		},
	}
	cfg.ApplyDefaults()

	pairMgr, err := pairing.NewManager(pairing.Options{FixedCode: "482910", Store: st})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	reg := adapters.NewRegistry()
	reg.Register(stubServerAdapter{name: "local_host", protocols: []string{"local_host"}})
	reg.Register(stubServerAdapter{name: "matter", protocols: []string{"matter"}})

	engine := actions.NewEngine(actions.Options{
		Config:   cfg,
		Pairing:  pairMgr,
		Store:    st,
		Registry: reg,
	})
	collector := telemetry.NewCollector(engine, nil)
	hub := telemetry.NewHub(collector, engine, 80*time.Millisecond)
	streamMgr := stream.NewManager(stream.Options{Engine: engine})
	scanner := discovery.NewScanner(st)

	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)
	streamMgr.StartRelay(ctx)

	srv := New(Dependencies{
		Config:    cfg,
		Store:     st,
		Pairing:   pairMgr,
		Scanner:   scanner,
		Registry:  reg,
		Engine:    engine,
		Collector: collector,
		Hub:       hub,
		Stream:    streamMgr,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		cancel()
		ts.Close()
	})
	return &testHarness{
		ts:      ts,
		srv:     srv,
		pairMgr: pairMgr,
		engine:  engine,
		stream:  streamMgr,
		store:   st,
		cancel:  cancel,
	}
}

func TestHealthLiveOnlyLoopbackAutoPairAndCORS(t *testing.T) {
	h := newTestHarness(t)

	// 1. GET /api/v1/health must report live mode, the aligned ServiceVersion (0.3.2, T19), auto_pair_available=true on loopback, NEVER demo_pair_code!
	resp, err := http.Get(h.ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health failed: %v", err)
	}
	defer resp.Body.Close()
	var health map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health["mode"] != "live" || health["version"] != ServiceVersion || health["auto_pair_available"] != true {
		t.Fatalf("unexpected health response: %+v", health)
	}
	if _, leaked := health["demo_pair_code"]; leaked {
		t.Fatalf("SECURITY VIOLATION: health exposed demo_pair_code")
	}

	// 2. POST /api/v1/pair/auto succeeds over loopback 127.0.0.1.
	// T01 contract: omitting host_only now defaults to the fail-closed host:read panel scope.
	autoResp := postJSON(t, h.ts.URL+"/api/v1/pair/auto", "", map[string]any{
		"client_name": "PICO Space Pro",
		"platform":    "pico-os-6",
	})
	if autoResp.StatusCode != http.StatusOK {
		t.Fatalf("loopback auto-pair: want 200, got %d", autoResp.StatusCode)
	}
	var autoClaimed struct {
		Token      string   `json:"token"`
		AutoPaired bool     `json:"auto_paired"`
		Scopes     []string `json:"scopes"`
	}
	_ = json.NewDecoder(autoResp.Body).Decode(&autoClaimed)
	_ = autoResp.Body.Close()
	if autoClaimed.Token == "" || !autoClaimed.AutoPaired || len(autoClaimed.Scopes) != 1 ||
		autoClaimed.Scopes[0] != pairing.HostReadScope {
		t.Fatalf("auto-pair without host_only must default to host:read only, got %+v", autoClaimed)
	}

	// Explicit host_only:false still grants the legacy full scope set for the old shell.
	fullAutoResp := postJSON(t, h.ts.URL+"/api/v1/pair/auto", "", map[string]any{
		"client_name": "Legacy Shell",
		"platform":    "webspatial",
		"host_only":   false,
	})
	var fullAuto struct {
		Scopes []string `json:"scopes"`
	}
	if fullAutoResp.StatusCode != http.StatusOK || json.NewDecoder(fullAutoResp.Body).Decode(&fullAuto) != nil {
		t.Fatalf("explicit host_only:false auto-pair failed: %d", fullAutoResp.StatusCode)
	}
	_ = fullAutoResp.Body.Close()
	if len(fullAuto.Scopes) != 4 {
		t.Fatalf("explicit host_only:false must keep the four legacy scopes, got %+v", fullAuto.Scopes)
	}

	// Malformed auto-pair JSON must be rejected with 400 instead of issuing a default session.
	badAuto, err := http.Post(h.ts.URL+"/api/v1/pair/auto", "application/json", strings.NewReader(`{"client_name":"broken",`))
	if err != nil {
		t.Fatalf("malformed auto-pair POST failed: %v", err)
	}
	_ = badAuto.Body.Close()
	if badAuto.StatusCode != http.StatusBadRequest {
		t.Fatalf("malformed auto-pair JSON: want 400, got %d", badAuto.StatusCode)
	}

	// 3. POST /api/v1/pair/auto MUST reject non-loopback RemoteAddr with 403 loopback_required!
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pair/auto", strings.NewReader(`{"client_name":"lan"}`))
	req.RemoteAddr = "198.51.100.88:51234"
	h.srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-loopback auto-pair MUST return 403, got %d (%s)", rec.Code, rec.Body.String())
	}

	// 4. CORS allows GET, POST, DELETE, OPTIONS
	optReq, _ := http.NewRequest(http.MethodOptions, h.ts.URL+"/api/v1/anchors", nil)
	optResp, err := http.DefaultClient.Do(optReq)
	if err != nil {
		t.Fatalf("OPTIONS failed: %v", err)
	}
	_ = optResp.Body.Close()
	if optResp.StatusCode != http.StatusNoContent || !strings.Contains(optResp.Header.Get("Access-Control-Allow-Methods"), "DELETE") {
		t.Fatalf("unexpected CORS headers: status=%d allow=%q", optResp.StatusCode, optResp.Header.Get("Access-Control-Allow-Methods"))
	}
}

func TestSecurityBoundaryTier3ConfirmAnchorsAndHubs(t *testing.T) {
	h := newTestHarness(t)

	// Unauthenticated protected routes must return 401
	for _, path := range []string{
		"/api/v1/devices",
		"/api/v1/discovery/scan",
		"/api/v1/hubs",
		"/api/v1/anchors",
		"/stream/local-host.mjpeg",
		"/ws/telemetry",
	} {
		resp, err := http.Get(h.ts.URL + path)
		if err != nil {
			t.Fatalf("GET %s failed: %v", path, err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("GET %s without token: want 401, got %d", path, resp.StatusCode)
		}
	}

	// Pair via 6-digit code
	pairResp := postJSON(t, h.ts.URL+"/api/v1/pair/claim", "", map[string]any{
		"code":        "482910",
		"client_name": "NetSight WebSpatial",
		"platform":    "webspatial",
	})
	var claimed struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(pairResp.Body).Decode(&claimed)
	_ = pairResp.Body.Close()

	// Stage 3 Spatial Anchors CRUD
	ancResp := postJSON(t, h.ts.URL+"/api/v1/anchors", claimed.Token, map[string]any{
		"device_id":         "plug-1",
		"world_anchor_uuid": "uuid-plug-anchor",
		"label":             "Desk Plug",
		"kind":              "smart_node",
		"world_x":           1.2,
		"world_y":           0.8,
		"world_z":           -1.5,
	})
	if ancResp.StatusCode != http.StatusOK {
		t.Fatalf("POST anchor failed: HTTP %d", ancResp.StatusCode)
	}
	_ = ancResp.Body.Close()

	// GET /api/v1/devices includes the attached anchor and truthful onboarding_status
	devReq, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/v1/devices", nil)
	devReq.Header.Set("Authorization", "Bearer "+claimed.Token)
	devResp, err := http.DefaultClient.Do(devReq)
	if err != nil {
		t.Fatalf("GET devices failed: %v", err)
	}
	var devBody struct {
		Mode    string               `json:"mode"`
		Devices []actions.DeviceNode `json:"devices"`
	}
	_ = json.NewDecoder(devResp.Body).Decode(&devBody)
	_ = devResp.Body.Close()
	if devBody.Mode != "live" || len(devBody.Devices) != 2 {
		t.Fatalf("unexpected devices response: mode=%q len=%d", devBody.Mode, len(devBody.Devices))
	}
	foundAnchored := false
	for _, d := range devBody.Devices {
		if d.ID == "plug-1" && d.Anchor != nil && d.Anchor.WorldAnchorUUID == "uuid-plug-anchor" {
			foundAnchored = true
		}
	}
	if !foundAnchored {
		t.Fatalf("expected persisted anchor attached to plug-1 in /api/v1/devices")
	}

	// Tier-3 action returns 428 confirmation_required (hold_ms=1500), then succeeds with confirm_token
	t3No := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id": "local-host",
		"action_id": "lock-screen",
	})
	if t3No.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("tier-3 without confirm: want 428, got %d", t3No.StatusCode)
	}
	var challenge struct {
		ConfirmToken string `json:"confirm_token"`
		HoldMS       int    `json:"hold_ms"`
	}
	_ = json.NewDecoder(t3No.Body).Decode(&challenge)
	_ = t3No.Body.Close()
	if challenge.ConfirmToken == "" || challenge.HoldMS != 1500 {
		t.Fatalf("unexpected 428 challenge: %+v", challenge)
	}

	t3OK := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id":     "local-host",
		"action_id":     "lock-screen",
		"confirm_token": challenge.ConfirmToken,
	})
	if t3OK.StatusCode != http.StatusOK {
		t.Fatalf("tier-3 with confirm: want 200, got %d", t3OK.StatusCode)
	}
	_ = t3OK.Body.Close()

	// Stage 2 ONVIF camera hub registration + verify GET /api/v1/hubs NEVER leaks password!
	onvifResp := postJSON(t, h.ts.URL+"/api/v1/hubs/onvif", claimed.Token, map[string]any{
		"id":       "cam-entry",
		"name":     "Entry Cam",
		"host":     "198.51.100.55",
		"username": "admin",
		"password": "super-secret-cam-password",
		"rtsp_url": "rtsp://198.51.100.55:554/stream1",
	})
	if onvifResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/v1/hubs/onvif failed: HTTP %d", onvifResp.StatusCode)
	}
	_ = onvifResp.Body.Close()

	hubsReq, _ := http.NewRequest(http.MethodGet, h.ts.URL+"/api/v1/hubs", nil)
	hubsReq.Header.Set("Authorization", "Bearer "+claimed.Token)
	hubsResp, err := http.DefaultClient.Do(hubsReq)
	if err != nil {
		t.Fatalf("GET /api/v1/hubs failed: %v", err)
	}
	hubsRaw, _ := io.ReadAll(hubsResp.Body)
	_ = hubsResp.Body.Close()
	if strings.Contains(string(hubsRaw), "super-secret-cam-password") {
		t.Fatalf("SECURITY VIOLATION: GET /api/v1/hubs leaked raw camera password!")
	}
}

func TestWebSocketTelemetryAndRealMJPEGEndToEnd(t *testing.T) {
	h := newTestHarness(t)

	// Pair via loopback auto-pair. This legacy multi-protocol E2E exercises WS,
	// actions and MJPEG, so it explicitly opts into the full legacy scope set.
	pairResp := postJSON(t, h.ts.URL+"/api/v1/pair/auto", "", map[string]any{
		"client_name": "test",
		"host_only":   false,
	})
	var claimed struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(pairResp.Body).Decode(&claimed)
	_ = pairResp.Body.Close()

	// Connect WebSocket with a short-lived one-time ticket (long-lived ?token= is rejected).
	wsTicket := mintTicket(t, h, claimed.Token)
	wsURL := "ws" + strings.TrimPrefix(h.ts.URL, "http") + "/ws/telemetry?ticket=" + wsTicket
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, err := DialWS(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("DialWS failed: %v", err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(4 * time.Second))

	_, rawInit, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage initial telemetry failed: %v", err)
	}
	var env telemetry.Envelope
	if err := json.Unmarshal(rawInit, &env); err != nil || env.Type != "telemetry" {
		t.Fatalf("expected initial telemetry envelope, got %+v err=%v", env, err)
	}

	_ = ws.WriteJSON(map[string]string{"type": "ping"})
	actResp := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id": "local-host",
		"action_id": "mute",
	})
	if actResp.StatusCode != http.StatusOK {
		t.Fatalf("mute action failed: HTTP %d", actResp.StatusCode)
	}
	_ = actResp.Body.Close()

	sawPong, sawAction := false, false
	for i := 0; i < 15 && (!sawPong || !sawAction); i++ {
		_, msgBytes, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("WS ReadMessage failed: %v", err)
		}
		var e telemetry.Envelope
		_ = json.Unmarshal(msgBytes, &e)
		if e.Type == "pong" {
			sawPong = true
		}
		if e.Type == "action_event" {
			sawAction = true
		}
	}
	if !sawPong || !sawAction {
		t.Fatalf("expected pong=%v and action_event=%v", sawPong, sawAction)
	}

	// Device without video source returns honest 404 JSON (ZERO procedural fake JPEGs)
	snapshotTicket := mintTicket(t, h, claimed.Token)
	noVidResp, err := http.Get(h.ts.URL + "/api/v1/devices/plug-1/snapshot.jpg?ticket=" + snapshotTicket)
	if err != nil {
		t.Fatalf("GET non-video snapshot failed: %v", err)
	}
	_ = noVidResp.Body.Close()
	if noVidResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for non-video device snapshot, got %d", noVidResp.StatusCode)
	}

	// Register real upstream MJPEG relay and stream 2 frames end-to-end
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	img.SetRGBA(0, 0, color.RGBA{0, 200, 255, 255})
	var jbuf bytes.Buffer
	_ = jpeg.Encode(&jbuf, img, &jpeg.Options{Quality: 80})
	sampleJPEG := jbuf.Bytes()

	upSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "multipart/x-mixed-replace; boundary=camframe")
		w.WriteHeader(http.StatusOK)
		fl, _ := w.(http.Flusher)
		for i := 0; i < 6; i++ {
			_, _ = fmt.Fprintf(w, "--camframe\r\nContent-Type: image/jpeg\r\nContent-Length: %d\r\n\r\n", len(sampleJPEG))
			_, _ = w.Write(sampleJPEG)
			_, _ = io.WriteString(w, "\r\n")
			if fl != nil {
				fl.Flush()
			}
			time.Sleep(15 * time.Millisecond)
		}
	}))
	defer upSrv.Close()

	_ = h.stream.RegisterSource("plug-1", stream.SourceConfig{StreamURL: upSrv.URL})
	mjpegTicket := mintTicket(t, h, claimed.Token)
	mjpegResp, err := http.Get(h.ts.URL + "/stream/plug-1.mjpeg?ticket=" + mjpegTicket + "&fps=30&max_frames=2")
	if err != nil {
		t.Fatalf("GET MJPEG failed: %v", err)
	}
	defer mjpegResp.Body.Close()
	mt, params, err := mime.ParseMediaType(mjpegResp.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/x-mixed-replace" || params["boundary"] != stream.MultipartBoundary {
		t.Fatalf("unexpected MJPEG Content-Type: %q", mjpegResp.Header.Get("Content-Type"))
	}
	mr := multipart.NewReader(mjpegResp.Body, params["boundary"])
	frames := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("NextPart failed: %v", err)
		}
		fb, _ := io.ReadAll(part)
		_ = part.Close()
		if _, err := jpeg.Decode(bytes.NewReader(fb)); err != nil {
			t.Fatalf("frame %d JPEG decode failed: %v", frames, err)
		}
		frames++
	}
	if frames != 2 {
		t.Fatalf("expected 2 real MJPEG frames, got %d", frames)
	}
}

func postJSON(t *testing.T, url, bearer string, body any) *http.Response {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal body: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	return resp
}

// mintTicket asks the bridge for a short-lived one-time media/WS ticket.
func mintTicket(t *testing.T, h *testHarness, bearer string) string {
	t.Helper()
	resp := postJSON(t, h.ts.URL+"/api/v1/pair/ticket", bearer, map[string]any{})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		raw, _ := io.ReadAll(resp.Body)
		t.Fatalf("mint ticket: want 200, got %d (%s)", resp.StatusCode, string(raw))
	}
	var ticket struct {
		Ticket     string `json:"ticket"`
		TTLSeconds int    `json:"ttl_seconds"`
		ExpiresAt  string `json:"expires_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ticket); err != nil {
		t.Fatalf("decode ticket: %v", err)
	}
	if ticket.Ticket == "" || ticket.TTLSeconds <= 0 {
		t.Fatalf("invalid ticket response: %+v", ticket)
	}
	return ticket.Ticket
}

func TestPairedHostPanelScopeAndResponse(t *testing.T) {
	h := newTestHarness(t)
	for _, method := range []string{"claim", "auto"} {
		t.Run(method, func(t *testing.T) {
			code, _ := h.pairMgr.CurrentCode()
			paired := postJSON(t, h.ts.URL+"/api/v1/pair/"+method, "", map[string]any{"host_only": true, "code": code})
			defer paired.Body.Close()
			var claim struct {
				Token  string
				Scopes []string
			}
			if paired.StatusCode != 200 || json.NewDecoder(paired.Body).Decode(&claim) != nil ||
				len(claim.Scopes) != 1 || claim.Scopes[0] != pairing.HostReadScope {
				t.Fatal("host panel requires a host-only session")
			}

			request := func(path string, expect int) *http.Response {
				req, err := http.NewRequest("GET", h.ts.URL+path, nil)
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set("Authorization", "Bearer "+claim.Token)
				resp, err := http.DefaultClient.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { resp.Body.Close() })
				if resp.StatusCode != expect {
					t.Fatalf("%s returned %d", path, resp.StatusCode)
				}
				return resp
			}

			got := map[string]map[string]any{}
			if err := json.NewDecoder(request("/api/v1/host", 200).Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got["host"]["cpu_percent"] == nil {
				t.Fatal("invalid host panel payload")
			}
			for _, flag := range []string{"cpu_available", "ram_available"} {
				if _, ok := got["host"][flag].(bool); !ok {
					t.Fatalf("host panel missing boolean %s", flag)
				}
			}
			for _, field := range []string{"active_app", "active_track", "displays"} {
				if _, ok := got["host"][field]; ok {
					t.Fatalf("host panel disclosed %s", field)
				}
			}
			request("/api/v1/devices", 403)
		})
	}
}

func TestLocalPairOrigin(t *testing.T) {
	for _, origin := range []string{"", "http://localhost:5173", "http://127.0.0.1:9477", "https://[::1]"} {
		if !localPairOrigin(origin) {
			t.Fatalf("valid local UI origin rejected: %q", origin)
		}
	}
	for _, origin := range []string{"null", "https://example.org", "https://localhost.example.org", "http://someone@localhost"} {
		if localPairOrigin(origin) {
			t.Fatalf("unexpected UI origin accepted: %q", origin)
		}
	}
}
