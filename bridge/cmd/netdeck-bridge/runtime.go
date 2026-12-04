package main

import (
	"net"
	"strings"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
)

// resolveListenAddr decides the effective listen address. An explicit -listen
// flag wins (detected via flag.Visit by the caller); otherwise the config file
// value is used, and finally the secure loopback default. The flag's own default
// is empty so it can never silently override a config-file listen (T14/M1).
func resolveListenAddr(flagValue string, flagSet bool, cfgListen string) string {
	if flagSet && strings.TrimSpace(flagValue) != "" {
		return strings.TrimSpace(flagValue)
	}
	if strings.TrimSpace(cfgListen) != "" {
		return strings.TrimSpace(cfgListen)
	}
	return config.DefaultListenAddr
}

// isLoopbackListen reports whether addr binds only to loopback interfaces.
// Wildcard forms (":9477", "0.0.0.0:9477", "[::]:9477") and LAN IPs return
// false; "localhost" and 127.0.0.1/::1 return true.
func isLoopbackListen(addr string) bool {
	host := strings.TrimSpace(addr)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// maskPairCode hides the six-digit pairing code in startup logs. The code is
// still available to the operator via an explicit --pair-code value or the
// loopback-only code view (T14/T17); logs must never carry the plaintext code.
func maskPairCode(code string) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	return "******"
}

// corsSummary renders the effective CORS policy for the startup banner.
func corsSummary(raw string) string {
	raw = strings.TrimSpace(raw)
	switch {
	case raw == "":
		return "disabled (same-origin/native clients only)"
	case raw == "*":
		return "WILDCARD '*' (explicit opt-in; not recommended on LAN)"
	default:
		origins := make([]string, 0)
		for _, part := range strings.Split(raw, ",") {
			if o := strings.TrimSpace(part); o != "" {
				origins = append(origins, o)
			}
		}
		return "whitelist: " + strings.Join(origins, ", ")
	}
}
