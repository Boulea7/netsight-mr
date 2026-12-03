package adapters

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
)

// DeviceTarget identifies a physical or hub-managed device targeted by an Adapter action.
type DeviceTarget struct {
	ID       string
	Name     string
	Protocol string
	Host     string
	IP       string
	Port     int
	MAC      string
	EntityID string         // e.g. Home Assistant entity_id, Matter node_id, ONVIF profile token
	Metadata map[string]any // protocol-specific attributes (xaddr, did, token refs, etc.)
}

// ActionResult carries real output and observed state/metrics returned by an adapter execution.
type ActionResult struct {
	Output  string
	State   map[string]any
	Metrics map[string]any
}

// AdapterStatus reports the live runtime health of an adapter or hub connection.
type AdapterStatus struct {
	Name        string `json:"name"`
	Configured  bool   `json:"configured"`
	Connected   bool   `json:"connected"`
	Endpoint    string `json:"endpoint,omitempty"`
	DeviceCount int    `json:"device_count"`
	Error       string `json:"error,omitempty"`
}

// HubDevice describes a concrete device imported from a configured protocol hub
// (e.g. Home Assistant entity, Matter node, paired ONVIF camera, paired MiIO device).
type HubDevice struct {
	ID               string
	Name             string
	Kind             string
	Subtitle         string
	Protocol         string
	Protocols        []string
	OnboardingStatus string
	PairingHint      string
	Host             string
	IP               string
	Port             int
	MAC              string
	Vendor           string
	Model            string
	Manufacturer     string
	Area             string
	EntityID         string
	HasVideo         bool
	RTSPURL          string
	SnapshotURL      string
	WHEPEnabled      bool
	HLSURL           string
	State            map[string]any
	Metrics          map[string]any
	Metadata         map[string]any
	Actions          []config.ActionConfig
}

// StateChangeEvent notifies the bridge hub whenever a real upstream protocol
// (such as Home Assistant WS state_changed or Matter events) pushes a live update.
type StateChangeEvent struct {
	DeviceID string         `json:"device_id"`
	Protocol string         `json:"protocol"`
	Status   string         `json:"status,omitempty"`
	State    map[string]any `json:"state,omitempty"`
	Metrics  map[string]any `json:"metrics,omitempty"`
}

// Adapter is the clean interface implemented by every real protocol adapter in bridge/internal/adapters/.
type Adapter interface {
	Name() string
	Protocols() []string
	Status() AdapterStatus
	Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error)
}

// Registry holds all active protocol adapters and routes executions by protocol/handler name.
type Registry struct {
	mu       sync.RWMutex
	adapters map[string]Adapter
	byProto  map[string]Adapter
}

// NewRegistry constructs an empty Adapter registry.
func NewRegistry() *Registry {
	return &Registry{
		adapters: make(map[string]Adapter),
		byProto:  make(map[string]Adapter),
	}
}

// Register adds an Adapter and indexes all protocols it handles.
func (r *Registry) Register(a Adapter) {
	if a == nil || strings.TrimSpace(a.Name()) == "" {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.adapters[strings.ToLower(a.Name())] = a
	for _, p := range a.Protocols() {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			r.byProto[p] = a
		}
	}
}

// Get returns the adapter registered under name or protocol.
func (r *Registry) Get(nameOrProto string) (Adapter, bool) {
	key := strings.ToLower(strings.TrimSpace(nameOrProto))
	r.mu.RLock()
	defer r.mu.RUnlock()
	if a, ok := r.adapters[key]; ok {
		return a, true
	}
	a, ok := r.byProto[key]
	return a, ok
}

// Execute dispatches a real protocol action to the matching Adapter.
func (r *Registry) Execute(ctx context.Context, handler string, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	a, ok := r.Get(handler)
	if !ok && target.Protocol != "" {
		a, ok = r.Get(target.Protocol)
	}
	if !ok {
		return nil, fmt.Errorf("no real protocol adapter registered for handler %q (protocol %q)", handler, target.Protocol)
	}
	return a.Execute(ctx, target, action, params)
}

// Statuses returns sorted live status entries for all registered adapters.
func (r *Registry) Statuses() []AdapterStatus {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]AdapterStatus, 0, len(r.adapters))
	for _, a := range r.adapters {
		out = append(out, a.Status())
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// DefaultActionsForDiscovered builds truthful, safety-gated Signal Actions for a discovered LAN device
// based on its real detected protocol(s). Destructive/physical actions ALWAYS require Tier-3 confirmation.
func DefaultActionsForDiscovered(d discovery.Device) []config.ActionConfig {
	switch d.Protocol {
	case "local_host":
		return []config.ActionConfig{
			{
				ID:          "host-telemetry",
				Label:       "Refresh Telemetry",
				Description: "Sample live CPU, RAM, GPU, displays, and CoreAudio sensors",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 2,
				Handler:     "local_host",
				Args:        []string{"telemetry"},
			},
			{
				ID:          "display-info",
				Label:       "Display & DDC Info",
				Description: "Inspect connected monitors and DDC/CI capabilities",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "local_host",
				Args:        []string{"display_info"},
			},
			{
				ID:          "ddc-brightness",
				Label:       "Set Monitor Brightness",
				Description: "Adjust external monitor luminance via m1ddc/ddcutil",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 3,
				Handler:     "local_host",
				Args:        []string{"ddc_brightness"},
			},
			{
				ID:          "media-toggle",
				Label:       "Toggle Media",
				Description: "Play or pause active host media playback",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "local_host",
				Args:        []string{"media_toggle"},
			},
			{
				ID:          "audio-mute",
				Label:       "Toggle Mute",
				Description: "Toggle host CoreAudio output mute",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "local_host",
				Args:        []string{"mute_toggle"},
			},
			{
				ID:              "lock-screen",
				Label:           "Lock Workstation",
				Description:     "Put workstation display to sleep / lock (Hold 1.5s to confirm)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     10,
				RequiresConfirm: true,
				Handler:         "local_host",
				Args:            []string{"lock_screen"},
			},
		}
	case "chromecast":
		return []config.ActionConfig{
			{
				ID:          "cast-status",
				Label:       "Inspect Cast",
				Description: "Query CastV2 receiver volume, app, and media state",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 2,
				Handler:     "chromecast",
				Args:        []string{"status"},
			},
			{
				ID:          "cast-play-pause",
				Label:       "Play / Pause",
				Description: "Toggle active CastV2 media session playback",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "chromecast",
				Args:        []string{"toggle"},
			},
			{
				ID:          "cast-volume-up",
				Label:       "Volume +10%",
				Description: "Raise Cast receiver volume via CastV2 SET_VOLUME",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "chromecast",
				Args:        []string{"volume_up"},
			},
			{
				ID:          "cast-volume-down",
				Label:       "Volume -10%",
				Description: "Lower Cast receiver volume via CastV2 SET_VOLUME",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "chromecast",
				Args:        []string{"volume_down"},
			},
			{
				ID:          "cast-mute",
				Label:       "Toggle Mute",
				Description: "Toggle Cast receiver mute via CastV2 SET_VOLUME",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "chromecast",
				Args:        []string{"mute_toggle"},
			},
			{
				ID:              "cast-stop",
				Label:           "Stop Session",
				Description:     "Stop active Cast application session (Hold 1.5s to confirm)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     5,
				RequiresConfirm: true,
				Handler:         "chromecast",
				Args:            []string{"stop"},
			},
		}
	case "airplay":
		return []config.ActionConfig{
			{
				ID:          "airplay-info",
				Label:       "Probe AirPlay",
				Description: "Query live AirPlay receiver /info metadata and capabilities",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "airplay",
				Args:        []string{"info"},
			},
			{
				ID:          "airplay-play-pause",
				Label:       "Play / Pause",
				Description: "Send AirPlay playback toggle command when authorized",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "airplay",
				Args:        []string{"toggle"},
			},
		}
	case "webos":
		return []config.ActionConfig{
			{
				ID:          "webos-volume",
				Label:       "Inspect Audio",
				Description: "Read LG webOS TV volume and foreground app via SSAP",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 2,
				Handler:     "webos",
				Args:        []string{"status"},
			},
			{
				ID:          "webos-toast",
				Label:       "Send HUD Toast",
				Description: "Display an on-screen NetSight toast notification on LG webOS TV",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 3,
				Handler:     "webos",
				Args:        []string{"toast"},
			},
			{
				ID:          "webos-mute",
				Label:       "Toggle Mute",
				Description: "Toggle LG webOS TV audio mute",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "webos",
				Args:        []string{"mute_toggle"},
			},
			{
				ID:          "webos-launch",
				Label:       "Launch App",
				Description: "Launch an app ID on LG webOS TV",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 3,
				Handler:     "webos",
				Args:        []string{"launch"},
			},
			{
				ID:              "webos-power-off",
				Label:           "Power Off TV",
				Description:     "Turn off LG webOS TV via ssap://system/turnOff (Hold 1.5s)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     10,
				RequiresConfirm: true,
				Handler:         "webos",
				Args:            []string{"power_off"},
			},
		}
	case "tizen":
		return []config.ActionConfig{
			{
				ID:          "tizen-info",
				Label:       "Inspect TV",
				Description: "Query Samsung Tizen REST /api/v2/ device metadata",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "tizen",
				Args:        []string{"info"},
			},
			{
				ID:          "tizen-mute",
				Label:       "Mute TV",
				Description: "Send KEY_MUTE over Samsung Tizen remote WebSocket",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "tizen",
				Args:        []string{"key", "KEY_MUTE"},
			},
			{
				ID:          "tizen-vol-up",
				Label:       "Volume Up",
				Description: "Send KEY_VOLUP over Samsung Tizen remote WebSocket",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 1,
				Handler:     "tizen",
				Args:        []string{"key", "KEY_VOLUP"},
			},
			{
				ID:              "tizen-power",
				Label:           "Power Toggle",
				Description:     "Send KEY_POWER to Samsung Tizen TV (Hold 1.5s to confirm)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     10,
				RequiresConfirm: true,
				Handler:         "tizen",
				Args:            []string{"key", "KEY_POWER"},
			},
		}
	case "onvif", "rtsp":
		return []config.ActionConfig{
			{
				ID:          "onvif-info",
				Label:       "Inspect Camera",
				Description: "Query ONVIF profiles, RTSP URI, and clock-synced status",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "onvif",
				Args:        []string{"info"},
			},
			{
				ID:          "ptz-left",
				Label:       "PTZ Pan Left",
				Description: "ONVIF ContinuousMove pan left then Stop",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "onvif",
				Args:        []string{"ptz", "left"},
			},
			{
				ID:          "ptz-right",
				Label:       "PTZ Pan Right",
				Description: "ONVIF ContinuousMove pan right then Stop",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "onvif",
				Args:        []string{"ptz", "right"},
			},
			{
				ID:          "ptz-stop",
				Label:       "PTZ Stop",
				Description: "Stop ONVIF camera PTZ movement immediately",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 1,
				Handler:     "onvif",
				Args:        []string{"ptz_stop"},
			},
		}
	case "miio":
		return []config.ActionConfig{
			{
				ID:          "miio-info",
				Label:       "Inspect MiIO",
				Description: "Query miIO.info firmware/model over UDP 54321 AES-128-CBC",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "miio",
				Args:        []string{"info"},
			},
			{
				ID:          "miio-get-prop",
				Label:       "Read MIoT Property",
				Description: "Call MIoT-Spec-V2 get_properties (siid/piid)",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 2,
				Handler:     "miio",
				Args:        []string{"get_properties"},
			},
			{
				ID:          "miio-set-prop",
				Label:       "Toggle / Set MIoT",
				Description: "Call MIoT-Spec-V2 set_properties (power/brightness)",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 2,
				Handler:     "miio",
				Args:        []string{"set_properties"},
			},
		}
	case "ssh":
		acts := []config.ActionConfig{
			{
				ID:          "ssh-sysinfo",
				Label:       "Inspect Host",
				Description: "Read remote uptime, CPU load, and memory via SSH_AUTH_SOCK",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "ssh",
				Args:        []string{"sysinfo"},
			},
			{
				ID:          "ssh-docker",
				Label:       "Docker Containers",
				Description: "List running Docker containers over SSH",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 4,
				Handler:     "ssh",
				Args:        []string{"docker_ps"},
			},
			{
				ID:              "ssh-exec",
				Label:           "Run Controlled Command",
				Description:     "Run a read-safe or user-confirmed SSH command (Hold 1.5s)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     5,
				RequiresConfirm: true,
				Handler:         "ssh",
				Args:            []string{"exec"},
			},
		}
		if d.MAC != "" {
			acts = append(acts, config.ActionConfig{
				ID:          "wol-wake",
				Label:       "Wake-on-LAN",
				Description: "Send UDP magic packet to wake this host",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 5,
				Handler:     "wol",
				Args:        []string{"wake"},
			})
		}
		return acts
	case "adb":
		return []config.ActionConfig{
			{
				ID:          "adb-info",
				Label:       "Inspect ADB Device",
				Description: "Read Android model, OS release, and battery over ADB TCP",
				Tier:        1,
				RAMCost:     2,
				CooldownSec: 3,
				Handler:     "adb",
				Args:        []string{"info"},
			},
			{
				ID:          "adb-wake",
				Label:       "Wake Display",
				Description: "Send KEYCODE_WAKEUP over ADB",
				Tier:        2,
				RAMCost:     4,
				CooldownSec: 3,
				Handler:     "adb",
				Args:        []string{"keyevent", "KEYCODE_WAKEUP"},
			},
			{
				ID:              "adb-reboot",
				Label:           "Reboot Device",
				Description:     "Reboot target ADB device (Hold 1.5s to confirm)",
				Tier:            3,
				RAMCost:         6,
				CooldownSec:     15,
				RequiresConfirm: true,
				Handler:         "adb",
				Args:            []string{"reboot"},
			},
		}
	default:
		if d.MAC != "" {
			return []config.ActionConfig{
				{
					ID:          "wol-wake",
					Label:       "Wake-on-LAN",
					Description: "Broadcast UDP magic packet to MAC address",
					Tier:        2,
					RAMCost:     4,
					CooldownSec: 5,
					Handler:     "wol",
					Args:        []string{"wake"},
				},
			}
		}
		return nil
	}
}
