package actions

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
)

type fakeRunner struct {
	calls []string
	out   string
	err   error
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	return f.out, f.err
}

type testProtocolAdapter struct {
	name      string
	protocols []string
	calls     []string
}

func (a *testProtocolAdapter) Name() string            { return a.name }
func (a *testProtocolAdapter) Protocols() []string     { return a.protocols }
func (a *testProtocolAdapter) Status() adapters.AdapterStatus {
	return adapters.AdapterStatus{Name: a.name, Configured: true, Connected: true}
}
func (a *testProtocolAdapter) Execute(_ context.Context, target adapters.DeviceTarget, action string, _ map[string]any) (*adapters.ActionResult, error) {
	a.calls = append(a.calls, target.ID+":"+action)
	return &adapters.ActionResult{
		Output: "real-adapter:" + target.ID + ":" + action,
		State:  map[string]any{"last_verb": action},
	}, nil
}

func testLiveConfig() *config.Config {
	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 1.0},
		Devices: []config.DeviceConfig{
			{
				ID:       "local-host",
				Name:     "Test Host",
				Kind:     "workstation",
				Protocol: "local_host",
				Actions: []config.ActionConfig{
					{ID: "inspect", Label: "Inspect", Tier: 1, RAMCost: 2, CooldownSec: 2, Handler: "local_host", Args: []string{"telemetry"}},
					{ID: "dim", Label: "Dim", Tier: 2, RAMCost: 4, CooldownSec: 5, Handler: "local_host", Args: []string{"ddc_brightness"}},
					{ID: "mute", Label: "Mute", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "local_host", Args: []string{"mute_toggle"}},
					{ID: "media", Label: "Media", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "local_host", Args: []string{"media_toggle"}},
					{ID: "lock", Label: "Lock", Tier: 3, RAMCost: 6, CooldownSec: 15, RequiresConfirm: true, Handler: "local_host", Args: []string{"lock_screen"}},
				},
			},
		},
	}
	cfg.ApplyDefaults()
	return cfg
}

func TestAllowlistRejectionAndTier3Confirm(t *testing.T) {
	now := time.Date(2026, 12, 3, 5, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	pairMgr, err := pairing.NewManager(pairing.Options{FixedCode: "123456", Now: clock})
	if err != nil {
		t.Fatalf("NewManager failed: %v", err)
	}
	sess, err := pairMgr.Claim("123456", "test", "cli")
	if err != nil {
		t.Fatalf("Claim failed: %v", err)
	}

	reg := adapters.NewRegistry()
	stub := &testProtocolAdapter{name: "local_host", protocols: []string{"local_host"}}
	reg.Register(stub)

	engine := NewEngine(Options{
		Config:   testLiveConfig(),
		Pairing:  pairMgr,
		Registry: reg,
		Now:      clock,
	})

	// 1. Unknown action must be rejected by strict allowlist boundary without draining RAM
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "arbitrary-command",
	})
	var allowErr *AllowlistError
	if !errors.As(err, &allowErr) {
		t.Fatalf("expected AllowlistError, got %v", err)
	}
	if b := engine.RAMBudget(); b.AvailableInt != 12 {
		t.Fatalf("allowlist rejection must not consume RAM, got %d", b.AvailableInt)
	}

	// 2. Tier-3 action without confirm_token must fail with ConfirmRequiredError (hold_ms=1500)
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "lock",
	})
	var confirmErr *ConfirmRequiredError
	if !errors.As(err, &confirmErr) || confirmErr.Challenge == nil {
		t.Fatalf("expected ConfirmRequiredError with challenge, got %v", err)
	}
	if confirmErr.Challenge.HoldMS != 1500 {
		t.Fatalf("expected HoldMS=1500, got %d", confirmErr.Challenge.HoldMS)
	}

	// 3. Executing with the issued confirm_token succeeds and dispatches to the real adapter
	res, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID:     "local-host",
		ActionID:     "lock",
		ConfirmToken: confirmErr.Challenge.Token,
	})
	if err != nil {
		t.Fatalf("Tier-3 execute with valid confirm_token failed: %v", err)
	}
	if !res.OK || res.RAMCost != 6 || res.RAMBudget.AvailableInt != 6 {
		t.Fatalf("unexpected Tier-3 result: %+v", res)
	}
	if res.DeviceState["last_verb"] != "lock_screen" {
		t.Fatalf("expected real adapter state last_verb=lock_screen, got %+v", res.DeviceState)
	}

	// 4. Replaying the same confirm_token after cooldown expires must still be rejected (single-use!)
	now = now.Add(20 * time.Second)
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID:     "local-host",
		ActionID:     "lock",
		ConfirmToken: confirmErr.Challenge.Token,
	})
	if !errors.As(err, &confirmErr) {
		t.Fatalf("replayed confirm_token must fail with ConfirmRequiredError, got %v", err)
	}
}

func TestRAMExhaustionRechargeCooldownsAndRecentEventsOrder(t *testing.T) {
	now := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "654321", Now: clock})
	sess, _ := pairMgr.Claim("654321", "test", "cli")

	reg := adapters.NewRegistry()
	reg.Register(&testProtocolAdapter{name: "local_host", protocols: []string{"local_host"}})

	engine := NewEngine(Options{
		Config:   testLiveConfig(),
		Pairing:  pairMgr,
		Registry: reg,
		Now:      clock,
	})

	// Spend 4 + 4 + 4 = 12 RAM across 3 distinct Tier-2 actions
	for _, actID := range []string{"dim", "mute", "media"} {
		if _, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
			DeviceID: "local-host",
			ActionID: actID,
		}); err != nil {
			t.Fatalf("Tier-2 %s failed: %v", actID, err)
		}
	}
	if b := engine.RAMBudget(); b.AvailableInt != 0 {
		t.Fatalf("expected 0 RAM remaining, got %d", b.AvailableInt)
	}

	// Verify RecentEvents() is newest-first and populates DeviceName
	evts := engine.RecentEvents()
	if len(evts) != 3 {
		t.Fatalf("expected 3 recent events, got %d", len(evts))
	}
	if evts[0].ActionID != "media" || evts[0].DeviceName != "Test Host" {
		t.Fatalf("expected newest event first with DeviceName populated, got %+v", evts[0])
	}
	if evts[2].ActionID != "dim" {
		t.Fatalf("expected oldest event last, got %+v", evts[2])
	}

	// Next Tier-1 action (2 RAM) must fail with InsufficientRAMError
	_, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "inspect",
	})
	var ramErr *InsufficientRAMError
	if !errors.As(err, &ramErr) {
		t.Fatalf("expected InsufficientRAMError, got %v", err)
	}

	// Immediate repeat of dim fails with CooldownError
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "dim",
	})
	var cdErr *CooldownError
	if !errors.As(err, &cdErr) || cdErr.RetryAfterMS <= 0 {
		t.Fatalf("expected CooldownError with positive retry, got %v", err)
	}

	// Advance clock by 2.5s -> 2 RAM available -> Tier-1 passes
	now = now.Add(2500 * time.Millisecond)
	if _, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "inspect",
	}); err != nil {
		t.Fatalf("Tier-1 should succeed after recharge, got %v", err)
	}
}

func TestLiveHandlersWebhookSpaceProAndSyncDiscovered(t *testing.T) {
	var gotAuth, gotBody string
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer hookSrv.Close()

	t.Setenv("TEST_NETSIGHT_HOOK_TOKEN", "ephemeral-test-token")
	config.RegisterAllowedHandler("custom-plugin")

	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 2.0},
		Devices: []config.DeviceConfig{
			{
				ID:   "host-1",
				Name: "Host 1",
				Kind: "workstation",
				Actions: []config.ActionConfig{
					{ID: "ha-scene", Label: "HA Scene", Tier: 1, RAMCost: 2, Handler: "webhook", WebhookURL: hookSrv.URL, AuthTokenEnv: "TEST_NETSIGHT_HOOK_TOKEN"},
					{ID: "sp-status", Label: "SpacePro", Tier: 1, RAMCost: 2, Handler: "spacepro", Args: []string{"doctor", "--json"}},
					{ID: "custom-op", Label: "Custom Adapter", Tier: 1, RAMCost: 2, Handler: "custom-plugin"},
				},
			},
		},
	}
	cfg.ApplyDefaults()

	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "112233"})
	sess, _ := pairMgr.Claim("112233", "test", "cli")
	runner := &fakeRunner{out: `{"status":"ready"}`}

	engine := NewEngine(Options{
		Config:     cfg,
		Pairing:    pairMgr,
		Runner:     runner,
		HTTPClient: hookSrv.Client(),
	})
	engine.RegisterAdapter(AdapterFunc{
		AdapterName: "custom-plugin",
		Fn: func(_ context.Context, deviceID string, act config.ActionConfig, _ map[string]any) (string, error) {
			return "plugin-ran:" + deviceID + ":" + act.ID, nil
		},
	})

	if _, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{DeviceID: "host-1", ActionID: "ha-scene"}); err != nil {
		t.Fatalf("webhook execute failed: %v", err)
	}
	if gotAuth != "Bearer ephemeral-test-token" || !strings.Contains(gotBody, `"action_id":"ha-scene"`) {
		t.Fatalf("unexpected webhook dispatch: auth=%q body=%q", gotAuth, gotBody)
	}

	resSP, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{DeviceID: "host-1", ActionID: "sp-status"})
	if err != nil {
		t.Fatalf("spacepro execute failed: %v", err)
	}
	if len(runner.calls) != 1 || !strings.Contains(resSP.Output, "ready") {
		t.Fatalf("unexpected spacepro call: %v out=%q", runner.calls, resSP.Output)
	}

	resPlug, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{DeviceID: "host-1", ActionID: "custom-op"})
	if err != nil || resPlug.Output != "plugin-ran:host-1:custom-op" {
		t.Fatalf("unexpected custom adapter result: %+v err=%v", resPlug, err)
	}

	// Sync real discovered devices & confirm onboarding status counts
	engine.SyncDiscoveredDevices([]discovery.Device{
		{
			ID:               "chromecast-q990h",
			Name:             "Q990H",
			Kind:             "media",
			Protocol:         "chromecast",
			Protocols:        []string{"chromecast"},
			OnboardingStatus: discovery.StatusLiveReady,
			IP:               "198.51.100.40",
			Port:             8009,
		},
		{
			ID:               "airplay-living",
			Name:             "客厅",
			Kind:             "media",
			Protocol:         "airplay",
			Protocols:        []string{"airplay"},
			OnboardingStatus: discovery.StatusPairingRequired,
			IP:               "198.51.100.41",
			Port:             7000,
		},
	})
	total, live, pairReq, configured := engine.DeviceCounts()
	if total != 3 || live != 1 || pairReq != 1 || configured != 1 {
		t.Fatalf("unexpected device counts: total=%d live=%d pairReq=%d cfg=%d", total, live, pairReq, configured)
	}
}
