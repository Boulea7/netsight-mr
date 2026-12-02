package telemetry

import (
	"context"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
)

func TestCollectorAndHubFanout(t *testing.T) {
	cfg := config.DefaultDemoConfig()
	pairMgr, _ := pairing.NewManager(pairing.Options{FixedCode: "123456"})
	sess, _ := pairMgr.Claim("123456", "test", "cli")
	engine := actions.NewEngine(actions.Options{
		Config:   cfg,
		Pairing:  pairMgr,
		DemoMode: true,
	})
	collector := NewCollector(engine, true, nil)
	hub := NewHub(collector, engine, 40*time.Millisecond)

	snap := collector.Snapshot()
	if snap.Mode != "demo" || len(snap.Devices) != 4 || snap.RAMBudget.Max != 12 {
		t.Fatalf("unexpected initial snapshot: mode=%s devs=%d ram=%+v", snap.Mode, len(snap.Devices), snap.RAMBudget)
	}
	if snap.Host.CPUPercent <= 0 || snap.Host.RAMTotalGB <= 0 || snap.Host.ThermalState == "" {
		t.Fatalf("unexpected host telemetry: %+v", snap.Host)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go hub.Run(ctx)

	ch, unsub := hub.Subscribe()
	defer unsub()
	if hub.SubscriberCount() != 1 {
		t.Fatalf("expected 1 subscriber, got %d", hub.SubscriberCount())
	}

	// Periodic telemetry tick arrives
	select {
	case env := <-ch:
		if env.Type != "telemetry" || env.Seq == 0 {
			t.Fatalf("expected periodic telemetry envelope, got %+v", env)
		}
	case <-time.After(500 * time.Millisecond):
		t.Fatalf("timed out waiting for periodic telemetry tick")
	}

	// Executing an action immediately pushes action_event
	if _, err := engine.Execute(ctx, sess.ID, actions.ExecuteRequest{
		DeviceID: "room-lighting",
		ActionID: "toggle-light",
	}); err != nil {
		t.Fatalf("toggle-light failed: %v", err)
	}

	deadline := time.After(500 * time.Millisecond)
	sawEvent := false
	for !sawEvent {
		select {
		case env := <-ch:
			if env.Type == "action_event" {
				sawEvent = true
			}
		case <-deadline:
			t.Fatalf("timed out waiting for action_event broadcast")
		}
	}
}
