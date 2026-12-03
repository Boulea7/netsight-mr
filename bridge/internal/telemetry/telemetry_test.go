package telemetry

import (
	"context"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
)

func TestCollectorRealTelemetryAndHubFanout(t *testing.T) {
	cfg := &config.Config{
		RAMBudget: config.RAMBudgetConfig{Max: 12, RechargePerSec: 1.0},
		Devices: []config.DeviceConfig{
			{
				ID:       "local-host",
				Name:     "Local Host",
				Kind:     "workstation",
				Protocol: "local_host",
				Actions: []config.ActionConfig{
					{ID: "ping", Label: "Ping", Tier: 1, RAMCost: 2, Handler: "telemetry"},
				},
			},
		},
	}
	cfg.ApplyDefaults()

	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "123456"})
	sess, _ := pairMgr.Claim("123456", "test", "cli")
	engine := actions.NewEngine(actions.Options{Config: cfg, Pairing: pairMgr})
	collector := NewCollector(engine, nil)
	hub := NewHub(collector, engine, 40*time.Millisecond)

	snap := collector.Snapshot()
	if snap.Mode != "live" || snap.RAMBudget.Max != 12 {
		t.Fatalf("expected live mode snapshot, got mode=%s ram=%+v", snap.Mode, snap.RAMBudget)
	}
	if snap.Host.Hostname == "" || snap.Host.ThermalState == "" || snap.Host.UptimeSec <= 0 {
		t.Fatalf("unexpected host telemetry: %+v", snap.Host)
	}
	// Verify fabricated GPU formula (cpu * 0.55) is NOT used when gpu_available is false
	if !snap.Host.GPUAvailable && snap.Host.GPUPercent != nil {
		t.Fatalf("unavailable GPU must report nil gpu_percent, got %v", *snap.Host.GPUPercent)
	}
	if !snap.Host.ThermalAvailable && snap.Host.ThermalC != nil {
		t.Fatalf("unavailable thermal sensor must report nil thermal_c, got %v", *snap.Host.ThermalC)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	ch, unsub := hub.Subscribe()
	defer unsub()

	// Periodic telemetry tick arrives
	select {
	case env := <-ch:
		if env.Type != "telemetry" || env.Seq == 0 {
			t.Fatalf("expected periodic telemetry envelope, got %+v", env)
		}
	case <-time.After(2500 * time.Millisecond):
		t.Fatalf("timed out waiting for periodic telemetry tick")
	}

	// Executing an action immediately pushes action_event
	if _, err := engine.Execute(ctx, sess.ID, actions.ExecuteRequest{
		DeviceID: "local-host",
		ActionID: "ping",
	}); err != nil {
		t.Fatalf("ping failed: %v", err)
	}

	// Broadcast discovery_update & device_state
	hub.BroadcastDiscoveryUpdate(map[string]any{"scan_id": "scan_1"})
	hub.BroadcastDeviceState(adapters.StateChangeEvent{DeviceID: "local-host", Protocol: "local_host", Status: "online"})

	sawAction, sawDiscovery, sawState := false, false, false
	deadline := time.After(2500 * time.Millisecond)
	for !(sawAction && sawDiscovery && sawState) {
		select {
		case env := <-ch:
			switch env.Type {
			case "action_event":
				sawAction = true
			case "discovery_update":
				sawDiscovery = true
			case "device_state":
				sawState = true
			}
		case <-deadline:
			t.Fatalf("missing hub events: action=%v discovery=%v state=%v", sawAction, sawDiscovery, sawState)
		}
	}
}

func TestDarwinTelemetryParsers(t *testing.T) {
	app := ParseLSAppInfoName(`"Antigravity" ASN:0x0-0xb071066: (in front)`)
	if app != "Antigravity" {
		t.Fatalf("expected Antigravity, got %q", app)
	}
	vol, muted := ParseDarwinVolumeSettings("output volume:65, input volume:100, alert volume:100, output muted:true")
	if vol != 65 || !muted {
		t.Fatalf("expected vol=65 muted=true, got vol=%d muted=%v", vol, muted)
	}
}
