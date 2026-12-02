package actions

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
)

// RamBudget reports tactical RAM capacity and real-time recharge state.
type RamBudget struct {
	Available      float64 `json:"available"`
	AvailableInt   int     `json:"available_int"`
	Max            int     `json:"max"`
	RechargePerSec float64 `json:"recharge_per_sec"`
	UpdatedAt      string  `json:"updated_at"`
}

// ActionInfo describes an allowlisted Signal Action exposed to spatial clients.
type ActionInfo struct {
	ID                  string `json:"id"`
	Label               string `json:"label"`
	Description         string `json:"description"`
	Tier                int    `json:"tier"`
	TierLabel           string `json:"tier_label"`
	RAMCost             int    `json:"ram_cost"`
	CooldownSec         int    `json:"cooldown_sec"`
	CooldownRemainingMS int64  `json:"cooldown_remaining_ms"`
	RequiresConfirm     bool   `json:"requires_confirm"`
	Handler             string `json:"handler"`
}

// DeviceNode represents a physical or SimGrid spatial device target.
type DeviceNode struct {
	ID             string         `json:"id"`
	Name           string         `json:"name"`
	Kind           string         `json:"kind"`
	Subtitle       string         `json:"subtitle"`
	Status         string         `json:"status"`
	SignalStrength int            `json:"signal_strength"`
	LatencyMS      int            `json:"latency_ms"`
	StreamURL      string         `json:"stream_url"`
	SnapshotURL    string         `json:"snapshot_url"`
	State          map[string]any `json:"state"`
	Metrics        map[string]any `json:"metrics"`
	Actions        []ActionInfo   `json:"actions"`
}

// ActionEvent is pushed over WebSocket and stored in the recent events ring buffer.
type ActionEvent struct {
	ExecutionID string         `json:"execution_id"`
	DeviceID    string         `json:"device_id"`
	DeviceName  string         `json:"device_name"`
	ActionID    string         `json:"action_id"`
	Label       string         `json:"label"`
	Tier        int            `json:"tier"`
	RAMCost     int            `json:"ram_cost"`
	OK          bool           `json:"ok"`
	Output      string         `json:"output"`
	RAMBudget   RamBudget      `json:"ram_budget"`
	DeviceState map[string]any `json:"device_state"`
	Timestamp   string         `json:"timestamp"`
}

// ExecuteRequest is the request payload for POST /api/v1/actions/execute.
type ExecuteRequest struct {
	DeviceID     string         `json:"device_id"`
	ActionID     string         `json:"action_id"`
	ConfirmToken string         `json:"confirm_token,omitempty"`
	Params       map[string]any `json:"params,omitempty"`
}

// ExecuteResult is returned on successful execution.
type ExecuteResult struct {
	ExecutionID   string         `json:"execution_id"`
	OK            bool           `json:"ok"`
	DeviceID      string         `json:"device_id"`
	ActionID      string         `json:"action_id"`
	Label         string         `json:"label"`
	Tier          int            `json:"tier"`
	RAMCost       int            `json:"ram_cost"`
	RAMBudget     RamBudget      `json:"ram_budget"`
	CooldownUntil string         `json:"cooldown_until"`
	Output        string         `json:"output"`
	DeviceState   map[string]any `json:"device_state"`
	Device        DeviceNode     `json:"device"`
	Timestamp     string         `json:"timestamp"`
}

// AllowlistError indicates a requested device or action is outside the explicit YAML allowlist.
type AllowlistError struct {
	DeviceID string
	ActionID string
}

func (e *AllowlistError) Error() string {
	return fmt.Sprintf("action %q on device %q is not in the explicit allowlist", e.ActionID, e.DeviceID)
}

// ConfirmRequiredError indicates a Tier-3 action needs a valid secondary confirm_token.
type ConfirmRequiredError struct {
	Challenge *pairing.ConfirmChallenge
	Reason    string
}

func (e *ConfirmRequiredError) Error() string {
	return e.Reason
}

// CooldownError indicates the action is still on cooldown.
type CooldownError struct {
	RetryAfterMS int64
	Budget       RamBudget
}

func (e *CooldownError) Error() string {
	return fmt.Sprintf("action is on cooldown (%dms remaining)", e.RetryAfterMS)
}

// InsufficientRAMError indicates the current RAM budget cannot pay the action's cost.
type InsufficientRAMError struct {
	Required int
	Budget   RamBudget
}

func (e *InsufficientRAMError) Error() string {
	return fmt.Sprintf("insufficient RAM: need %d, have %d", e.Required, e.Budget.AvailableInt)
}

// CommandRunner executes allowlisted host commands (injectable for unit tests).
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs real OS commands directly without a shell.
type ExecRunner struct{}

// Run invokes exec.CommandContext directly (never sh -c).
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	return strings.TrimSpace(out.String()), err
}

// Options configures the Signal Action Engine.
type Options struct {
	Config     *config.Config
	Pairing    *pairing.Manager
	DemoMode   bool
	Now        func() time.Time
	Runner     CommandRunner
	HTTPClient *http.Client
}

type deviceRuntime struct {
	cfg     config.DeviceConfig
	actions map[string]config.ActionConfig
	status  string
	signal  int
	latency int
	state   map[string]any
	metrics map[string]any
}

// SignalAdapter is the public OSS extensibility interface for plugging in custom
// Signal Action handlers (e.g., Home Assistant, MQTT, ONVIF-RTSP, OBS, SSH, or custom tools).
type SignalAdapter interface {
	Name() string
	Execute(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error)
}

// AdapterFunc adapts a plain function into a SignalAdapter.
type AdapterFunc struct {
	AdapterName string
	Fn          func(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error)
}

// Name returns the registered adapter name.
func (a AdapterFunc) Name() string { return a.AdapterName }

// Execute delegates to Fn.
func (a AdapterFunc) Execute(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
	return a.Fn(ctx, deviceID, act, params)
}

// Engine enforces allowlist membership, RAM budget recharge, cooldowns, Tier-3 confirmation, and handlers.
type Engine struct {
	mu           sync.Mutex
	cfg          *config.Config
	pairing      *pairing.Manager
	demoMode     bool
	now          func() time.Time
	runner       CommandRunner
	httpClient   *http.Client
	deviceOrder  []string
	devices      map[string]*deviceRuntime
	adapters     map[string]SignalAdapter
	ramAvailable float64
	ramUpdatedAt time.Time
	cooldowns    map[string]time.Time
	recentEvents []ActionEvent
	listeners    []func(ActionEvent)
}

// NewEngine constructs an allowlist-enforcing Signal Action Engine.
func NewEngine(opts Options) *Engine {
	cfg := opts.Config
	if cfg == nil {
		cfg = config.DefaultDemoConfig()
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	runner := opts.Runner
	if runner == nil {
		runner = ExecRunner{}
	}
	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}

	now := nowFn()
	e := &Engine{
		cfg:          cfg,
		pairing:      opts.Pairing,
		demoMode:     opts.DemoMode,
		now:          nowFn,
		runner:       runner,
		httpClient:   httpClient,
		devices:      make(map[string]*deviceRuntime, len(cfg.Devices)),
		adapters:     make(map[string]SignalAdapter),
		ramAvailable: float64(cfg.RAMBudget.Max),
		ramUpdatedAt: now,
		cooldowns:    make(map[string]time.Time),
	}

	e.registerBuiltinAdapters()

	for _, devCfg := range cfg.Devices {
		actMap := make(map[string]config.ActionConfig, len(devCfg.Actions))
		for _, a := range devCfg.Actions {
			actMap[a.ID] = a
		}
		rt := &deviceRuntime{
			cfg:     devCfg,
			actions: actMap,
			status:  "online",
			signal:  defaultSignalForKind(devCfg.Kind),
			latency: defaultLatencyForKind(devCfg.Kind),
			state:   defaultStateForKind(devCfg.Kind),
			metrics: defaultMetricsForKind(devCfg.Kind),
		}
		e.deviceOrder = append(e.deviceOrder, devCfg.ID)
		e.devices[devCfg.ID] = rt
	}
	return e
}

// DemoMode reports whether the engine runs synthetic SimGrid handlers.
func (e *Engine) DemoMode() bool {
	return e.demoMode
}

// RegisterAdapter installs or overrides a SignalAdapter handler by name.
func (e *Engine) RegisterAdapter(adapter SignalAdapter) {
	if adapter == nil || strings.TrimSpace(adapter.Name()) == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.adapters[adapter.Name()] = adapter
}

// RegisteredAdapters returns the names of all registered SignalAdapter handlers.
func (e *Engine) RegisteredAdapters() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := make([]string, 0, len(e.adapters))
	for name := range e.adapters {
		out = append(out, name)
	}
	return out
}

func (e *Engine) registerBuiltinAdapters() {
	builtins := []SignalAdapter{
		AdapterFunc{
			AdapterName: "telemetry",
			Fn: func(_ context.Context, deviceID string, _ config.ActionConfig, _ map[string]any) (string, error) {
				return fmt.Sprintf("Telemetry snapshot refreshed for %s", deviceID), nil
			},
		},
		AdapterFunc{
			AdapterName: "snapshot",
			Fn: func(_ context.Context, deviceID string, _ config.ActionConfig, _ map[string]any) (string, error) {
				return fmt.Sprintf("Captured tactical JPEG snapshot for %s", deviceID), nil
			},
		},
		AdapterFunc{
			AdapterName: "media",
			Fn: func(ctx context.Context, _ string, act config.ActionConfig, _ map[string]any) (string, error) {
				return e.runMediaHandler(ctx, act.Args)
			},
		},
		AdapterFunc{
			AdapterName: "display",
			Fn: func(ctx context.Context, _ string, act config.ActionConfig, _ map[string]any) (string, error) {
				return e.runDisplayHandler(ctx, act.Args)
			},
		},
		AdapterFunc{
			AdapterName: "webhook",
			Fn: func(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
				return e.runWebhookHandler(ctx, deviceID, act, params)
			},
		},
		AdapterFunc{
			AdapterName: "spacepro",
			Fn: func(ctx context.Context, _ string, act config.ActionConfig, _ map[string]any) (string, error) {
				return e.runSpaceProHandler(ctx, act.Args)
			},
		},
		AdapterFunc{
			AdapterName: "shell",
			Fn: func(ctx context.Context, _ string, act config.ActionConfig, _ map[string]any) (string, error) {
				return e.runShellHandler(ctx, act)
			},
		},
		AdapterFunc{
			AdapterName: "simgrid",
			Fn: func(_ context.Context, deviceID string, act config.ActionConfig, _ map[string]any) (string, error) {
				return e.runSimGridOutput(deviceID, act), nil
			},
		},
	}
	for _, adapter := range builtins {
		e.adapters[adapter.Name()] = adapter
	}
}

// AddEventListener subscribes to action execution events.
func (e *Engine) AddEventListener(fn func(ActionEvent)) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.listeners = append(e.listeners, fn)
}

// RAMBudget returns the recharged current RAM budget snapshot.
func (e *Engine) RAMBudget() RamBudget {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.rechargeRAMLocked(e.now())
}

// Devices returns all configured devices with live state, metrics, and action cooldowns.
func (e *Engine) Devices() []DeviceNode {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	out := make([]DeviceNode, 0, len(e.deviceOrder))
	for _, id := range e.deviceOrder {
		out = append(out, e.snapshotDeviceLocked(e.devices[id], now))
	}
	return out
}

// Device returns a single device node by ID.
func (e *Engine) Device(deviceID string) (DeviceNode, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	rt, ok := e.devices[deviceID]
	if !ok {
		return DeviceNode{}, false
	}
	return e.snapshotDeviceLocked(rt, e.now()), true
}

// HasDevice reports whether deviceID is declared in the allowlist config.
func (e *Engine) HasDevice(deviceID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	_, ok := e.devices[deviceID]
	return ok
}

// RecentEvents returns a newest-first copy of up to the last 20 action events.
func (e *Engine) RecentEvents() []ActionEvent {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := len(e.recentEvents)
	out := make([]ActionEvent, n)
	for i := 0; i < n; i++ {
		out[i] = e.recentEvents[n-1-i]
	}
	return out
}

// RequestConfirmation verifies allowlist membership and issues a single-use Tier-3 confirm token.
func (e *Engine) RequestConfirmation(sessionID, deviceID, actionID string) (*pairing.ConfirmChallenge, error) {
	e.mu.Lock()
	rt, ok := e.devices[deviceID]
	if !ok {
		e.mu.Unlock()
		return nil, &AllowlistError{DeviceID: deviceID, ActionID: actionID}
	}
	_, ok = rt.actions[actionID]
	if !ok {
		e.mu.Unlock()
		return nil, &AllowlistError{DeviceID: deviceID, ActionID: actionID}
	}
	e.mu.Unlock()

	if e.pairing == nil {
		return nil, errors.New("pairing manager is not configured")
	}
	return e.pairing.IssueConfirmToken(sessionID, deviceID, actionID)
}

// Execute validates allowlist, confirmation, cooldown, and RAM budget, then executes the Signal Action.
func (e *Engine) Execute(ctx context.Context, sessionID string, req ExecuteRequest) (*ExecuteResult, error) {
	e.mu.Lock()
	now := e.now()

	// 1. Strict allowlist boundary check
	rt, ok := e.devices[req.DeviceID]
	if !ok {
		e.mu.Unlock()
		return nil, &AllowlistError{DeviceID: req.DeviceID, ActionID: req.ActionID}
	}
	actCfg, ok := rt.actions[req.ActionID]
	if !ok {
		e.mu.Unlock()
		return nil, &AllowlistError{DeviceID: req.DeviceID, ActionID: req.ActionID}
	}

	// 2. Mandatory secondary confirmation for Tier-3 / destructive actions
	if actCfg.RequiresConfirm || actCfg.Tier >= 3 {
		valid := e.pairing != nil && e.pairing.ValidateConfirmToken(req.ConfirmToken, sessionID, req.DeviceID, req.ActionID)
		if !valid {
			e.mu.Unlock()
			var ch *pairing.ConfirmChallenge
			if e.pairing != nil {
				ch, _ = e.pairing.IssueConfirmToken(sessionID, req.DeviceID, req.ActionID)
			}
			return nil, &ConfirmRequiredError{
				Challenge: ch,
				Reason:    fmt.Sprintf("Tier-%d action %q requires hold-to-confirm token", actCfg.Tier, actCfg.Label),
			}
		}
	}

	// 3. Cooldown enforcement
	cdKey := req.DeviceID + ":" + req.ActionID
	if until, exists := e.cooldowns[cdKey]; exists && until.After(now) {
		budget := e.rechargeRAMLocked(now)
		retryMS := until.Sub(now).Milliseconds()
		if retryMS < 1 {
			retryMS = 1
		}
		e.mu.Unlock()
		return nil, &CooldownError{RetryAfterMS: retryMS, Budget: budget}
	}

	// 4. RAM budget recharge & enforcement
	budget := e.rechargeRAMLocked(now)
	if budget.AvailableInt < actCfg.RAMCost {
		e.mu.Unlock()
		return nil, &InsufficientRAMError{Required: actCfg.RAMCost, Budget: budget}
	}

	// 5. Consume single-use confirmation token now that all preconditions pass
	if actCfg.RequiresConfirm || actCfg.Tier >= 3 {
		if e.pairing == nil || !e.pairing.ConsumeConfirmToken(req.ConfirmToken, sessionID, req.DeviceID, req.ActionID) {
			e.mu.Unlock()
			ch, _ := e.pairing.IssueConfirmToken(sessionID, req.DeviceID, req.ActionID)
			return nil, &ConfirmRequiredError{
				Challenge: ch,
				Reason:    "confirmation token expired or already used",
			}
		}
	}

	// Reserve RAM and cooldown atomically before running handler
	e.ramAvailable = math.Max(0, e.ramAvailable-float64(actCfg.RAMCost))
	e.ramUpdatedAt = now
	cooldownUntil := now.Add(time.Duration(actCfg.CooldownSec) * time.Second)
	if actCfg.CooldownSec > 0 {
		e.cooldowns[cdKey] = cooldownUntil
	}
	e.mu.Unlock()

	// Execute allowlisted handler outside mutex
	output, err := e.runHandler(ctx, req.DeviceID, actCfg, req.Params)

	e.mu.Lock()
	doneTime := e.now()
	// Always apply state mutation in demo mode or on live success so HUD & MJPEG stay coherent.
	if err == nil || e.demoMode {
		e.applyStateMutationLocked(rt, actCfg, doneTime)
	}
	if err != nil {
		// Refund RAM if live handler failed to execute.
		e.ramAvailable = math.Min(float64(e.cfg.RAMBudget.Max), e.ramAvailable+float64(actCfg.RAMCost))
		delete(e.cooldowns, cdKey)
		e.mu.Unlock()
		return nil, err
	}

	newBudget := e.rechargeRAMLocked(doneTime)
	devSnap := e.snapshotDeviceLocked(rt, doneTime)
	execID := newExecutionID()
	ts := doneTime.UTC().Format(time.RFC3339)

	evt := ActionEvent{
		ExecutionID: execID,
		DeviceID:    req.DeviceID,
		DeviceName:  rt.cfg.Name,
		ActionID:    req.ActionID,
		Label:       actCfg.Label,
		Tier:        actCfg.Tier,
		RAMCost:     actCfg.RAMCost,
		OK:          true,
		Output:      output,
		RAMBudget:   newBudget,
		DeviceState: cloneMap(devSnap.State),
		Timestamp:   ts,
	}
	e.recentEvents = append(e.recentEvents, evt)
	if len(e.recentEvents) > 20 {
		e.recentEvents = e.recentEvents[len(e.recentEvents)-20:]
	}
	listeners := append([]func(ActionEvent){}, e.listeners...)
	e.mu.Unlock()

	for _, fn := range listeners {
		fn(evt)
	}

	return &ExecuteResult{
		ExecutionID:   execID,
		OK:            true,
		DeviceID:      req.DeviceID,
		ActionID:      req.ActionID,
		Label:         actCfg.Label,
		Tier:          actCfg.Tier,
		RAMCost:       actCfg.RAMCost,
		RAMBudget:     newBudget,
		CooldownUntil: cooldownUntil.UTC().Format(time.RFC3339),
		Output:        output,
		DeviceState:   devSnap.State,
		Device:        devSnap,
		Timestamp:     ts,
	}, nil
}

func (e *Engine) runHandler(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
	if e.demoMode || act.Handler == "simgrid" {
		return e.runSimGridOutput(deviceID, act), nil
	}

	e.mu.Lock()
	adapter, ok := e.adapters[act.Handler]
	e.mu.Unlock()
	if !ok {
		return "", fmt.Errorf("unsupported handler %q", act.Handler)
	}
	return adapter.Execute(ctx, deviceID, act, params)
}

func (e *Engine) runMediaHandler(ctx context.Context, args []string) (string, error) {
	verb := "toggle"
	if len(args) > 0 {
		verb = args[0]
	}
	if runtime.GOOS == "darwin" {
		switch verb {
		case "status":
			out, err := e.runner.Run(ctx, "osascript", "-e", `tell application "Music" to if it is running then return (player state as string) & " | " & (name of current track as string) else return "idle"`)
			if err != nil {
				return "Media player idle", nil
			}
			return out, nil
		case "toggle":
			out, err := e.runner.Run(ctx, "osascript", "-e", `tell application "Music" to playpause`)
			if err != nil {
				return "", fmt.Errorf("media toggle failed: %w", err)
			}
			if out == "" {
				return "Media playback toggled via osascript", nil
			}
			return out, nil
		case "mute":
			_, err := e.runner.Run(ctx, "osascript", "-e", `set volume with output muted`)
			if err != nil {
				return "", fmt.Errorf("media mute failed: %w", err)
			}
			return "System output muted via osascript", nil
		default:
			return "", fmt.Errorf("unsupported media verb %q", verb)
		}
	}
	// Linux MPRIS via playerctl
	switch verb {
	case "status":
		out, err := e.runner.Run(ctx, "playerctl", "status")
		if err != nil {
			return "MPRIS idle", nil
		}
		return out, nil
	case "toggle":
		_, err := e.runner.Run(ctx, "playerctl", "play-pause")
		if err != nil {
			return "", fmt.Errorf("playerctl play-pause failed: %w", err)
		}
		return "Media playback toggled via MPRIS", nil
	case "mute":
		_, err := e.runner.Run(ctx, "playerctl", "volume", "0")
		if err != nil {
			return "", fmt.Errorf("playerctl mute failed: %w", err)
		}
		return "Media muted via MPRIS", nil
	default:
		return "", fmt.Errorf("unsupported media verb %q", verb)
	}
}

func (e *Engine) runDisplayHandler(ctx context.Context, args []string) (string, error) {
	verb := "info"
	if len(args) > 0 {
		verb = args[0]
	}
	if runtime.GOOS == "darwin" {
		switch verb {
		case "info":
			out, err := e.runner.Run(ctx, "system_profiler", "SPDisplaysDataType", "-detailLevel", "mini")
			if err != nil {
				return "Display info unavailable", nil
			}
			if len(out) > 220 {
				out = out[:220] + "..."
			}
			return out, nil
		case "dim":
			_, err := e.runner.Run(ctx, "osascript", "-e", `tell application "System Events" to key code 145`)
			if err != nil {
				return "Display dim signal queued (accessibility permission required for brightness keys)", nil
			}
			return "Display brightness stepped down", nil
		default:
			return "", fmt.Errorf("unsupported display verb %q", verb)
		}
	}
	out, err := e.runner.Run(ctx, "xrandr", "--current")
	if err != nil {
		return "Display info unavailable on headless host", nil
	}
	if len(out) > 220 {
		out = out[:220] + "..."
	}
	return out, nil
}

func (e *Engine) runWebhookHandler(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
	body := map[string]any{
		"source":    "netdeck-bridge",
		"device_id": deviceID,
		"action_id": act.ID,
		"tier":      act.Tier,
		"params":    params,
		"timestamp": e.now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, act.WebhookURL, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if act.AuthTokenEnv != "" {
		if tok := strings.TrimSpace(os.Getenv(act.AuthTokenEnv)); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := e.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("webhook request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("webhook returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	return fmt.Sprintf("Webhook forwarded (HTTP %d)", resp.StatusCode), nil
}

func (e *Engine) runSpaceProHandler(ctx context.Context, args []string) (string, error) {
	if len(args) == 0 {
		args = []string{"doctor", "--json"}
	}
	out, err := e.runner.Run(ctx, "spacepro", args...)
	if err != nil {
		return "", fmt.Errorf("spacepro hook failed: %w", err)
	}
	if len(out) > 300 {
		out = out[:300] + "..."
	}
	if out == "" {
		return "spacepro command succeeded", nil
	}
	return out, nil
}

func (e *Engine) runShellHandler(ctx context.Context, act config.ActionConfig) (string, error) {
	// Strictly execute ONLY the static allowlisted command + args from YAML config.
	out, err := e.runner.Run(ctx, act.Command, act.Args...)
	if err != nil {
		return "", fmt.Errorf("allowlisted command %q failed: %w", act.Command, err)
	}
	if len(out) > 300 {
		out = out[:300] + "..."
	}
	if out == "" {
		return fmt.Sprintf("Executed allowlisted command %q", act.Command), nil
	}
	return out, nil
}

func (e *Engine) runSimGridOutput(deviceID string, act config.ActionConfig) string {
	switch act.ID {
	case "extract-telemetry":
		return fmt.Sprintf("SimGrid telemetry extracted from %s [NOMINAL]", deviceID)
	case "capture-snapshot":
		return fmt.Sprintf("SimGrid tactical snapshot latched from %s", deviceID)
	case "display-info":
		return "Primary Display: 5K Spatial Virtual Canvas @ 90Hz | Brightness active"
	case "trigger-dim":
		return fmt.Sprintf("SimGrid dim profile toggled on %s", deviceID)
	case "ping-spacepro":
		return "spacepro-cli: headset link READY | VST <10ms | WebSpatial M138"
	case "lock-terminal":
		return "Workstation terminal lock state toggled (Tier-3 confirmed)"
	case "inspect-media":
		return "Audio Bus: Spatial Lossless 48kHz | Track telemetry synced"
	case "media-toggle":
		return "Console playback state toggled (PLAY/PAUSE)"
	case "route-audio":
		return "Audio output routed to next spatial bus"
	case "mute-console":
		return "Console output mute state toggled (Tier-3 confirmed)"
	case "inspect-node":
		return "Smart node telemetry sampled: Zigbee/Matter link 98% SNR"
	case "toggle-light":
		return "Ambient lighting circuit power toggled"
	case "isolate-node":
		return fmt.Sprintf("Node %s isolation firewall toggled (Tier-3 confirmed)", deviceID)
	case "scan-feed":
		return "Optical uplink telemetry scan complete: 1 tracked silhouette"
	case "mark-frame":
		return "Optical timeline keyframe bookmarked"
	default:
		return fmt.Sprintf("SimGrid executed %s on %s", act.Label, deviceID)
	}
}

func (e *Engine) applyStateMutationLocked(rt *deviceRuntime, act config.ActionConfig, now time.Time) {
	rt.state["last_action"] = act.ID
	rt.state["last_action_at"] = now.UTC().Format(time.RFC3339)

	switch act.ID {
	case "capture-snapshot":
		cnt, _ := rt.state["snapshot_count"].(int)
		rt.state["snapshot_count"] = cnt + 1
		rt.state["last_snapshot_at"] = now.UTC().Format(time.RFC3339)
	case "trigger-dim":
		dimmed, _ := rt.state["dimmed"].(bool)
		dimmed = !dimmed
		rt.state["dimmed"] = dimmed
		if dimmed {
			rt.state["brightness"] = 25
			rt.state["active_profile"] = "mr-cinema-dim"
			rt.metrics["lux"] = 85
		} else {
			rt.state["brightness"] = 80
			rt.state["active_profile"] = "normal"
			rt.metrics["lux"] = 340
		}
	case "lock-terminal":
		locked, _ := rt.state["locked"].(bool)
		locked = !locked
		rt.state["locked"] = locked
		if locked {
			rt.status = "locked"
		} else {
			rt.status = "online"
		}
	case "media-toggle":
		playing, _ := rt.state["media_playing"].(bool)
		rt.state["media_playing"] = !playing
	case "route-audio":
		routes := []string{"Headset Spatial", "Studio Monitors", "USB-C DAC"}
		cur, _ := rt.state["audio_route"].(string)
		next := routes[0]
		for i, r := range routes {
			if r == cur {
				next = routes[(i+1)%len(routes)]
				break
			}
		}
		rt.state["audio_route"] = next
	case "mute-console":
		muted, _ := rt.state["muted"].(bool)
		rt.state["muted"] = !muted
		if !muted {
			rt.metrics["volume"] = 0
		} else {
			rt.metrics["volume"] = 72
		}
	case "toggle-light":
		power, _ := rt.state["power"].(string)
		if power == "off" {
			rt.state["power"] = "on"
			rt.state["brightness"] = 80
			rt.metrics["lux"] = 340
		} else {
			rt.state["power"] = "off"
			rt.state["brightness"] = 0
			rt.metrics["lux"] = 12
		}
	case "isolate-node":
		isolated, _ := rt.state["isolated"].(bool)
		isolated = !isolated
		rt.state["isolated"] = isolated
		if isolated {
			rt.status = "isolated"
		} else {
			rt.status = "online"
		}
	case "mark-frame":
		marks, _ := rt.state["bookmarks"].(int)
		rt.state["bookmarks"] = marks + 1
	}
}

func (e *Engine) rechargeRAMLocked(now time.Time) RamBudget {
	elapsed := now.Sub(e.ramUpdatedAt).Seconds()
	if elapsed > 0 {
		e.ramAvailable = math.Min(float64(e.cfg.RAMBudget.Max), e.ramAvailable+elapsed*e.cfg.RAMBudget.RechargePerSec)
		e.ramUpdatedAt = now
	}
	avail := math.Round(e.ramAvailable*100) / 100
	return RamBudget{
		Available:      avail,
		AvailableInt:   int(math.Floor(e.ramAvailable + 1e-9)),
		Max:            e.cfg.RAMBudget.Max,
		RechargePerSec: e.cfg.RAMBudget.RechargePerSec,
		UpdatedAt:      now.UTC().Format(time.RFC3339),
	}
}

func (e *Engine) snapshotDeviceLocked(rt *deviceRuntime, now time.Time) DeviceNode {
	actList := make([]ActionInfo, 0, len(rt.cfg.Actions))
	for _, a := range rt.cfg.Actions {
		var remMS int64
		if until, ok := e.cooldowns[rt.cfg.ID+":"+a.ID]; ok && until.After(now) {
			remMS = until.Sub(now).Milliseconds()
		}
		actList = append(actList, ActionInfo{
			ID:                  a.ID,
			Label:               a.Label,
			Description:         a.Description,
			Tier:                a.Tier,
			TierLabel:           config.TierLabel(a.Tier),
			RAMCost:             a.RAMCost,
			CooldownSec:         a.CooldownSec,
			CooldownRemainingMS: remMS,
			RequiresConfirm:     a.RequiresConfirm || a.Tier >= 3,
			Handler:             a.Handler,
		})
	}
	return DeviceNode{
		ID:             rt.cfg.ID,
		Name:           rt.cfg.Name,
		Kind:           rt.cfg.Kind,
		Subtitle:       rt.cfg.Subtitle,
		Status:         rt.status,
		SignalStrength: rt.signal,
		LatencyMS:      rt.latency,
		StreamURL:      fmt.Sprintf("/stream/%s.mjpeg", rt.cfg.ID),
		SnapshotURL:    fmt.Sprintf("/api/v1/devices/%s/snapshot.jpg", rt.cfg.ID),
		State:          cloneMap(rt.state),
		Metrics:        cloneMap(rt.metrics),
		Actions:        actList,
	}
}

// HostStateOverlay reads host-relevant demo state mutations (brightness, media playback) for telemetry sync.
func (e *Engine) HostStateOverlay() (brightness int, mediaPlaying bool, muted bool, locked bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	brightness = 80
	mediaPlaying = true
	if ws, ok := e.devices["workstation-mac"]; ok {
		if b, ok := ws.state["brightness"].(int); ok {
			brightness = b
		}
		if l, ok := ws.state["locked"].(bool); ok {
			locked = l
		}
	}
	if cd, ok := e.devices["console-deck"]; ok {
		if mp, ok := cd.state["media_playing"].(bool); ok {
			mediaPlaying = mp
		}
		if m, ok := cd.state["muted"].(bool); ok {
			muted = m
		}
	}
	return brightness, mediaPlaying, muted, locked
}

func defaultSignalForKind(kind string) int {
	switch kind {
	case "workstation":
		return 98
	case "media":
		return 94
	case "smart_node":
		return 91
	case "camera":
		return 89
	default:
		return 90
	}
}

func defaultLatencyForKind(kind string) int {
	switch kind {
	case "workstation":
		return 3
	case "media":
		return 5
	case "smart_node":
		return 11
	case "camera":
		return 8
	default:
		return 6
	}
}

func defaultStateForKind(kind string) map[string]any {
	switch kind {
	case "workstation":
		return map[string]any{
			"dimmed":         false,
			"locked":         false,
			"isolated":       false,
			"brightness":     80,
			"active_profile": "normal",
			"snapshot_count": 0,
		}
	case "media":
		return map[string]any{
			"media_playing": true,
			"muted":         false,
			"audio_route":   "Headset Spatial",
			"active_track":  "Neon Grid // Signal 04",
		}
	case "smart_node":
		return map[string]any{
			"power":          "on",
			"dimmed":         false,
			"isolated":       false,
			"brightness":     80,
			"active_profile": "normal",
		}
	case "camera":
		return map[string]any{
			"recording":      true,
			"isolated":       false,
			"bookmarks":      0,
			"snapshot_count": 0,
		}
	default:
		return map[string]any{"power": "on", "isolated": false}
	}
}

func defaultMetricsForKind(kind string) map[string]any {
	switch kind {
	case "workstation":
		return map[string]any{"cpu_percent": 28.4, "ram_percent": 58.2, "temp_c": 51.0}
	case "media":
		return map[string]any{"volume": 72, "bitrate_kbps": 1411, "sample_hz": 48000}
	case "smart_node":
		return map[string]any{"lux": 340, "watts": 14.2, "temp_c": 23.4}
	case "camera":
		return map[string]any{"fps": 30, "targets": 1, "snr_db": 41.5}
	default:
		return map[string]any{}
	}
}

func cloneMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = v
	}
	return out
}

func newExecutionID() string {
	buf := make([]byte, 8)
	_, _ = rand.Read(buf)
	return "exec_" + hex.EncodeToString(buf)
}
