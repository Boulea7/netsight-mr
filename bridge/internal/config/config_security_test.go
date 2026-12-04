package config

import (
	"reflect"
	"testing"
)

func TestSecureDefaultsAreLoopbackAndCORSWhitelist(t *testing.T) {
	cfg := DefaultLiveConfig()
	if DefaultListenAddr != "127.0.0.1:9477" {
		t.Fatalf("DefaultListenAddr constant changed: %q", DefaultListenAddr)
	}
	if cfg.Server.Listen != "127.0.0.1:9477" {
		t.Fatalf("default listen must be loopback 127.0.0.1:9477, got %q", cfg.Server.Listen)
	}
	if cfg.Server.CORSWildcard() {
		t.Fatal("default CORS must not be wildcard")
	}
	want := []string{
		"http://localhost:5173",
		"http://127.0.0.1:5173",
		"http://localhost:4173",
		"http://127.0.0.1:4173",
	}
	if got := cfg.Server.CORSOriginList(); !reflect.DeepEqual(got, want) {
		t.Fatalf("default CORS origins = %v, want %v", got, want)
	}

	// A bare Config with ApplyDefaults gets the same secure values.
	var bare Config
	bare.ApplyDefaults()
	if bare.Server.Listen != DefaultListenAddr {
		t.Fatalf("ApplyDefaults listen = %q", bare.Server.Listen)
	}
	if got := bare.Server.CORSOriginList(); !reflect.DeepEqual(got, want) {
		t.Fatalf("ApplyDefaults CORS origins = %v", got)
	}
}

func TestParseRespectsExplicitLANListenAndCORSList(t *testing.T) {
	data := []byte(`
server:
  listen: ":9477"
  cors_allow_origin: "https://panel.example, http://localhost:5173 "
`)
	cfg, err := Parse(data)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if cfg.Server.Listen != ":9477" {
		t.Fatalf("explicit LAN listen must be respected, got %q", cfg.Server.Listen)
	}
	got := cfg.Server.CORSOriginList()
	want := []string{"https://panel.example", "http://localhost:5173"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CORS list parsing = %v, want %v", got, want)
	}
	if cfg.Server.CORSWildcard() {
		t.Fatal("comma list must not be treated as wildcard")
	}
}

func TestCORSWildcardExplicit(t *testing.T) {
	c := ServerConfig{CORSAllowOrigin: " * "}
	if !c.CORSWildcard() {
		t.Fatal("trimmed '*' must be detected as explicit wildcard")
	}
	if list := c.CORSOriginList(); list != nil {
		t.Fatalf("wildcard must yield no origin list, got %v", list)
	}
}
