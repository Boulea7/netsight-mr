package discovery

import "time"

// Canonical truthful onboarding states exposed to Android/Web clients.
const (
	StatusLiveReady       = "LIVE_READY"
	StatusPairingRequired = "PAIRING_REQUIRED"
	StatusConfigured      = "CONFIGURED"
)

// DefaultMDNSServices lists all LAN mDNS/DNS-SD service types scanned by netdeck-bridge.
var DefaultMDNSServices = []string{
	"_home-assistant._tcp",
	"_matter._tcp",
	"_matterc._udp",
	"_miio._udp",
	"_airplay._tcp",
	"_googlecast._tcp",
	"_rtsp._tcp",
	"_ssh._tcp",
	"_adb-tls-connect._tcp",
	"_hap._tcp",
}

// DefaultProbePorts lists the bounded TCP quick-probe ports inspected on discovered LAN hosts.
var DefaultProbePorts = []int{
	22,   // SSH
	80,   // HTTP / ONVIF / web UI
	443,  // HTTPS
	554,  // RTSP
	3000, // LG webOS SSAP (ws)
	3001, // LG webOS SSAP (wss)
	5555, // ADB TCP
	6466, // Android TV Remote v2
	8001, // Samsung Tizen WS
	8002, // Samsung Tizen WSS
	8009, // Google CastV2 TLS
	8123, // Home Assistant
	8554, // RTSP alt / MediaMTX
	5900, // VNC / Screen Sharing
}

// ScanOptions controls a live LAN discovery sweep.
type ScanOptions struct {
	Timeout    time.Duration
	ProbePorts bool
	Services   []string
	Ports      []int
}

// Device represents a real physical LAN device or service discovered by live network probes.
type Device struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Kind             string            `json:"kind"` // workstation | media | tv | speaker | smart_node | camera | hub | compute
	Subtitle         string            `json:"subtitle"`
	Protocol         string            `json:"protocol"`
	Protocols        []string          `json:"protocols"`
	OnboardingStatus string            `json:"onboarding_status"` // LIVE_READY | PAIRING_REQUIRED | CONFIGURED
	PairingHint      string            `json:"pairing_hint,omitempty"`
	Host             string            `json:"host,omitempty"`
	IP               string            `json:"ip,omitempty"`
	Port             int               `json:"port,omitempty"`
	OpenPorts        []int             `json:"open_ports,omitempty"`
	MAC              string            `json:"mac,omitempty"`
	Vendor           string            `json:"vendor,omitempty"`
	Hostname         string            `json:"hostname,omitempty"`
	Model            string            `json:"model,omitempty"`
	Manufacturer     string            `json:"manufacturer,omitempty"`
	Area             string            `json:"area,omitempty"`
	ServiceTypes     []string          `json:"service_types,omitempty"`
	TXT              map[string]string `json:"txt,omitempty"`
	XAddr            string            `json:"xaddr,omitempty"`
	LocationURL      string            `json:"location_url,omitempty"`
	HasVideo         bool              `json:"has_video"`
	RTSPURL          string            `json:"rtsp_url,omitempty"`
	SnapshotURL      string            `json:"snapshot_url,omitempty"`
	LatencyMS        int               `json:"latency_ms"`
	SignalStrength   int               `json:"signal_strength"`
	Sources          []string          `json:"sources"`
	DiscoveredAt     string            `json:"discovered_at"`
	LastSeenAt       string            `json:"last_seen_at"`
}

// ScanCounts breaks down discovered devices by truthful onboarding status.
type ScanCounts struct {
	Total           int `json:"total"`
	LiveReady       int `json:"live_ready"`
	PairingRequired int `json:"pairing_required"`
	Configured      int `json:"configured"`
}

// ScanResult holds the outcome of one live LAN discovery sweep.
type ScanResult struct {
	ScanID     string     `json:"scan_id"`
	ScannedAt  string     `json:"scanned_at"`
	DurationMS int64      `json:"duration_ms"`
	Counts     ScanCounts `json:"counts"`
	Devices    []Device   `json:"devices"`
}
