package server

import (
	"bytes"
	"context"
	"encoding/json"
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
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

type testHarness struct {
	ts       *httptest.Server
	pairMgr  *pairing.Manager
	engine   *actions.Engine
	cancel   context.CancelFunc
	demoMode bool
}

func newTestHarness(t *testing.T, demoMode bool) *testHarness {
	t.Helper()
	cfg := config.DefaultDemoConfig()
	pairMgr, err := pairing.NewManager(pairing.Options{FixedCode: "482910"})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	engine := actions.NewEngine(actions.Options{
		Config:   cfg,
		Pairing:  pairMgr,
		DemoMode: demoMode,
	})
	collector := telemetry.NewCollector(engine, demoMode, nil)
	hub := telemetry.NewHub(collector, engine, 80*time.Millisecond)
	streamMgr := stream.NewManager(stream.Options{
		Engine:    engine,
		Collector: collector,
		DemoMode:  demoMode,
	})

	ctx, cancel := context.WithCancel(context.Background())
	go hub.Run(ctx)

	srv := New(Dependencies{
		Config:    cfg,
		Pairing:   pairMgr,
		Engine:    engine,
		Collector: collector,
		Hub:       hub,
		Stream:    streamMgr,
		DemoMode:  demoMode,
	})
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		cancel()
		ts.Close()
	})
	return &testHarness{
		ts:       ts,
		pairMgr:  pairMgr,
		engine:   engine,
		cancel:   cancel,
		demoMode: demoMode,
	}
}

func TestHealthModeAndCORS(t *testing.T) {
	// Demo mode exposes demo_pair_code hint
	demo := newTestHarness(t, true)
	resp, err := http.Get(demo.ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET health failed: %v", err)
	}
	defer resp.Body.Close()
	var demoHealth map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&demoHealth); err != nil {
		t.Fatalf("decode demo health: %v", err)
	}
	if demoHealth["mode"] != "demo" || demoHealth["demo_pair_code"] != "482910" {
		t.Fatalf("unexpected demo health response: %+v", demoHealth)
	}

	// Live mode MUST NEVER leak demo_pair_code
	live := newTestHarness(t, false)
	respLive, err := http.Get(live.ts.URL + "/api/v1/health")
	if err != nil {
		t.Fatalf("GET live health failed: %v", err)
	}
	defer respLive.Body.Close()
	var liveHealth map[string]any
	if err := json.NewDecoder(respLive.Body).Decode(&liveHealth); err != nil {
		t.Fatalf("decode live health: %v", err)
	}
	if liveHealth["mode"] != "live" {
		t.Fatalf("expected live mode, got %+v", liveHealth)
	}
	if _, leaked := liveHealth["demo_pair_code"]; leaked {
		t.Fatalf("SECURITY VIOLATION: live mode exposed demo_pair_code")
	}

	// CORS preflight for local WebSpatial Vite dev server
	req, _ := http.NewRequest(http.MethodOptions, demo.ts.URL+"/api/v1/actions/execute", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	optResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("OPTIONS preflight failed: %v", err)
	}
	_ = optResp.Body.Close()
	if optResp.StatusCode != http.StatusNoContent {
		t.Fatalf("expected 204 No Content on OPTIONS, got %d", optResp.StatusCode)
	}
	if optResp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("missing CORS Access-Control-Allow-Origin header")
	}
}

func TestPairingSecurityBoundaryAndActionsIntegration(t *testing.T) {
	h := newTestHarness(t, true)

	// 1. Unauthenticated protected routes must return 401
	for _, path := range []string{
		"/api/v1/devices",
		"/api/v1/devices/workstation-mac/snapshot.jpg",
		"/stream/workstation-mac.mjpeg",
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

	// 2. Wrong pairing code returns 401
	badPairResp := postJSON(t, h.ts.URL+"/api/v1/pair/claim", "", map[string]any{
		"code":        "000000",
		"client_name": "intruder",
	})
	if badPairResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong pairing code: want 401, got %d", badPairResp.StatusCode)
	}
	_ = badPairResp.Body.Close()

	// 3. Valid 6-digit code claims scoped Bearer token
	pairResp := postJSON(t, h.ts.URL+"/api/v1/pair/claim", "", map[string]any{
		"code":        "482910",
		"client_name": "NetSight WebSpatial",
		"platform":    "webspatial",
	})
	if pairResp.StatusCode != http.StatusOK {
		t.Fatalf("valid pair claim: want 200, got %d", pairResp.StatusCode)
	}
	var claimed struct {
		Token     string   `json:"token"`
		SessionID string   `json:"session_id"`
		Scopes    []string `json:"scopes"`
	}
	if err := json.NewDecoder(pairResp.Body).Decode(&claimed); err != nil {
		t.Fatalf("decode pair response: %v", err)
	}
	_ = pairResp.Body.Close()
	if claimed.Token == "" || len(claimed.Scopes) != 3 {
		t.Fatalf("unexpected claimed session: %+v", claimed)
	}

	// 4. Allowlist rejection returns 403 action_not_allowlisted
	forbidResp := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id": "workstation-mac",
		"action_id": "drop-database",
	})
	if forbidResp.StatusCode != http.StatusForbidden {
		t.Fatalf("non-allowlisted action: want 403, got %d", forbidResp.StatusCode)
	}
	var forbidBody map[string]any
	_ = json.NewDecoder(forbidResp.Body).Decode(&forbidBody)
	_ = forbidResp.Body.Close()
	if forbidBody["error"] != "action_not_allowlisted" {
		t.Fatalf("expected action_not_allowlisted, got %+v", forbidBody)
	}

	// 5. Tier-3 action without confirm_token returns 428 Precondition Required + challenge token
	t3NoConfirm := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id": "workstation-mac",
		"action_id": "lock-terminal",
	})
	if t3NoConfirm.StatusCode != http.StatusPreconditionRequired {
		t.Fatalf("tier-3 without confirm: want 428, got %d", t3NoConfirm.StatusCode)
	}
	var challenge struct {
		Error           string `json:"error"`
		ConfirmRequired bool   `json:"confirm_required"`
		ConfirmToken    string `json:"confirm_token"`
	}
	_ = json.NewDecoder(t3NoConfirm.Body).Decode(&challenge)
	_ = t3NoConfirm.Body.Close()
	if challenge.Error != "confirmation_required" || !challenge.ConfirmRequired || challenge.ConfirmToken == "" {
		t.Fatalf("unexpected 428 challenge body: %+v", challenge)
	}

	// 6. Tier-3 retry WITH confirm_token succeeds (200 OK)
	t3OK := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id":     "workstation-mac",
		"action_id":     "lock-terminal",
		"confirm_token": challenge.ConfirmToken,
	})
	if t3OK.StatusCode != http.StatusOK {
		t.Fatalf("tier-3 with confirm: want 200, got %d", t3OK.StatusCode)
	}
	var execBody struct {
		OK        bool               `json:"ok"`
		RAMCost   int                `json:"ram_cost"`
		RAMBudget actions.RamBudget  `json:"ram_budget"`
		State     map[string]any     `json:"device_state"`
	}
	_ = json.NewDecoder(t3OK.Body).Decode(&execBody)
	_ = t3OK.Body.Close()
	if !execBody.OK || execBody.RAMCost != 6 || execBody.RAMBudget.AvailableInt != 6 {
		t.Fatalf("unexpected Tier-3 execute result: %+v", execBody)
	}

	// 7. Immediate repeat hits 429 cooldown_active (after grabbing a fresh confirm token)
	cfmResp := postJSON(t, h.ts.URL+"/api/v1/actions/confirm", claimed.Token, map[string]any{
		"device_id": "workstation-mac",
		"action_id": "lock-terminal",
	})
	var cfm struct {
		ConfirmToken string `json:"confirm_token"`
	}
	_ = json.NewDecoder(cfmResp.Body).Decode(&cfm)
	_ = cfmResp.Body.Close()

	cdResp := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id":     "workstation-mac",
		"action_id":     "lock-terminal",
		"confirm_token": cfm.ConfirmToken,
	})
	if cdResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("cooldown violation: want 429, got %d", cdResp.StatusCode)
	}
	_ = cdResp.Body.Close()
}

func TestWebSocketTelemetryAndMJPEGStreamingEndToEnd(t *testing.T) {
	h := newTestHarness(t, true)

	// Pair first
	pairResp := postJSON(t, h.ts.URL+"/api/v1/pair/claim", "", map[string]any{
		"code":        "482910",
		"client_name": "NetSight Android",
		"platform":    "android",
	})
	var claimed struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(pairResp.Body).Decode(&claimed)
	_ = pairResp.Body.Close()

	// 1. Connect RFC 6455 WebSocket using ?token= query param (browser/WebSpatial style)
	wsURL := "ws" + strings.TrimPrefix(h.ts.URL, "http") + "/ws/telemetry?token=" + claimed.Token
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, err := DialWS(ctx, wsURL, nil)
	if err != nil {
		t.Fatalf("DialWS failed: %v", err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(4 * time.Second))

	// Receive immediate initial telemetry envelope
	_, rawInit, err := ws.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage initial telemetry failed: %v", err)
	}
	var env telemetry.Envelope
	if err := json.Unmarshal(rawInit, &env); err != nil {
		t.Fatalf("unmarshal telemetry envelope: %v", err)
	}
	if env.Type != "telemetry" || env.Seq == 0 {
		t.Fatalf("expected initial telemetry envelope, got %+v", env)
	}

	// Send client ping -> expect pong envelope
	if err := ws.WriteJSON(map[string]string{"type": "ping"}); err != nil {
		t.Fatalf("WriteJSON ping failed: %v", err)
	}

	// Trigger a live Signal Action over REST and verify WS receives action_event + pong
	actResp := postJSON(t, h.ts.URL+"/api/v1/actions/execute", claimed.Token, map[string]any{
		"device_id": "console-deck",
		"action_id": "media-toggle",
	})
	if actResp.StatusCode != http.StatusOK {
		t.Fatalf("media-toggle failed: HTTP %d", actResp.StatusCode)
	}
	_ = actResp.Body.Close()

	sawPong := false
	sawActionEvent := false
	for i := 0; i < 15 && (!sawPong || !sawActionEvent); i++ {
		_, msgBytes, err := ws.ReadMessage()
		if err != nil {
			t.Fatalf("WS ReadMessage loop failed: %v", err)
		}
		var e telemetry.Envelope
		if err := json.Unmarshal(msgBytes, &e); err != nil {
			t.Fatalf("unmarshal WS frame: %v", err)
		}
		if e.Type == "pong" {
			sawPong = true
		}
		if e.Type == "action_event" {
			sawActionEvent = true
		}
	}
	if !sawPong {
		t.Fatalf("never received pong frame over WebSocket")
	}
	if !sawActionEvent {
		t.Fatalf("never received action_event frame over WebSocket after REST execute")
	}

	// 2. Verify snapshot.jpg endpoint returns a valid JPEG
	snapResp, err := http.Get(h.ts.URL + "/api/v1/devices/camera-uplink/snapshot.jpg?token=" + claimed.Token)
	if err != nil {
		t.Fatalf("GET snapshot.jpg failed: %v", err)
	}
	snapBytes, _ := io.ReadAll(snapResp.Body)
	_ = snapResp.Body.Close()
	if snapResp.StatusCode != http.StatusOK || snapResp.Header.Get("Content-Type") != "image/jpeg" {
		t.Fatalf("unexpected snapshot response: HTTP %d ct=%q", snapResp.StatusCode, snapResp.Header.Get("Content-Type"))
	}
	if _, err := jpeg.Decode(bytes.NewReader(snapBytes)); err != nil {
		t.Fatalf("snapshot JPEG decode failed: %v", err)
	}

	// 3. Verify live MJPEG multipart stream over real HTTP TCP server
	mjpegResp, err := http.Get(h.ts.URL + "/stream/workstation-mac.mjpeg?token=" + claimed.Token + "&fps=30&max_frames=3")
	if err != nil {
		t.Fatalf("GET MJPEG failed: %v", err)
	}
	defer mjpegResp.Body.Close()
	mediaType, params, err := mime.ParseMediaType(mjpegResp.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/x-mixed-replace" || params["boundary"] != stream.MultipartBoundary {
		t.Fatalf("unexpected MJPEG Content-Type %q (err=%v)", mjpegResp.Header.Get("Content-Type"), err)
	}
	mr := multipart.NewReader(mjpegResp.Body, params["boundary"])
	frames := 0
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatalf("MJPEG NextPart failed: %v", err)
		}
		frameBytes, _ := io.ReadAll(part)
		_ = part.Close()
		if _, err := jpeg.Decode(bytes.NewReader(frameBytes)); err != nil {
			t.Fatalf("MJPEG frame %d failed JPEG decode: %v", frames, err)
		}
		frames++
	}
	if frames != 3 {
		t.Fatalf("expected 3 MJPEG boundary frames over HTTP, got %d", frames)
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
