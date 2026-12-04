package main

import (
	"strings"
	"testing"
)

func TestResolveListenAddr(t *testing.T) {
	tests := []struct {
		name      string
		flagValue string
		flagSet   bool
		cfgListen string
		want      string
	}{
		{name: "unset flag uses config", flagValue: "", flagSet: false, cfgListen: "127.0.0.1:9477", want: "127.0.0.1:9477"},
		{name: "unset flag with empty config falls back to loopback default", flagValue: "", flagSet: false, cfgListen: "", want: "127.0.0.1:9477"},
		{name: "explicit flag overrides config", flagValue: ":19490", flagSet: true, cfgListen: "127.0.0.1:9477", want: ":19490"},
		{name: "blank explicit flag value falls back to config", flagValue: "  ", flagSet: true, cfgListen: "0.0.0.0:9477", want: "0.0.0.0:9477"},
		{name: "config LAN listen respected when flag absent", flagValue: "", flagSet: false, cfgListen: ":9477", want: ":9477"},
		{name: "flag value trimmed", flagValue: "  127.0.0.1:19491  ", flagSet: true, cfgListen: ":9477", want: "127.0.0.1:19491"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveListenAddr(tc.flagValue, tc.flagSet, tc.cfgListen); got != tc.want {
				t.Fatalf("resolveListenAddr = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestIsLoopbackListen(t *testing.T) {
	loopback := []string{"127.0.0.1:9477", "127.0.0.1:0", "[::1]:9477", "localhost:9477", "localhost:19492"}
	for _, addr := range loopback {
		if !isLoopbackListen(addr) {
			t.Fatalf("%q must be classified loopback-only", addr)
		}
	}
	nonLoopback := []string{":9477", ":", "0.0.0.0:9477", "[::]:9477", "198.51.100.20:9477", "203.0.113.5:9477", "198.51.100.9:9477"}
	for _, addr := range nonLoopback {
		if isLoopbackListen(addr) {
			t.Fatalf("%q must be classified as exposing non-loopback", addr)
		}
	}
}

func TestMaskPairCode(t *testing.T) {
	if got := maskPairCode("482910"); got != "******" {
		t.Fatalf("maskPairCode = %q, want ******", got)
	}
	if maskPairCode("482910") == "482910" {
		t.Fatal("mask must not return the plaintext code")
	}
	if got := maskPairCode(""); got != "" {
		t.Fatalf("empty code must mask to empty, got %q", got)
	}
}

func TestCorsSummary(t *testing.T) {
	if got := corsSummary(""); got != "disabled (same-origin/native clients only)" {
		t.Fatalf("empty CORS summary = %q", got)
	}
	if got := corsSummary("*"); !strings.Contains(got, "WILDCARD") {
		t.Fatalf("wildcard summary should warn, got %q", got)
	}
	got := corsSummary("https://panel.example, http://localhost:5173 ")
	if !strings.Contains(got, "https://panel.example") || !strings.Contains(got, "http://localhost:5173") {
		t.Fatalf("whitelist summary must list origins, got %q", got)
	}
}
