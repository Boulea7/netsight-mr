package config

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Config defines the live runtime configuration and optional explicit Signal Action allowlist.
type Config struct {
	Server    ServerConfig    `json:"server"`
	MDNS      MDNSConfig      `json:"mdns"`
	RAMBudget RAMBudgetConfig `json:"ram_budget"`
	Devices   []DeviceConfig  `json:"devices"`
}

// DefaultListenAddr is the secure loopback-only default bind address (T14/M1).
// LAN exposure requires an explicit -listen or config listen such as ":9477".
const DefaultListenAddr = "127.0.0.1:9477"

// DefaultCORSAllowOrigins is the built-in whitelist for the local Web panel
// dev/preview servers. CORS never defaults to "*" (T14/M1); deployments with
// another browser origin must list it in server.cors_allow_origin.
const DefaultCORSAllowOrigins = "http://localhost:5173,http://127.0.0.1:5173,http://localhost:4173,http://127.0.0.1:4173"

// ServerConfig controls HTTP, CORS, telemetry cadence, and pairing lifetimes.
type ServerConfig struct {
	Listen              string `json:"listen"`
	CORSAllowOrigin     string `json:"cors_allow_origin"`
	TelemetryIntervalMS int    `json:"telemetry_interval_ms"`
	PairCodeTTLSec      int    `json:"pair_code_ttl_sec"`
	SessionTTLSec       int    `json:"session_ttl_sec"`
}

// CORSWildcard reports whether CORS is explicitly configured as "*".
func (c ServerConfig) CORSWildcard() bool {
	return strings.TrimSpace(c.CORSAllowOrigin) == "*"
}

// CORSOriginList returns the comma-separated exact allowed browser origins.
func (c ServerConfig) CORSOriginList() []string {
	raw := strings.TrimSpace(c.CORSAllowOrigin)
	if raw == "" || raw == "*" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if o := strings.TrimSpace(p); o != "" {
			out = append(out, o)
		}
	}
	return out
}

// MDNSConfig configures zero-dependency DNS-SD service advertisement.
type MDNSConfig struct {
	Enabled     bool   `json:"enabled"`
	ServiceName string `json:"service_name"`
	ServiceType string `json:"service_type"`
}

// RAMBudgetConfig sets the tactical RAM capacity and recharge speed.
type RAMBudgetConfig struct {
	Max            int     `json:"max"`
	RechargePerSec float64 `json:"recharge_per_sec"`
}

// DeviceConfig declares one explicitly allowlisted physical device node in YAML.
type DeviceConfig struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	Kind         string         `json:"kind"`
	Subtitle     string         `json:"subtitle"`
	Protocol     string         `json:"protocol,omitempty"`
	Host         string         `json:"host,omitempty"`
	Port         int            `json:"port,omitempty"`
	MAC          string         `json:"mac,omitempty"`
	StreamSource string         `json:"stream_source,omitempty"`
	Actions      []ActionConfig `json:"actions"`
}

// ActionConfig declares one explicitly allowlisted Signal Action.
type ActionConfig struct {
	ID              string   `json:"id"`
	Label           string   `json:"label"`
	Description     string   `json:"description"`
	Tier            int      `json:"tier"`
	RAMCost         int      `json:"ram_cost"`
	CooldownSec     int      `json:"cooldown_sec"`
	RequiresConfirm bool     `json:"requires_confirm"`
	Handler         string   `json:"handler"`
	Command         string   `json:"command,omitempty"`
	Args            []string `json:"args,omitempty"`
	WebhookURL      string   `json:"webhook_url,omitempty"`
	AuthTokenEnv    string   `json:"auth_token_env,omitempty"`
}

// TierLabel returns the canonical display tier name.
func TierLabel(tier int) string {
	switch tier {
	case 1:
		return "Recon"
	case 2:
		return "Control"
	case 3:
		return "System"
	default:
		return "Unknown"
	}
}

var allowedHandlers = map[string]bool{
	"telemetry":     true,
	"snapshot":      true,
	"local_host":    true,
	"display":       true,
	"ddc":           true,
	"media":         true,
	"webhook":       true,
	"spacepro":      true,
	"shell":         true,
	"homeassistant": true,
	"matter":        true,
	"miio":          true,
	"onvif":         true,
	"webos":         true,
	"tizen":         true,
	"chromecast":    true,
	"airplay":       true,
	"ssh":           true,
	"adb":           true,
	"wol":           true,
}

// RegisterAllowedHandler permits an external SignalAdapter handler name in YAML configs.
func RegisterAllowedHandler(name string) {
	name = strings.TrimSpace(name)
	if name != "" {
		allowedHandlers[name] = true
	}
}

// Disallowed shell binaries that must never appear in an allowlist config.
var forbiddenShellBinaries = map[string]bool{
	"rm":       true,
	"sh":       true,
	"bash":     true,
	"zsh":      true,
	"fish":     true,
	"dash":     true,
	"mkfs":     true,
	"dd":       true,
	"sudo":     true,
	"su":       true,
	"shutdown": true,
	"reboot":   true,
	"halt":     true,
	"poweroff": true,
}

// DefaultLiveConfig returns a clean live-mode runtime configuration with ZERO synthetic devices.
// Real devices are populated dynamically by live LAN discovery and configured protocol hubs.
func DefaultLiveConfig() *Config {
	cfg := &Config{
		Server: ServerConfig{
			Listen:              DefaultListenAddr,
			CORSAllowOrigin:     DefaultCORSAllowOrigins,
			TelemetryIntervalMS: 1000,
			PairCodeTTLSec:      600,
			SessionTTLSec:       604800, // 7 days for durable headset pairing
		},
		MDNS: MDNSConfig{
			Enabled:     true,
			ServiceName: "NetDeck Bridge",
			ServiceType: "_netsight._tcp",
		},
		RAMBudget: RAMBudgetConfig{
			Max:            12,
			RechargePerSec: 1.0,
		},
	}
	cfg.ApplyDefaults()
	return cfg
}

// LoadFile reads, parses, fills defaults, and strictly validates a YAML/JSON config file.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %q: %w", path, err)
	}
	return Parse(data)
}

// Parse parses YAML/JSON bytes, applies defaults, and enforces strict allowlist safety rules.
func Parse(data []byte) (*Config, error) {
	var cfg Config
	if err := ParseYAML(data, &cfg); err != nil {
		return nil, err
	}
	cfg.ApplyDefaults()
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return &cfg, nil
}

// ApplyDefaults fills missing server, mDNS, and RAM budget fields with safe defaults.
func (c *Config) ApplyDefaults() {
	if strings.TrimSpace(c.Server.Listen) == "" {
		c.Server.Listen = DefaultListenAddr
	}
	if strings.TrimSpace(c.Server.CORSAllowOrigin) == "" {
		c.Server.CORSAllowOrigin = DefaultCORSAllowOrigins
	}
	if c.Server.TelemetryIntervalMS <= 0 {
		c.Server.TelemetryIntervalMS = 1000
	}
	if c.Server.PairCodeTTLSec <= 0 {
		c.Server.PairCodeTTLSec = 600
	}
	if c.Server.SessionTTLSec <= 0 {
		c.Server.SessionTTLSec = 604800
	}
	if c.MDNS.ServiceName == "" {
		c.MDNS.ServiceName = "NetDeck Bridge"
	}
	if c.MDNS.ServiceType == "" {
		c.MDNS.ServiceType = "_netsight._tcp"
	}
	if c.RAMBudget.Max <= 0 {
		c.RAMBudget.Max = 12
	}
	if c.RAMBudget.RechargePerSec <= 0 {
		c.RAMBudget.RechargePerSec = 1.0
	}
	for i := range c.Devices {
		for j := range c.Devices[i].Actions {
			a := &c.Devices[i].Actions[j]
			if a.RAMCost <= 0 {
				switch a.Tier {
				case 1:
					a.RAMCost = 2
				case 2:
					a.RAMCost = 4
				case 3:
					a.RAMCost = 6
				}
			}
			if a.CooldownSec < 0 {
				a.CooldownSec = 0
			}
		}
	}
}

// Validate enforces structural integrity and strict execution security boundaries.
func (c *Config) Validate() error {
	if c.RAMBudget.Max <= 0 {
		return fmt.Errorf("ram_budget.max must be > 0")
	}
	if c.RAMBudget.RechargePerSec <= 0 {
		return fmt.Errorf("ram_budget.recharge_per_sec must be > 0")
	}

	seenDevices := make(map[string]bool, len(c.Devices))
	for _, d := range c.Devices {
		if strings.TrimSpace(d.ID) == "" {
			return fmt.Errorf("device id cannot be empty")
		}
		if seenDevices[d.ID] {
			return fmt.Errorf("duplicate device id %q", d.ID)
		}
		seenDevices[d.ID] = true

		if strings.TrimSpace(d.Name) == "" {
			return fmt.Errorf("device %q: name cannot be empty", d.ID)
		}
		if strings.TrimSpace(d.StreamSource) != "" {
			if err := ValidateStreamURL(d.StreamSource); err != nil {
				return fmt.Errorf("device %q: %w", d.ID, err)
			}
		}
		seenActions := make(map[string]bool, len(d.Actions))
		for _, a := range d.Actions {
			if strings.TrimSpace(a.ID) == "" {
				return fmt.Errorf("device %q: action id cannot be empty", d.ID)
			}
			if seenActions[a.ID] {
				return fmt.Errorf("device %q: duplicate action id %q", d.ID, a.ID)
			}
			seenActions[a.ID] = true

			if a.Tier < 1 || a.Tier > 3 {
				return fmt.Errorf("device %q action %q: tier must be 1, 2, or 3 (got %d)", d.ID, a.ID, a.Tier)
			}
			if a.Tier == 3 && !a.RequiresConfirm {
				return fmt.Errorf("device %q action %q: Tier-3 system actions MUST set requires_confirm: true", d.ID, a.ID)
			}
			if a.RAMCost <= 0 || a.RAMCost > c.RAMBudget.Max {
				return fmt.Errorf("device %q action %q: ram_cost %d out of range [1..%d]", d.ID, a.ID, a.RAMCost, c.RAMBudget.Max)
			}
			if !allowedHandlers[a.Handler] {
				return fmt.Errorf("device %q action %q: unsupported handler %q", d.ID, a.ID, a.Handler)
			}
			switch a.Handler {
			case "shell":
				if err := validateShellAction(d.ID, a); err != nil {
					return err
				}
			case "webhook":
				if err := validateWebhookAction(d.ID, a); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func validateShellAction(deviceID string, a ActionConfig) error {
	cmd := strings.TrimSpace(a.Command)
	if cmd == "" {
		return fmt.Errorf("device %q action %q: shell handler requires explicit command", deviceID, a.ID)
	}
	if strings.ContainsAny(cmd, " \t;&|`$<>()\n\r") {
		return fmt.Errorf("device %q action %q: shell command must be a single binary name without shell metacharacters", deviceID, a.ID)
	}
	base := strings.ToLower(filepath.Base(cmd))
	if forbiddenShellBinaries[base] {
		return fmt.Errorf("device %q action %q: binary %q is forbidden by safety policy", deviceID, a.ID, base)
	}
	return nil
}

func validateWebhookAction(deviceID string, a ActionConfig) error {
	if strings.TrimSpace(a.WebhookURL) == "" {
		return fmt.Errorf("device %q action %q: webhook handler requires webhook_url", deviceID, a.ID)
	}
	u, err := url.Parse(a.WebhookURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("device %q action %q: invalid webhook_url %q", deviceID, a.ID, a.WebhookURL)
	}
	return nil
}

// ValidateStreamURL enforces safe schemes (http/https/rtsp/rtsps) for live video relay sources.
func ValidateStreamURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, "-") {
		return fmt.Errorf("invalid stream_source %q", raw)
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("invalid stream_source %q", raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "rtsp", "rtsps":
		if u.Host == "" {
			return fmt.Errorf("invalid stream_source %q: missing host", raw)
		}
		return nil
	default:
		return fmt.Errorf("unsupported stream_source scheme %q (expected http, https, rtsp, or rtsps)", u.Scheme)
	}
}
