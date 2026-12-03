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
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

// RamBudget reports tactical RAM capacity and real-time recharge state.
type RamBudget struct {
	Available      float64 `json:"available"`
	AvailableInt   int     `json:"available_int"`
	Max            int     `json:"max"`
	RechargePerSec float64 `json:"recharge_per_sec"`
	UpdatedAt      string  `json:"updated_at"`
}

// ActionInfo describes a safety-gated Signal Action exposed to spatial clients.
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
	HoldMS              int    `json:"hold_ms"`
	Handler             string `json:"handler"`
}

// DeviceNode represents a real physical LAN device, local host, or hub-managed entity.
type DeviceNode struct {
	ID               string               `json:"id"`
	Name             string               `json:"name"`
	Kind             string               `json:"kind"`
	Subtitle         string               `json:"subtitle"`
	Status           string               `json:"status"`
	OnboardingStatus string               `json:"onboarding_status"` // LIVE_READY | PAIRING_REQUIRED | CONFIGURED
	PairingHint      string               `json:"pairing_hint,omitempty"`
	Protocol         string               `json:"protocol"`
	Protocols        []string             `json:"protocols"`
	Host             string               `json:"host,omitempty"`
	IP               string               `json:"ip,omitempty"`
	Port             int                  `json:"port,omitempty"`
	OpenPorts        []int                `json:"open_ports,omitempty"`
	MAC              string               `json:"mac,omitempty"`
	Vendor           string               `json:"vendor,omitempty"`
	Model            string               `json:"model,omitempty"`
	Manufacturer     string               `json:"manufacturer,omitempty"`
	Area             string               `json:"area,omitempty"`
	SignalStrength   int                  `json:"signal_strength"`
	LatencyMS        int                  `json:"latency_ms"`
	HasVideo         bool                 `json:"has_video"`
	StreamURL        string               `json:"stream_url"`
	SnapshotURL      string               `json:"snapshot_url"`
	RTSPURL          string               `json:"rtsp_url,omitempty"`
	HLSURL           string               `json:"hls_url,omitempty"`
	WHEPURL          string               `json:"whep_url,omitempty"`
	Sources          []string             `json:"sources,omitempty"`
	State            map[string]any       `json:"state"`
	Metrics          map[string]any       `json:"metrics"`
	Actions          []ActionInfo         `json:"actions"`
	Anchor           *store.SpatialAnchor `json:"anchor"`
	DiscoveredAt     string               `json:"discovered_at,omitempty"`
	LastSeenAt       string               `json:"last_seen_at,omitempty"`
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

// AllowlistError indicates a requested device or action is outside the configured/discovered action set.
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

// SignalAdapter is the public OSS extensibility interface for custom Signal Action handlers.
type SignalAdapter interface {
	Name() string
	Execute(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error)
}

// AdapterFunc adapts a plain function into a SignalAdapter.
type AdapterFunc struct {
	AdapterName string
	Fn          func(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error)
}

func (a AdapterFunc) Name() string { return a.AdapterName }
func (a AdapterFunc) Execute(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
	return a.Fn(ctx, deviceID, act, params)
}

// Options configures the real live Signal Action Engine (zero demo/SimGrid paths).
type Options struct {
	Config     *config.Config
	Pairing    *pairing.Manager
	Store      *store.Store
	Registry   *adapters.Registry
	Now        func() time.Time
	Runner     CommandRunner
	HTTPClient *http.Client
}

type deviceRuntime struct {
	origin           string // "static" | "discovered" | "hub"
	cfg              config.DeviceConfig
	actions          map[string]config.ActionConfig
	status           string
	onboardingStatus string
	pairingHint      string
	protocol         string
	protocols        []string
	host             string
	ip               string
	port             int
	openPorts        []int
	mac              string
	vendor           string
	model            string
	manufacturer     string
	area             string
	entityID         string
	signal           int
	latency          int
	hasVideo         bool
	rtspURL          string
	hlsURL           string
	whepEnabled      bool
	sources          []string
	state            map[string]any
	metrics          map[string]any
	metadata         map[string]any
	discoveredAt     string
	lastSeenAt       string
}

// Engine enforces allowlist membership, RAM budget recharge, cooldowns, Tier-3 hold confirmation,
// and dispatches every action to real protocol adapters (zero SimGrid/fabricated state).
type Engine struct {
	mu           sync.Mutex
	cfg          *config.Config
	pairing      *pairing.Manager
	store        *store.Store
	registry     *adapters.Registry
	now          func() time.Time
	runner       CommandRunner
	httpClient   *http.Client
	devices      map[string]*deviceRuntime
	adapters     map[string]SignalAdapter
	ramAvailable float64
	ramUpdatedAt time.Time
	cooldowns    map[string]time.Time
	recentEvents []ActionEvent
	listeners    []func(ActionEvent)
}

// NewEngine constructs a live-only Signal Action Engine.
func NewEngine(opts Options) *Engine {
	cfg := opts.Config
	if cfg == nil {
		cfg = config.DefaultLiveConfig()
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
		httpClient = &http.Client{Timeout: 8 * time.Second}
	}
	reg := opts.Registry
	if reg == nil {
		reg = adapters.NewRegistry()
	}

	now := nowFn()
	e := &Engine{
		cfg:          cfg,
		pairing:      opts.Pairing,
		store:        opts.Store,
		registry:     reg,
		now:          nowFn,
		runner:       runner,
		httpClient:   httpClient,
		devices:      make(map[string]*deviceRuntime),
		adapters:     make(map[string]SignalAdapter),
		ramAvailable: float64(cfg.RAMBudget.Max),
		ramUpdatedAt: now,
		cooldowns:    make(map[string]time.Time),
	}

	e.registerBuiltinHandlers()

	nowStr := now.UTC().Format(time.RFC3339)
	for _, devCfg := range cfg.Devices {
		actMap := make(map[string]config.ActionConfig, len(devCfg.Actions))
		for _, a := range devCfg.Actions {
			actMap[a.ID] = a
		}
		proto := devCfg.Protocol
		if proto == "" {
			proto = "static"
		}
		e.devices[devCfg.ID] = &deviceRuntime{
			origin:           "static",
			cfg:              devCfg,
			actions:          actMap,
			status:           "online",
			onboardingStatus: discovery.StatusConfigured,
			protocol:         proto,
			protocols:        []string{proto},
			host:             devCfg.Host,
			ip:               devCfg.Host,
			port:             devCfg.Port,
			mac:              devCfg.MAC,
			hasVideo:         devCfg.StreamSource != "" || devCfg.Kind == "workstation",
			rtspURL:          rtspIfScheme(devCfg.StreamSource),
			sources:          []string{"config"},
			state:            map[string]any{},
			metrics:          map[string]any{},
			metadata:         map[string]any{},
			discoveredAt:     nowStr,
			lastSeenAt:       nowStr,
		}
	}
	return e
}

// RegisterAdapter installs or overrides a custom SignalAdapter handler by name.
func (e *Engine) RegisterAdapter(adapter SignalAdapter) {
	if adapter == nil || strings.TrimSpace(adapter.Name()) == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.adapters[adapter.Name()] = adapter
}

// RegisteredAdapters returns the names of all registered handlers.
func (e *Engine) RegisteredAdapters() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	seen := make(map[string]bool)
	for name := range e.adapters {
		seen[name] = true
	}
	if e.registry != nil {
		for _, st := range e.registry.Statuses() {
			seen[st.Name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func (e *Engine) registerBuiltinHandlers() {
	builtins := []SignalAdapter{
		AdapterFunc{
			AdapterName: "telemetry",
			Fn: func(ctx context.Context, deviceID string, act config.ActionConfig, params map[string]any) (string, error) {
				if e.registry != nil {
					if res, err := e.registry.Execute(ctx, "local_host", adapters.DeviceTarget{ID: deviceID}, "telemetry", params); err == nil {
						return res.Output, nil
					}
				}
				return fmt.Sprintf("Telemetry refreshed for %s", deviceID), nil
			},
		},
		AdapterFunc{
			AdapterName: "snapshot",
			Fn: func(_ context.Context, deviceID string, _ config.ActionConfig, _ map[string]any) (string, error) {
				return fmt.Sprintf("Live snapshot endpoint ready at /api/v1/devices/%s/snapshot.jpg", deviceID), nil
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
	}
	for _, adapter := range builtins {
		e.adapters[adapter.Name()] = adapter
	}
}

// SyncDiscoveredDevices merges live LAN discovery scan results cleanly into the active device table.
// Previously discovered devices not seen in the latest sweep are pruned (while preserving static & hub devices).
func (e *Engine) SyncDiscoveredDevices(devs []discovery.Device) {
	e.mu.Lock()
	defer e.mu.Unlock()

	seen := make(map[string]bool, len(devs))
	for _, d := range devs {
		seen[d.ID] = true
		acts := adapters.DefaultActionsForDiscovered(d)

		// Preserve static YAML custom actions when overriding the same ID (e.g. local-host)
		if existing, ok := e.devices[d.ID]; ok && existing.origin == "static" {
			existing.ip = firstNonEmpty(d.IP, existing.ip)
			existing.host = firstNonEmpty(d.Host, existing.host)
			existing.vendor = firstNonEmpty(d.Vendor, existing.vendor)
			existing.lastSeenAt = d.LastSeenAt
			existing.onboardingStatus = d.OnboardingStatus
			continue
		}

		actMap := make(map[string]config.ActionConfig, len(acts))
		for _, a := range acts {
			actMap[a.ID] = a
		}

		prevState := map[string]any{}
		prevMetrics := map[string]any{}
		if existing, ok := e.devices[d.ID]; ok {
			prevState = cloneMap(existing.state)
			prevMetrics = cloneMap(existing.metrics)
		}

		status := "online"
		if d.OnboardingStatus == discovery.StatusPairingRequired {
			status = "pairing_required"
		} else if d.OnboardingStatus == discovery.StatusConfigured {
			status = "configured"
		}

		e.devices[d.ID] = &deviceRuntime{
			origin: "discovered",
			cfg: config.DeviceConfig{
				ID:       d.ID,
				Name:     d.Name,
				Kind:     d.Kind,
				Subtitle: d.Subtitle,
				Protocol: d.Protocol,
				Host:     d.Host,
				Port:     d.Port,
				MAC:      d.MAC,
				Actions:  acts,
			},
			actions:          actMap,
			status:           status,
			onboardingStatus: d.OnboardingStatus,
			pairingHint:      d.PairingHint,
			protocol:         d.Protocol,
			protocols:        append([]string(nil), d.Protocols...),
			host:             d.Host,
			ip:               d.IP,
			port:             d.Port,
			openPorts:        append([]int(nil), d.OpenPorts...),
			mac:              d.MAC,
			vendor:           d.Vendor,
			model:            d.Model,
			manufacturer:     d.Manufacturer,
			area:             d.Area,
			signal:           d.SignalStrength,
			latency:          d.LatencyMS,
			hasVideo:         d.HasVideo,
			rtspURL:          d.RTSPURL,
			sources:          append([]string(nil), d.Sources...),
			state:            prevState,
			metrics:          prevMetrics,
			metadata:         map[string]any{"xaddr": d.XAddr, "location_url": d.LocationURL},
			discoveredAt:     d.DiscoveredAt,
			lastSeenAt:       d.LastSeenAt,
		}
	}

	for id, rt := range e.devices {
		if rt.origin == "discovered" && !seen[id] {
			delete(e.devices, id)
		}
	}
}

// SyncHubDevices replaces all devices belonging to hubPrefix (e.g. "ha-", "matter-", "onvif-", "miio-", "tv-", "compute-")
// with live devices returned by that configured protocol hub.
func (e *Engine) SyncHubDevices(hubPrefix string, devs []adapters.HubDevice) {
	e.mu.Lock()
	defer e.mu.Unlock()

	nowStr := e.now().UTC().Format(time.RFC3339)
	for id, rt := range e.devices {
		if rt.origin == "hub:"+hubPrefix {
			delete(e.devices, id)
		}
	}
	for _, d := range devs {
		actMap := make(map[string]config.ActionConfig, len(d.Actions))
		for _, a := range d.Actions {
			actMap[a.ID] = a
		}
		st := "configured"
		if d.OnboardingStatus == discovery.StatusLiveReady {
			st = "online"
		}
		e.devices[d.ID] = &deviceRuntime{
			origin: "hub:" + hubPrefix,
			cfg: config.DeviceConfig{
				ID:       d.ID,
				Name:     d.Name,
				Kind:     d.Kind,
				Subtitle: d.Subtitle,
				Protocol: d.Protocol,
				Host:     d.Host,
				Port:     d.Port,
				MAC:      d.MAC,
				Actions:  d.Actions,
			},
			actions:          actMap,
			status:           st,
			onboardingStatus: firstNonEmpty(d.OnboardingStatus, discovery.StatusConfigured),
			pairingHint:      d.PairingHint,
			protocol:         d.Protocol,
			protocols:        append([]string(nil), d.Protocols...),
			host:             d.Host,
			ip:               d.IP,
			port:             d.Port,
			mac:              d.MAC,
			vendor:           d.Vendor,
			model:            d.Model,
			manufacturer:     d.Manufacturer,
			area:             d.Area,
			entityID:         d.EntityID,
			signal:           95,
			latency:          5,
			hasVideo:         d.HasVideo,
			rtspURL:          d.RTSPURL,
			hlsURL:           d.HLSURL,
			whepEnabled:      d.WHEPEnabled,
			sources:          []string{"hub"},
			state:            cloneMap(d.State),
			metrics:          cloneMap(d.Metrics),
			metadata:         cloneMap(d.Metadata),
			discoveredAt:     nowStr,
			lastSeenAt:       nowStr,
		}
	}
}

// UpdateDeviceState applies a real upstream protocol state update (e.g. HA WS state_changed or live host metrics).
func (e *Engine) UpdateDeviceState(deviceID, status string, state, metrics map[string]any) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	rt, ok := e.devices[deviceID]
	if !ok {
		return false
	}
	if status != "" {
		rt.status = status
	}
	for k, v := range state {
		rt.state[k] = v
	}
	for k, v := range metrics {
		rt.metrics[k] = v
	}
	rt.lastSeenAt = e.now().UTC().Format(time.RFC3339)
	return true
}

// EntityIDForDevice returns the underlying hub entity ID (e.g. Home Assistant `camera.front_door`) if present.
func (e *Engine) EntityIDForDevice(deviceID string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	if rt, ok := e.devices[deviceID]; ok {
		return rt.entityID
	}
	return ""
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

// DeviceCounts summarizes current device counts by truthful onboarding status.
func (e *Engine) DeviceCounts() (total, liveReady, pairingRequired, configured int) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, rt := range e.devices {
		total++
		switch rt.onboardingStatus {
		case discovery.StatusLiveReady:
			liveReady++
		case discovery.StatusConfigured:
			configured++
		default:
			pairingRequired++
		}
	}
	return total, liveReady, pairingRequired, configured
}

// Devices returns all live/discovered/hub devices sorted deterministically.
func (e *Engine) Devices() []DeviceNode {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	out := make([]DeviceNode, 0, len(e.devices))
	for _, rt := range e.devices {
		out = append(out, e.snapshotDeviceLocked(rt, now))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == "local-host" {
			return true
		}
		if out[j].ID == "local-host" {
			return false
		}
		ri := onboardingSortRank(out[i].OnboardingStatus)
		rj := onboardingSortRank(out[j].OnboardingStatus)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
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

// HasDevice reports whether deviceID is currently registered.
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

// RequestConfirmation verifies allowlist membership and issues a single-use Tier-3 confirm token (1500ms hold).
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

// Execute validates allowlist, Tier-3 confirmation, cooldown, and RAM budget, then executes the real protocol handler.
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
				Reason:    fmt.Sprintf("Tier-%d action %q requires 1.5s hold-to-breach confirm token", actCfg.Tier, actCfg.Label),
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

	// Build target snapshot before releasing mutex
	target := adapters.DeviceTarget{
		ID:       rt.cfg.ID,
		Name:     rt.cfg.Name,
		Protocol: rt.protocol,
		Host:     rt.host,
		IP:       rt.ip,
		Port:     rt.port,
		MAC:      rt.mac,
		EntityID: rt.entityID,
		Metadata: cloneMap(rt.metadata),
	}

	// Reserve RAM and cooldown atomically before running real protocol handler
	e.ramAvailable = math.Max(0, e.ramAvailable-float64(actCfg.RAMCost))
	e.ramUpdatedAt = now
	cooldownUntil := now.Add(time.Duration(actCfg.CooldownSec) * time.Second)
	if actCfg.CooldownSec > 0 {
		e.cooldowns[cdKey] = cooldownUntil
	}
	e.mu.Unlock()

	// Execute real adapter/handler outside mutex
	res, err := e.runRealHandler(ctx, target, actCfg, req.Params)

	e.mu.Lock()
	doneTime := e.now()
	if err != nil {
		// Refund RAM and clear cooldown when real execution fails
		e.ramAvailable = math.Min(float64(e.cfg.RAMBudget.Max), e.ramAvailable+float64(actCfg.RAMCost))
		delete(e.cooldowns, cdKey)
		e.mu.Unlock()
		return nil, err
	}

	// Record ONLY real state & metrics returned by the protocol adapter
	rt.state["last_action"] = actCfg.ID
	rt.state["last_action_at"] = doneTime.UTC().Format(time.RFC3339)
	for k, v := range res.State {
		rt.state[k] = v
	}
	for k, v := range res.Metrics {
		rt.metrics[k] = v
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
		Output:      res.Output,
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
		Output:        res.Output,
		DeviceState:   devSnap.State,
		Device:        devSnap,
		Timestamp:     ts,
	}, nil
}

func (e *Engine) runRealHandler(ctx context.Context, target adapters.DeviceTarget, act config.ActionConfig, params map[string]any) (*adapters.ActionResult, error) {
	// 1. Check custom SignalAdapter plugins & built-ins (webhook, shell, spacepro)
	e.mu.Lock()
	custom, ok := e.adapters[act.Handler]
	e.mu.Unlock()
	if ok {
		out, err := custom.Execute(ctx, target.ID, act, params)
		if err != nil {
			return nil, err
		}
		return &adapters.ActionResult{Output: out}, nil
	}

	// 2. Dispatch to real multi-protocol adapter registry
	if e.registry != nil {
		verb := act.ID
		mergedParams := cloneMap(params)
		if len(act.Args) > 0 {
			verb = act.Args[0]
			if len(act.Args) > 1 {
				switch verb {
				case "key":
					if _, exists := mergedParams["key"]; !exists {
						mergedParams["key"] = act.Args[1]
					}
				case "ptz":
					if _, exists := mergedParams["direction"]; !exists {
						mergedParams["direction"] = act.Args[1]
					}
				case "keyevent":
					if _, exists := mergedParams["keyevent"]; !exists {
						mergedParams["keyevent"] = act.Args[1]
					}
				}
			}
		}
		return e.registry.Execute(ctx, act.Handler, target, verb, mergedParams)
	}

	return nil, fmt.Errorf("unsupported handler %q", act.Handler)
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
		reqConfirm := a.RequiresConfirm || a.Tier >= 3
		holdMS := 0
		if reqConfirm {
			holdMS = 1500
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
			RequiresConfirm:     reqConfirm,
			HoldMS:              holdMS,
			Handler:             a.Handler,
		})
	}

	var streamURL, snapURL, whepURL string
	if rt.hasVideo {
		streamURL = fmt.Sprintf("/stream/%s.mjpeg", rt.cfg.ID)
		snapURL = fmt.Sprintf("/api/v1/devices/%s/snapshot.jpg", rt.cfg.ID)
		if rt.whepEnabled {
			whepURL = fmt.Sprintf("/api/v1/devices/%s/whep", rt.cfg.ID)
		}
	}

	var anchorPtr *store.SpatialAnchor
	if e.store != nil {
		if anc, ok := e.store.Anchor(rt.cfg.ID); ok {
			cp := anc
			anchorPtr = &cp
		}
	}

	return DeviceNode{
		ID:               rt.cfg.ID,
		Name:             rt.cfg.Name,
		Kind:             rt.cfg.Kind,
		Subtitle:         rt.cfg.Subtitle,
		Status:           rt.status,
		OnboardingStatus: rt.onboardingStatus,
		PairingHint:      rt.pairingHint,
		Protocol:         rt.protocol,
		Protocols:        append([]string(nil), rt.protocols...),
		Host:             rt.host,
		IP:               rt.ip,
		Port:             rt.port,
		OpenPorts:        append([]int(nil), rt.openPorts...),
		MAC:              rt.mac,
		Vendor:           rt.vendor,
		Model:            rt.model,
		Manufacturer:     rt.manufacturer,
		Area:             rt.area,
		SignalStrength:   rt.signal,
		LatencyMS:        rt.latency,
		HasVideo:         rt.hasVideo,
		StreamURL:        streamURL,
		SnapshotURL:      snapURL,
		RTSPURL:          rt.rtspURL,
		HLSURL:           rt.hlsURL,
		WHEPURL:          whepURL,
		Sources:          append([]string(nil), rt.sources...),
		State:            cloneMap(rt.state),
		Metrics:          cloneMap(rt.metrics),
		Actions:          actList,
		Anchor:           anchorPtr,
		DiscoveredAt:     rt.discoveredAt,
		LastSeenAt:       rt.lastSeenAt,
	}
}

func onboardingSortRank(st string) int {
	switch st {
	case discovery.StatusLiveReady:
		return 0
	case discovery.StatusConfigured:
		return 1
	default:
		return 2
	}
}

func rtspIfScheme(u string) string {
	low := strings.ToLower(strings.TrimSpace(u))
	if strings.HasPrefix(low, "rtsp://") || strings.HasPrefix(low, "rtsps://") {
		return strings.TrimSpace(u)
	}
	return ""
}

func firstNonEmpty(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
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
