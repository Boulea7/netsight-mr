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

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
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

	engine := NewEngine(Options{
		Config:   config.DefaultDemoConfig(),
		Pairing:  pairMgr,
		DemoMode: true,
		Now:      clock,
	})

	// 1. Unknown action must be rejected by strict allowlist boundary without draining RAM
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "arbitrary-rm-command",
	})
	var allowErr *AllowlistError
	if !errors.As(err, &allowErr) {
		t.Fatalf("expected AllowlistError, got %v", err)
	}
	if b := engine.RAMBudget(); b.AvailableInt != 12 {
		t.Fatalf("allowlist rejection must not consume RAM, got %d", b.AvailableInt)
	}

	// 2. Tier-3 action without confirm_token must fail with ConfirmRequiredError and issue challenge
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "lock-terminal",
	})
	var confirmErr *ConfirmRequiredError
	if !errors.As(err, &confirmErr) || confirmErr.Challenge == nil {
		t.Fatalf("expected ConfirmRequiredError with challenge, got %v", err)
	}

	// 3. Executing with the issued confirm_token succeeds, deducts 6 RAM, and locks terminal state
	res, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID:     "workstation-mac",
		ActionID:     "lock-terminal",
		ConfirmToken: confirmErr.Challenge.Token,
	})
	if err != nil {
		t.Fatalf("Tier-3 execute with valid confirm_token failed: %v", err)
	}
	if !res.OK || res.RAMCost != 6 || res.RAMBudget.AvailableInt != 6 {
		t.Fatalf("unexpected Tier-3 result: %+v", res)
	}
	if locked, _ := res.DeviceState["locked"].(bool); !locked {
		t.Fatalf("expected workstation locked=true, got %+v", res.DeviceState)
	}

	// 4. Replaying the same confirm_token after cooldown expires must still be rejected (single-use!)
	now = now.Add(20 * time.Second)
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID:     "workstation-mac",
		ActionID:     "lock-terminal",
		ConfirmToken: confirmErr.Challenge.Token,
	})
	if !errors.As(err, &confirmErr) {
		t.Fatalf("replayed confirm_token must fail with ConfirmRequiredError, got %v", err)
	}
}

func TestRAMExhaustionRechargeAndCooldowns(t *testing.T) {
	now := time.Date(2026, 12, 3, 6, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }

	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "654321", Now: clock})
	sess, _ := pairMgr.Claim("654321", "test", "cli")

	engine := NewEngine(Options{
		Config:   config.DefaultDemoConfig(),
		Pairing:  pairMgr,
		DemoMode: true,
		Now:      clock,
	})

	// Spend 4 + 4 + 4 = 12 RAM across 3 distinct Tier-2 actions
	tier2Calls := []ExecuteRequest{
		{DeviceID: "workstation-mac", ActionID: "trigger-dim"},
		{DeviceID: "console-deck", ActionID: "media-toggle"},
		{DeviceID: "room-lighting", ActionID: "toggle-light"},
	}
	for _, req := range tier2Calls {
		if _, err := engine.Execute(context.Background(), sess.ID, req); err != nil {
			t.Fatalf("Tier-2 %s:%s failed: %v", req.DeviceID, req.ActionID, err)
		}
	}
	if b := engine.RAMBudget(); b.AvailableInt != 0 {
		t.Fatalf("expected 0 RAM remaining, got %d", b.AvailableInt)
	}

	// Verify RecentEvents() is ordered newest-first and populates DeviceName
	evts := engine.RecentEvents()
	if len(evts) != 3 {
		t.Fatalf("expected 3 recent events, got %d", len(evts))
	}
	if evts[0].ActionID != "toggle-light" || evts[0].DeviceID != "room-lighting" || evts[0].DeviceName != "Room Lighting Node" {
		t.Fatalf("expected newest event first with DeviceName populated, got %+v", evts[0])
	}
	if evts[2].ActionID != "trigger-dim" || evts[2].DeviceName != "Workstation Mac" {
		t.Fatalf("expected oldest event last with DeviceName populated, got %+v", evts[2])
	}

	// Next Tier-1 action (2 RAM) must fail with InsufficientRAMError
	_, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "extract-telemetry",
	})
	var ramErr *InsufficientRAMError
	if !errors.As(err, &ramErr) {
		t.Fatalf("expected InsufficientRAMError, got %v", err)
	}

	// Immediate repeat of trigger-dim must fail with CooldownError
	_, err = engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "trigger-dim",
	})
	var cdErr *CooldownError
	if !errors.As(err, &cdErr) || cdErr.RetryAfterMS <= 0 {
		t.Fatalf("expected CooldownError with positive retry, got %v", err)
	}

	// Advance clock by 2.5 seconds -> 2.5 RAM recharged -> Tier-1 (2 RAM) passes, Tier-2 (4 RAM) still blocked
	now = now.Add(2500 * time.Millisecond)
	if b := engine.RAMBudget(); b.AvailableInt != 2 {
		t.Fatalf("expected 2 RAM recharged after 2.5s, got %+v", b)
	}
	if _, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "extract-telemetry",
	}); err != nil {
		t.Fatalf("Tier-1 should succeed after recharge, got %v", err)
	}
	if b := engine.RAMBudget(); b.AvailableInt != 0 {
		t.Fatalf("expected 0 int RAM after spending 2 from 2.5, got %+v", b)
	}

	// Advance clock by 6 seconds -> cooldown clears and RAM recharges enough for trigger-dim again
	now = now.Add(6 * time.Second)
	res, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "workstation-mac",
		ActionID: "trigger-dim",
	})
	if err != nil {
		t.Fatalf("expected trigger-dim to succeed after cooldown & recharge, got %v", err)
	}
	// Second toggle returns dimmed -> false
	if dimmed, _ := res.DeviceState["dimmed"].(bool); dimmed {
		t.Fatalf("expected second trigger-dim to toggle dimmed back to false")
	}
}

func TestLiveHandlersWebhookShellAndCustomAdapter(t *testing.T) {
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
					{
						ID:           "ha-scene",
						Label:        "HA Scene",
						Tier:         1,
						RAMCost:      2,
						Handler:      "webhook",
						WebhookURL:   hookSrv.URL,
						AuthTokenEnv: "TEST_NETSIGHT_HOOK_TOKEN",
					},
					{
						ID:      "sp-status",
						Label:   "SpacePro",
						Tier:    1,
						RAMCost: 2,
						Handler: "spacepro",
						Args:    []string{"doctor", "--json"},
					},
					{
						ID:      "custom-op",
						Label:   "Custom Adapter",
						Tier:    1,
						RAMCost: 2,
						Handler: "custom-plugin",
					},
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
		DemoMode:   false,
		Runner:     runner,
		HTTPClient: hookSrv.Client(),
	})
	engine.RegisterAdapter(AdapterFunc{
		AdapterName: "custom-plugin",
		Fn: func(_ context.Context, deviceID string, act config.ActionConfig, _ map[string]any) (string, error) {
			return "plugin-ran:" + deviceID + ":" + act.ID, nil
		},
	})

	// Webhook handler
	if _, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "host-1",
		ActionID: "ha-scene",
	}); err != nil {
		t.Fatalf("webhook execute failed: %v", err)
	}
	if gotAuth != "Bearer ephemeral-test-token" || !strings.Contains(gotBody, `"action_id":"ha-scene"`) {
		t.Fatalf("unexpected webhook dispatch: auth=%q body=%q", gotAuth, gotBody)
	}

	// SpacePro CLI hook
	resSP, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "host-1",
		ActionID: "sp-status",
	})
	if err != nil {
		t.Fatalf("spacepro execute failed: %v", err)
	}
	if len(runner.calls) != 1 || runner.calls[0] != "spacepro doctor --json" || !strings.Contains(resSP.Output, "ready") {
		t.Fatalf("unexpected spacepro call: %v out=%q", runner.calls, resSP.Output)
	}

	// Extensible SignalAdapter plugin
	resPlug, err := engine.Execute(context.Background(), sess.ID, ExecuteRequest{
		DeviceID: "host-1",
		ActionID: "custom-op",
	})
	if err != nil {
		t.Fatalf("custom adapter execute failed: %v", err)
	}
	if resPlug.Output != "plugin-ran:host-1:custom-op" {
		t.Fatalf("unexpected custom adapter output: %q", resPlug.Output)
	}
}
