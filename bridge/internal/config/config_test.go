package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadExampleConfig(t *testing.T) {
	path := filepath.Join("..", "..", "config.example.yaml")
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile(%s) failed: %v", path, err)
	}
	if cfg.Server.Listen != DefaultListenAddr {
		t.Fatalf("expected example listen %q, got %q", DefaultListenAddr, cfg.Server.Listen)
	}
	if cfg.Server.CORSWildcard() {
		t.Fatal("example config must not opt into CORS wildcard")
	}
	origins := cfg.Server.CORSOriginList()
	if len(origins) != 4 {
		t.Fatalf("expected 4 loopback dev CORS origins in example, got %+v", origins)
	}
	if cfg.MDNS.ServiceType != "_netsight._tcp" {
		t.Fatalf("expected service_type _netsight._tcp, got %q", cfg.MDNS.ServiceType)
	}
	if cfg.RAMBudget.Max != 12 {
		t.Fatalf("expected ram_budget.max 12, got %d", cfg.RAMBudget.Max)
	}
	if len(cfg.Devices) < 1 || cfg.Devices[0].ID != "local-host" {
		t.Fatalf("expected local-host in example config, got %+v", cfg.Devices)
	}
}

func TestDefaultLiveConfigHasZeroFakeDevices(t *testing.T) {
	cfg := DefaultLiveConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("DefaultLiveConfig failed validation: %v", err)
	}
	if len(cfg.Devices) != 0 {
		t.Fatalf("DefaultLiveConfig must contain 0 synthetic devices, got %d", len(cfg.Devices))
	}
}

func TestValidateRejectsUnsafeAndSimGridConfigs(t *testing.T) {
	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name: "simgrid_handler_removed_and_rejected",
			yaml: `
devices:
  - id: dev1
    name: Dev 1
    kind: workstation
    actions:
      - id: fake
        label: Fake
        tier: 1
        ram_cost: 2
        handler: simgrid
`,
			wantErr: "unsupported handler",
		},
		{
			name: "tier3_missing_confirm",
			yaml: `
devices:
  - id: dev1
    name: Dev 1
    kind: workstation
    actions:
      - id: danger
        label: Danger
        tier: 3
        ram_cost: 6
        requires_confirm: false
        handler: local_host
`,
			wantErr: "MUST set requires_confirm: true",
		},
		{
			name: "forbidden_shell_rm",
			yaml: `
devices:
  - id: dev1
    name: Dev 1
    kind: workstation
    actions:
      - id: wipe
        label: Wipe
        tier: 3
        ram_cost: 6
        requires_confirm: true
        handler: shell
        command: rm
        args: ["-f", "/tmp/foo"]
`,
			wantErr: "forbidden by safety policy",
		},
		{
			name: "forbidden_shell_interpreter",
			yaml: `
devices:
  - id: dev1
    name: Dev 1
    kind: workstation
    actions:
      - id: runsh
        label: Run Sh
        tier: 2
        ram_cost: 4
        handler: shell
        command: /bin/sh
        args: ["-c", "echo hi"]
`,
			wantErr: "forbidden by safety policy",
		},
		{
			name: "shell_metacharacters_in_command",
			yaml: `
devices:
  - id: dev1
    name: Dev 1
    kind: workstation
    actions:
      - id: inject
        label: Inject
        tier: 2
        ram_cost: 4
        handler: shell
        command: "pmset;whoami"
`,
			wantErr: "shell metacharacters",
		},
		{
			name: "unknown_yaml_field_rejected",
			yaml: `
server:
  listen: ":9477"
  bogus_option: true
`,
			wantErr: "unknown field",
		},
		{
			name: "unsafe_stream_source_scheme",
			yaml: `
devices:
  - id: cam1
    name: Cam 1
    kind: camera
    stream_source: "file:///etc/passwd"
    actions:
      - id: snap
        label: Snap
        tier: 1
        ram_cost: 2
        handler: snapshot
`,
			wantErr: "unsupported stream_source scheme",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Parse([]byte(tc.yaml))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("expected error containing %q, got %q", tc.wantErr, err.Error())
			}
		})
	}
}

func TestValidateAllowsSafeRTSPAndCustomAdapter(t *testing.T) {
	RegisterAllowedHandler("custom-mqtt")
	raw := `
devices:
  - id: camera-rtsp
    name: "RTSP Camera"
    kind: camera
    stream_source: "rtsp://localhost:8554/live"
    actions:
      - id: mqtt-ping
        label: "MQTT Ping"
        tier: 1
        ram_cost: 2
        handler: custom-mqtt
        args: ["topic/ping", "ok"]
`
	cfg, err := Parse([]byte(raw))
	if err != nil {
		t.Fatalf("expected valid config, got error: %v", err)
	}
	if cfg.Devices[0].StreamSource != "rtsp://localhost:8554/live" {
		t.Fatalf("unexpected stream_source: %q", cfg.Devices[0].StreamSource)
	}
	if len(cfg.Devices[0].Actions[0].Args) != 2 {
		t.Fatalf("expected 2 inline flow args, got %v", cfg.Devices[0].Actions[0].Args)
	}
}
