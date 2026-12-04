package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/adapters"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

const (
	// ServiceName identifies this bridge service in health checks.
	ServiceName = "netdeck-bridge"
	// ServiceVersion is the bridge protocol & binary version string reported by
	// GET /api/v1/health, the mDNS TXT and `netdeck-bridge --version`. It is
	// aligned with the Android app versionName in android/app/build.gradle.kts
	// (E-zone T11 owns Gradle): the 0.3.x line adds the host:read scope and
	// GET /api/v1/host plus the T01/T13 pairing contract, so older v0.2
	// clients can distinguish the new protocol surface (T19/M7).
	ServiceVersion = "0.3.2"
)

type ctxKeySession struct{}

// Dependencies bundles the real runtime subsystems wired into the HTTP/WS server.
type Dependencies struct {
	Config        *config.Config
	Store         *store.Store
	Pairing       *pairing.Manager
	Scanner       *discovery.Scanner
	Registry      *adapters.Registry
	HomeAssistant *adapters.HomeAssistantAdapter
	Matter        *adapters.MatterAdapter
	MiIO          *adapters.MiIOAdapter
	ONVIF         *adapters.ONVIFAdapter
	WebOS         *adapters.WebOSAdapter
	Tizen         *adapters.TizenAdapter
	Engine        *actions.Engine
	Collector     *telemetry.Collector
	Hub           *telemetry.Hub
	Stream        *stream.Manager
}

// Server serves the NetSight MR v2 REST API, live LAN discovery, protocol hubs, spatial anchors,
// WebSocket telemetry stream, and real video endpoints.
type Server struct {
	deps   Dependencies
	router http.Handler
}

// New constructs a configured HTTP/WebSocket handler.
func New(deps Dependencies) *Server {
	s := &Server{deps: deps}
	mux := http.NewServeMux()

	// Public endpoints (health + pairing)
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/pair/claim", s.handlePairClaim)
	mux.HandleFunc("/api/v1/pair/auto", s.handlePairAuto)
	// Loopback-only local view of the current pairing code (operator retrieval
	// when startup logs mask the code; T17).
	mux.HandleFunc("/api/v1/pair/code", s.handlePairCode)
	// Revoke is authenticated: a client revokes the very Bearer session it presents.
	mux.HandleFunc("/api/v1/pair/revoke", s.requireAuth("", s.handlePairRevoke))
	// Ticket minting for header-less media/WS URLs (short-lived, single-use).
	mux.HandleFunc("/api/v1/pair/ticket", s.requireAuth("", s.handlePairTicket))

	// Authenticated REST, Discovery, Protocol Hubs, Anchors & Video endpoints
	mux.HandleFunc("/api/v1/host", s.requireAuth(pairing.HostReadScope, s.handleHost))
	mux.HandleFunc("/api/v1/devices", s.requireAuth("telemetry:read", s.handleDevices))
	mux.HandleFunc("/api/v1/devices/", s.handleDeviceSubroutes)
	mux.HandleFunc("/api/v1/discovery/scan", s.requireAuth("telemetry:read", s.handleDiscoveryScan))
	mux.HandleFunc("/api/v1/hubs", s.requireAuth("telemetry:read", s.handleHubsOverview))
	mux.HandleFunc("/api/v1/hubs/", s.handleHubSubroutes)
	mux.HandleFunc("/api/v1/anchors", s.handleAnchorsRoot)
	mux.HandleFunc("/api/v1/anchors/", s.requireAuth("config:write", s.handleAnchorDelete))
	mux.HandleFunc("/api/v1/actions/confirm", s.requireAuth("actions:execute", s.handleActionConfirm))
	mux.HandleFunc("/api/v1/actions/execute", s.requireAuth("actions:execute", s.handleActionExecute))
	// Media/WS endpoints accept Bearer headers or a one-time ?ticket= (never a long-lived ?token=).
	mux.HandleFunc("/stream/", s.requireStreamAuth("stream:read", s.handleMJPEGStream))
	mux.HandleFunc("/ws/telemetry", s.requireStreamAuth("telemetry:read", s.handleTelemetryWS))

	s.router = s.withSecurityHeaders(s.withCORS(mux))
	return s
}

// Handler returns the root http.Handler with security headers and CORS enabled.
func (s *Server) Handler() http.Handler {
	return s.router
}

// withSecurityHeaders sets baseline response security headers on every response,
// including auth failures and WebSocket upgrades (T13/M10).
func (s *Server) withSecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	wildcard := false
	allowedOrigins := map[string]bool{}
	if s.deps.Config != nil {
		if s.deps.Config.Server.CORSWildcard() {
			wildcard = true
		} else {
			for _, origin := range s.deps.Config.Server.CORSOriginList() {
				allowedOrigins[origin] = true
			}
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		switch {
		case wildcard:
			// Explicit "cors_allow_origin: *" opt-in only; the default is a whitelist.
			w.Header().Set("Access-Control-Allow-Origin", "*")
		case origin != "" && allowedOrigins[origin]:
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		default:
			// No ACAO header: cross-origin browser reads are blocked; native clients
			// and same-origin requests are unaffected.
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// sessionResolver validates whatever credential a route accepts and returns the
// active session.
type sessionResolver func(r *http.Request) (*pairing.Session, bool)

func (s *Server) requireAuth(scope string, next http.HandlerFunc) http.HandlerFunc {
	// Business/JSON APIs accept only the Authorization Bearer header; a long-lived
	// token in ?token= is rejected (T13).
	return s.requireCredential(scope, next, func(r *http.Request) (*pairing.Session, bool) {
		return s.deps.Pairing.ValidateToken(pairing.ExtractToken(r))
	})
}

// requireStreamAuth guards WebSocket and media endpoints that cannot set
// Authorization headers (browser media elements, raw WS URLs). They accept a
// Bearer header when available, otherwise a short-lived one-time ?ticket=.
// The legacy long-lived ?token= query parameter is no longer accepted (T13).
func (s *Server) requireStreamAuth(scope string, next http.HandlerFunc) http.HandlerFunc {
	return s.requireCredential(scope, next, func(r *http.Request) (*pairing.Session, bool) {
		if tok := pairing.ExtractToken(r); tok != "" {
			return s.deps.Pairing.ValidateToken(tok)
		}
		return s.deps.Pairing.ConsumeTicket(pairing.ExtractTicket(r))
	})
}

func (s *Server) requireCredential(scope string, next http.HandlerFunc, resolve sessionResolver) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := resolve(r)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"ok":      false,
				"error":   "unauthorized",
				"message": "valid Bearer session token required; pair via POST /api/v1/pair/claim or loopback POST /api/v1/pair/auto",
			})
			return
		}
		// Existing paired clients already have permission to read these host metrics.
		legacyHostRead := scope == pairing.HostReadScope && sess.HasScope("telemetry:read")
		if scope != "" && !sess.HasScope(scope) && !legacyHostRead {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok":             false,
				"error":          "insufficient_scope",
				"message":        "session lacks required scope: " + scope,
				"required_scope": scope,
				"session_scopes": sess.Scopes,
			})
			return
		}
		ctx := context.WithValue(r.Context(), ctxKeySession{}, sess)
		next(w, r.WithContext(ctx))
	}
}

func sessionFromContext(ctx context.Context) *pairing.Session {
	sess, _ := ctx.Value(ctxKeySession{}).(*pairing.Session)
	return sess
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	total, liveReady, pairingReq, configured := s.deps.Engine.DeviceCounts()
	// Public health must not disclose the host name or stable bridge id (T13/M10);
	// the machine name is available only on the authenticated /api/v1/host route.
	writeJSON(w, http.StatusOK, map[string]any{
		"status":                 "ok",
		"ok":                     true,
		"service":                ServiceName,
		"version":                ServiceVersion,
		"mode":                   "live",
		"pair_required":          true,
		"auto_pair_available":    pairing.IsLoopbackRequest(r) && localPairOrigin(r.Header.Get("Origin")),
		"devices_count":          total,
		"live_ready_count":       liveReady,
		"pairing_required_count": pairingReq,
		"configured_count":       configured,
		"ws_path":                "/ws/telemetry",
		"discovery_path":         "/api/v1/discovery/scan",
	})
}

// Native clients do not send Origin. Browser auto-pair is reserved for the local companion UI.
func localPairOrigin(origin string) bool {
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return false
	}
	host := u.Hostname()
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func (s *Server) handlePairAuto(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	if !pairing.IsLoopbackRequest(r) || !localPairOrigin(r.Header.Get("Origin")) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"error":   "loopback_required",
			"message": "1-tap auto-pair is strictly restricted to loopback (127.0.0.1 / ::1); remote LAN clients must pair via 6-digit code at POST /api/v1/pair/claim",
		})
		return
	}
	var req struct {
		ClientName string `json:"client_name"`
		Platform   string `json:"platform"`
		// HostOnly is a pointer so an omitted field defaults to true (fail-closed
		// panel scope); only an explicit false opts into the legacy full scope set.
		HostOnly *bool `json:"host_only"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":      false,
			"error":   "invalid_json",
			"message": "request body must be a JSON object with optional client_name, platform and host_only",
		})
		return
	}
	hostOnly := true
	if req.HostOnly != nil {
		hostOnly = *req.HostOnly
	}
	sess, err := s.deps.Pairing.AutoClaimLoopback(req.ClientName, req.Platform, hostOnly)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"error":   "auto_pair_failed",
			"message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":       sess.Token,
		"expires_at":  sess.ExpiresAt.UTC().Format(time.RFC3339),
		"scopes":      sess.Scopes,
		"session_id":  sess.ID,
		"mode":        "live",
		"auto_paired": true,
	})
}

// handlePairRevoke invalidates the Bearer session presented by the client.
// Revocation is self-service only: a client can never revoke another session by
// naming a token in the body. Clients call this best-effort before clearing their
// local pairing state (B3/T01).
func (s *Server) handlePairRevoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	sess := sessionFromContext(r.Context())
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":      false,
			"error":   "unauthorized",
			"message": "valid Bearer session token required to revoke",
		})
		return
	}
	s.deps.Pairing.RevokeToken(sess.Token)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"revoked":    true,
		"session_id": sess.ID,
	})
}

// handlePairTicket mints a short-lived one-time ticket for header-less media and
// WebSocket URLs. The caller must present a valid Bearer session; the ticket
// inherits that session's scopes and is consumed by the media/WS auth wrapper.
func (s *Server) handlePairTicket(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	sess := sessionFromContext(r.Context())
	if sess == nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{
			"ok":      false,
			"error":   "unauthorized",
			"message": "valid Bearer session token required to mint a ticket",
		})
		return
	}
	ticket, err := s.deps.Pairing.IssueTicket(sess)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"error":   "ticket_failed",
			"message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"ticket":      ticket.Token,
		"session_id":  ticket.SessionID,
		"expires_at":  ticket.ExpiresAt.UTC().Format(time.RFC3339),
		"ttl_seconds": int(time.Until(ticket.ExpiresAt).Seconds() + 0.5),
		"usage":       "append ?ticket=<ticket> to the /ws/telemetry or /stream/<id>.mjpeg URL; single use",
	})
}

func (s *Server) handlePairClaim(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		Code       string `json:"code"`
		ClientName string `json:"client_name"`
		Platform   string `json:"platform"`
		HostOnly   bool   `json:"host_only"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":      false,
			"error":   "invalid_json",
			"message": err.Error(),
		})
		return
	}
	sess, err := s.deps.Pairing.ClaimForPanel(req.Code, req.ClientName, req.Platform, req.HostOnly, clientSourceIP(r))
	if err != nil {
		status := http.StatusUnauthorized
		errCode := "invalid_pairing_code"
		if errors.Is(err, pairing.ErrRateLimited) {
			status = http.StatusTooManyRequests
			errCode = "rate_limited"
		} else if errors.Is(err, pairing.ErrCodeExpired) {
			errCode = "pairing_code_expired"
		}
		writeJSON(w, status, map[string]any{
			"ok":      false,
			"error":   errCode,
			"message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      sess.Token,
		"expires_at": sess.ExpiresAt.UTC().Format(time.RFC3339),
		"scopes":     sess.Scopes,
		"session_id": sess.ID,
		"mode":       "live",
	})
}

// clientSourceIP returns the direct peer IP for per-source pairing rate limiting.
// X-Forwarded-For is intentionally not trusted: the supported deployment has no
// reverse proxy in front of the bridge (T17/M5).
func clientSourceIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	return strings.TrimSpace(host)
}

// handlePairCode returns the current 6-digit pairing code to loopback callers
// only, with the same Origin dual check as loopback auto-pair. It is the local
// retrieval path when startup logs mask the code (T17).
func (s *Server) handlePairCode(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	if !pairing.IsLoopbackRequest(r) || !localPairOrigin(r.Header.Get("Origin")) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"ok":      false,
			"error":   "loopback_required",
			"message": "the pairing code view is restricted to loopback (127.0.0.1 / ::1); LAN clients must read the code from the bridge console or operator",
		})
		return
	}
	code, expiresAt := s.deps.Pairing.CurrentCode()
	resp := map[string]any{
		"ok":    true,
		"code":  code,
		"fixed": s.deps.Pairing.FixedCode(),
	}
	if !expiresAt.IsZero() {
		resp["expires_at"] = expiresAt.UTC().Format(time.RFC3339)
	}
	writeJSON(w, http.StatusOK, resp)
}

// handleHost exposes system readings without disclosing nearby devices, active windows or media.
func (s *Server) handleHost(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	h := s.deps.Collector.SampleHost()
	writeJSON(w, http.StatusOK, map[string]any{
		"host": map[string]any{
			"hostname": h.Hostname, "model": h.Model, "os": h.OS,
			"cpu_percent": h.CPUPercent, "ram_percent": h.RAMPercent,
			"cpu_available": h.CPUAvailable, "ram_available": h.RAMAvailable,
			"gpu_percent": h.GPUPercent, "gpu_available": h.GPUAvailable,
			"ram_used_gb": h.RAMUsedGB, "ram_total_gb": h.RAMTotalGB,
		},
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	total, liveReady, pairingReq, configured := s.deps.Engine.DeviceCounts()
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":       "live",
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"ram_budget": s.deps.Engine.RAMBudget(),
		"host":       s.deps.Collector.SampleHost(),
		"counts": map[string]int{
			"total":            total,
			"live_ready":       liveReady,
			"pairing_required": pairingReq,
			"configured":       configured,
		},
		"devices": s.deps.Engine.Devices(),
	})
}

func (s *Server) handleDiscoveryScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "GET, POST")
		return
	}
	if s.deps.Scanner == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{
			"ok":      false,
			"error":   "scanner_unavailable",
			"message": "LAN discovery scanner is not initialized",
		})
		return
	}

	opts := discovery.ScanOptions{
		Timeout:    3200 * time.Millisecond,
		ProbePorts: true,
	}
	forceRefresh := r.Method == http.MethodPost || strings.EqualFold(r.URL.Query().Get("refresh"), "true")
	if r.Method == http.MethodPost && r.Body != nil {
		var body struct {
			TimeoutMS  int   `json:"timeout_ms"`
			ProbePorts *bool `json:"probe_ports"`
		}
		if decodeJSONBody(r, &body) == nil {
			if body.TimeoutMS > 0 {
				opts.Timeout = time.Duration(body.TimeoutMS) * time.Millisecond
			}
			if body.ProbePorts != nil {
				opts.ProbePorts = *body.ProbePorts
			}
		}
	}

	last := s.deps.Scanner.LastResult()
	var scanRes discovery.ScanResult
	if forceRefresh || last == nil {
		scanRes = s.deps.Scanner.Scan(r.Context(), opts)
		s.deps.Engine.SyncDiscoveredDevices(scanRes.Devices)
		if s.deps.Hub != nil {
			s.deps.Hub.BroadcastDiscoveryUpdate(map[string]any{
				"scan_id":    scanRes.ScanID,
				"scanned_at": scanRes.ScannedAt,
				"counts":     scanRes.Counts,
			})
		}
	} else {
		scanRes = *last
	}

	total, liveReady, pairingReq, configured := s.deps.Engine.DeviceCounts()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":          true,
		"scan_id":     scanRes.ScanID,
		"scanning":    s.deps.Scanner.IsScanning(),
		"scanned_at":  scanRes.ScannedAt,
		"duration_ms": scanRes.DurationMS,
		"counts": map[string]int{
			"total":            total,
			"live_ready":       liveReady,
			"pairing_required": pairingReq,
			"configured":       configured,
		},
		"devices": s.deps.Engine.Devices(),
	})
}

func (s *Server) handleDeviceSubroutes(w http.ResponseWriter, r *http.Request) {
	sub := strings.TrimPrefix(r.URL.Path, "/api/v1/devices/")
	if sub == "" {
		s.requireAuth("telemetry:read", s.handleDevices)(w, r)
		return
	}

	if strings.HasSuffix(sub, "/snapshot.jpg") {
		deviceID := strings.TrimSuffix(sub, "/snapshot.jpg")
		s.requireStreamAuth("stream:read", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				writeMethodNotAllowed(w, http.MethodGet)
				return
			}
			s.deps.Stream.ServeSnapshot(w, r, deviceID)
		})(w, r)
		return
	}

	if strings.HasSuffix(sub, "/whep") {
		deviceID := strings.TrimSuffix(sub, "/whep")
		s.requireAuth("stream:read", func(w http.ResponseWriter, r *http.Request) {
			s.deps.Stream.ServeWHEP(w, r, deviceID)
		})(w, r)
		return
	}

	if strings.Contains(sub, "/") {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"ok":      false,
			"error":   "not_found",
			"message": "unknown device route",
		})
		return
	}

	deviceID := sub
	s.requireAuth("telemetry:read", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeMethodNotAllowed(w, http.MethodGet)
			return
		}
		dev, ok := s.deps.Engine.Device(deviceID)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]any{
				"ok":      false,
				"error":   "device_not_found",
				"message": "unknown device id: " + deviceID,
			})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"device":     dev,
			"ram_budget": s.deps.Engine.RAMBudget(),
			"timestamp":  time.Now().UTC().Format(time.RFC3339),
		})
	})(w, r)
}

func (s *Server) handleHubsOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	var creds store.Credentials
	if s.deps.Store != nil {
		creds = s.deps.Store.Credentials()
	}

	haStatus := map[string]any{"configured": false, "connected": false, "url": "", "entity_count": 0, "error": ""}
	if s.deps.HomeAssistant != nil {
		st := s.deps.HomeAssistant.Status()
		haStatus = map[string]any{
			"configured":   st.Configured,
			"connected":    st.Connected,
			"url":          st.Endpoint,
			"entity_count": st.DeviceCount,
			"error":        st.Error,
		}
	}

	matterStatus := map[string]any{"configured": false, "connected": false, "ws_url": "", "node_count": 0, "error": ""}
	if s.deps.Matter != nil {
		st := s.deps.Matter.Status()
		matterStatus = map[string]any{
			"configured": st.Configured,
			"connected":  st.Connected,
			"ws_url":     st.Endpoint,
			"node_count": st.DeviceCount,
			"error":      st.Error,
		}
	}

	// Strictly redact secrets (never return tokens, passwords, or client keys!)
	miioList := make([]map[string]any, 0, len(creds.MiIODevices))
	for _, m := range creds.MiIODevices {
		miioList = append(miioList, map[string]any{
			"id": m.ID, "name": m.Name, "ip": m.IP, "model": m.Model, "configured": m.Token != "",
		})
	}
	onvifList := make([]map[string]any, 0, len(creds.ONVIFCameras))
	for _, c := range creds.ONVIFCameras {
		onvifList = append(onvifList, map[string]any{
			"id": c.ID, "name": c.Name, "host": c.Host, "port": c.Port, "configured": true, "has_stream": c.RTSPURL != "", "has_ptz": c.HasPTZ,
		})
	}
	tvList := make([]map[string]any, 0, len(creds.SmartTVs))
	for _, tv := range creds.SmartTVs {
		tvList = append(tvList, map[string]any{
			"id": tv.ID, "name": tv.Name, "protocol": tv.Protocol, "host": tv.Host, "port": tv.Port, "paired": tv.ClientKey != "" || tv.Token != "" || tv.Protocol == "chromecast",
		})
	}
	computeList := make([]map[string]any, 0, len(creds.ComputeHosts))
	for _, h := range creds.ComputeHosts {
		computeList = append(computeList, map[string]any{
			"id": h.ID, "name": h.Name, "protocol": h.Protocol, "host": h.Host, "port": h.Port, "user": h.User, "mac": h.MAC,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"home_assistant": haStatus,
		"matter":         matterStatus,
		"miio_devices":   miioList,
		"onvif_cameras":  onvifList,
		"smart_tvs":      tvList,
		"compute_hosts":  computeList,
	})
}

func (s *Server) handleHubSubroutes(w http.ResponseWriter, r *http.Request) {
	s.requireAuth("config:write", func(w http.ResponseWriter, r *http.Request) {
		sub := strings.TrimPrefix(r.URL.Path, "/api/v1/hubs/")
		parts := strings.Split(strings.Trim(sub, "/"), "/")
		if len(parts) == 0 || parts[0] == "" {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "not_found"})
			return
		}
		hubKind := parts[0]
		itemID := ""
		if len(parts) > 1 {
			itemID = parts[1]
		}

		switch hubKind {
		case "home-assistant":
			s.handleHubHomeAssistant(w, r)
		case "matter":
			s.handleHubMatter(w, r)
		case "miio":
			s.handleHubMiIO(w, r, itemID)
		case "onvif":
			s.handleHubONVIF(w, r, itemID)
		case "tv":
			s.handleHubTV(w, r, itemID)
		case "compute":
			s.handleHubCompute(w, r, itemID)
		default:
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": "unknown_hub", "message": "unknown hub type: " + hubKind})
		}
	})(w, r)
}

func (s *Server) handleHubHomeAssistant(w http.ResponseWriter, r *http.Request) {
	if s.deps.HomeAssistant == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "adapter_unavailable"})
		return
	}
	if r.Method == http.MethodDelete {
		s.deps.HomeAssistant.Disconnect()
		if s.deps.Store != nil {
			_ = s.deps.Store.ClearHomeAssistant()
		}
		s.deps.Engine.SyncHubDevices("ha", nil)
		s.broadcastHubUpdate("home_assistant")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		URL   string `json:"url"`
		Token string `json:"token"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	devs, err := s.deps.HomeAssistant.Configure(r.Context(), req.URL, req.Token)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "ha_connect_failed", "message": err.Error()})
		return
	}
	if s.deps.Store != nil {
		_ = s.deps.Store.SetHomeAssistant(req.URL, req.Token)
	}
	s.deps.Engine.SyncHubDevices("ha", devs)
	// Register HA cameras for direct MJPEG/snapshot relay
	for _, d := range devs {
		if d.Kind == "camera" && d.EntityID != "" {
			if stURL, snURL, tok, ok := s.deps.HomeAssistant.CameraProxyInfo(d.EntityID); ok && s.deps.Stream != nil {
				_ = s.deps.Stream.RegisterSource(d.ID, stream.SourceConfig{
					StreamURL:   stURL,
					SnapshotURL: snURL,
					BearerToken: tok,
				})
			}
		}
	}
	s.broadcastHubUpdate("home_assistant")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"entity_count": len(devs),
		"devices":      s.deps.Engine.Devices(),
	})
}

func (s *Server) handleHubMatter(w http.ResponseWriter, r *http.Request) {
	if s.deps.Matter == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "adapter_unavailable"})
		return
	}
	if r.Method == http.MethodDelete {
		s.deps.Matter.Disconnect()
		if s.deps.Store != nil {
			_ = s.deps.Store.ClearMatter()
		}
		s.deps.Engine.SyncHubDevices("matter", nil)
		s.broadcastHubUpdate("matter")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		WSURL string `json:"ws_url"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	devs, err := s.deps.Matter.Configure(r.Context(), req.WSURL)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "matter_connect_failed", "message": err.Error()})
		return
	}
	if s.deps.Store != nil {
		_ = s.deps.Store.SetMatter(req.WSURL)
	}
	s.deps.Engine.SyncHubDevices("matter", devs)
	s.broadcastHubUpdate("matter")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"node_count": len(devs),
		"devices":    s.deps.Engine.Devices(),
	})
}

func (s *Server) handleHubMiIO(w http.ResponseWriter, r *http.Request, itemID string) {
	if r.Method == http.MethodDelete {
		if itemID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing_id"})
			return
		}
		if s.deps.Store != nil {
			_ = s.deps.Store.DeleteMiIO(itemID)
		}
		s.syncStoredMiIODevices()
		s.broadcastHubUpdate("miio")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": itemID})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		IP    string `json:"ip"`
		Port  int    `json:"port"`
		Token string `json:"token"`
		Model string `json:"model"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	if strings.TrimSpace(req.IP) == "" || len(strings.TrimSpace(req.Token)) != 32 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_miio_config", "message": "ip and 32-hex miio token are required"})
		return
	}
	var did uint32
	model := strings.TrimSpace(req.Model)
	if s.deps.MiIO != nil {
		if gotDID, gotModel, _, err := s.deps.MiIO.ProbeAndInfo(r.Context(), req.IP, req.Port, req.Token); err == nil {
			did = gotDID
			if model == "" {
				model = gotModel
			}
		} else {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "miio_probe_failed", "message": err.Error()})
			return
		}
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = "miio-" + strings.ReplaceAll(req.IP, ".", "-")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = firstNonEmptyStr(model, "Mi Home ("+req.IP+")")
	}
	if s.deps.Store != nil {
		if err := s.deps.Store.UpsertMiIO(store.MiIODeviceCreds{
			ID: id, Name: name, IP: req.IP, Token: strings.TrimSpace(req.Token), DID: did, Model: model,
		}); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "store_failed", "message": err.Error()})
			return
		}
	}
	s.syncStoredMiIODevices()
	s.broadcastHubUpdate("miio")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "model": model, "did": did})
}

func (s *Server) handleHubONVIF(w http.ResponseWriter, r *http.Request, itemID string) {
	if r.Method == http.MethodDelete {
		if itemID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing_id"})
			return
		}
		if s.deps.Store != nil {
			_ = s.deps.Store.DeleteONVIF(itemID)
		}
		if s.deps.Stream != nil {
			s.deps.Stream.UnregisterSource(itemID)
		}
		s.syncStoredONVIFCameras()
		s.broadcastHubUpdate("onvif")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": itemID})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		XAddr    string `json:"xaddr"`
		Username string `json:"username"`
		Password string `json:"password"`
		RTSPURL  string `json:"rtsp_url"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	if strings.TrimSpace(req.Host) == "" && strings.TrimSpace(req.XAddr) == "" && strings.TrimSpace(req.RTSPURL) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_onvif_config", "message": "host, xaddr, or rtsp_url is required"})
		return
	}
	if req.Port <= 0 {
		req.Port = 80
	}
	cam := store.ONVIFCameraCreds{
		ID:       strings.TrimSpace(req.ID),
		Name:     strings.TrimSpace(req.Name),
		Host:     strings.TrimSpace(req.Host),
		Port:     req.Port,
		XAddr:    strings.TrimSpace(req.XAddr),
		Username: strings.TrimSpace(req.Username),
		Password: req.Password,
		RTSPURL:  strings.TrimSpace(req.RTSPURL),
	}

	if cam.RTSPURL != "" {
		if err := config.ValidateStreamURL(cam.RTSPURL); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_rtsp_url", "message": err.Error()})
			return
		}
	} else if s.deps.ONVIF != nil {
		xaddr := cam.XAddr
		if xaddr == "" && cam.Host != "" {
			xaddr = fmt.Sprintf("http://%s/onvif/device_service", net.JoinHostPort(cam.Host, fmt.Sprintf("%d", cam.Port)))
		}
		probe, err := s.deps.ONVIF.ProbeCamera(r.Context(), xaddr, cam.Username, cam.Password)
		if err != nil {
			writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "onvif_probe_failed", "message": err.Error()})
			return
		}
		cam.XAddr = probe.DeviceXAddr
		cam.ProfileToken = probe.ProfileToken
		cam.RTSPURL = probe.RTSPURL
		cam.SnapshotURL = probe.SnapshotURL
		cam.HasPTZ = probe.HasPTZ
		cam.PTZXAddr = probe.PTZXAddr
	}

	if cam.ID == "" {
		cam.ID = "onvif-" + strings.ReplaceAll(firstNonEmptyStr(cam.Host, "cam"), ".", "-")
	}
	if cam.Name == "" {
		cam.Name = "ONVIF Camera (" + firstNonEmptyStr(cam.Host, cam.ID) + ")"
	}
	if s.deps.Store != nil {
		if err := s.deps.Store.UpsertONVIF(cam); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "store_failed", "message": err.Error()})
			return
		}
	}
	s.syncStoredONVIFCameras()
	s.broadcastHubUpdate("onvif")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"id":         cam.ID,
		"has_stream": cam.RTSPURL != "",
		"has_ptz":    cam.HasPTZ,
	})
}

func (s *Server) handleHubTV(w http.ResponseWriter, r *http.Request, itemID string) {
	if r.Method == http.MethodDelete {
		if itemID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing_id"})
			return
		}
		if s.deps.Store != nil {
			_ = s.deps.Store.DeleteSmartTV(itemID)
		}
		s.syncStoredTVs()
		s.broadcastHubUpdate("tv")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": itemID})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Protocol  string `json:"protocol"`
		Host      string `json:"host"`
		Port      int    `json:"port"`
		ClientKey string `json:"client_key"`
		Token     string `json:"token"`
		MAC       string `json:"mac"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	if req.Host == "" || (proto != "webos" && proto != "tizen" && proto != "chromecast" && proto != "airplay") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_tv_config", "message": "host and protocol (webos|tizen|chromecast|airplay) are required"})
		return
	}
	tv := store.SmartTVCreds{
		ID:        strings.TrimSpace(req.ID),
		Name:      strings.TrimSpace(req.Name),
		Protocol:  proto,
		Host:      strings.TrimSpace(req.Host),
		Port:      req.Port,
		ClientKey: strings.TrimSpace(req.ClientKey),
		Token:     strings.TrimSpace(req.Token),
		MAC:       discovery.NormalizeMAC(req.MAC),
	}

	switch proto {
	case "webos":
		if tv.Port <= 0 {
			tv.Port = 3000
		}
		if s.deps.WebOS != nil {
			key, err := s.deps.WebOS.Pair(r.Context(), tv.Host, tv.Port, tv.ClientKey)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "webos_pair_failed", "message": err.Error()})
				return
			}
			if key != "" {
				tv.ClientKey = key
			}
		}
	case "tizen":
		if tv.Port <= 0 {
			tv.Port = 8001
		}
		if s.deps.Tizen != nil {
			tok, err := s.deps.Tizen.Pair(r.Context(), tv.Host, tv.Port, tv.Token)
			if err != nil {
				writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "tizen_pair_failed", "message": err.Error()})
				return
			}
			if tok != "" {
				tv.Token = tok
			}
		}
	case "chromecast":
		if tv.Port <= 0 {
			tv.Port = 8009
		}
	case "airplay":
		if tv.Port <= 0 {
			tv.Port = 7000
		}
	}

	if tv.ID == "" {
		tv.ID = proto + "-" + strings.ReplaceAll(tv.Host, ".", "-")
	}
	if tv.Name == "" {
		tv.Name = strings.ToUpper(proto) + " TV (" + tv.Host + ")"
	}
	if s.deps.Store != nil {
		_ = s.deps.Store.UpsertSmartTV(tv)
	}
	s.syncStoredTVs()
	s.broadcastHubUpdate("tv")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": tv.ID, "protocol": tv.Protocol, "paired": true})
}

func (s *Server) handleHubCompute(w http.ResponseWriter, r *http.Request, itemID string) {
	if r.Method == http.MethodDelete {
		if itemID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "missing_id"})
			return
		}
		if s.deps.Store != nil {
			_ = s.deps.Store.DeleteComputeHost(itemID)
		}
		s.syncStoredComputeHosts()
		s.broadcastHubUpdate("compute")
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": itemID})
		return
	}
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, "POST, DELETE")
		return
	}
	var req struct {
		ID       string `json:"id"`
		Name     string `json:"name"`
		Protocol string `json:"protocol"`
		Host     string `json:"host"`
		Port     int    `json:"port"`
		User     string `json:"user"`
		MAC      string `json:"mac"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
		return
	}
	proto := strings.ToLower(strings.TrimSpace(req.Protocol))
	if proto != "ssh" && proto != "adb" && proto != "wol" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_compute_config", "message": "protocol must be ssh, adb, or wol"})
		return
	}
	if req.Port <= 0 {
		if proto == "ssh" {
			req.Port = 22
		} else if proto == "adb" {
			req.Port = 5555
		}
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		id = proto + "-" + strings.ReplaceAll(firstNonEmptyStr(req.Host, req.MAC), ".", "-")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.ToUpper(proto) + " Host (" + firstNonEmptyStr(req.Host, req.MAC) + ")"
	}
	h := store.ComputeHostCreds{
		ID:       id,
		Name:     name,
		Protocol: proto,
		Host:     strings.TrimSpace(req.Host),
		Port:     req.Port,
		User:     strings.TrimSpace(req.User),
		MAC:      discovery.NormalizeMAC(req.MAC),
	}
	if s.deps.Store != nil {
		_ = s.deps.Store.UpsertComputeHost(h)
	}
	s.syncStoredComputeHosts()
	s.broadcastHubUpdate("compute")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": h.ID})
}

func (s *Server) handleAnchorsRoot(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.requireAuth("telemetry:read", func(w http.ResponseWriter, r *http.Request) {
			var list []store.SpatialAnchor
			if s.deps.Store != nil {
				list = s.deps.Store.Anchors()
			}
			if list == nil {
				list = []store.SpatialAnchor{}
			}
			writeJSON(w, http.StatusOK, map[string]any{"anchors": list})
		})(w, r)
	case http.MethodPost:
		s.requireAuth("config:write", func(w http.ResponseWriter, r *http.Request) {
			if s.deps.Store == nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "store_unavailable"})
				return
			}
			var req store.SpatialAnchor
			if err := decodeJSONBody(r, &req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_json", "message": err.Error()})
				return
			}
			saved, err := s.deps.Store.UpsertAnchor(req)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_anchor", "message": err.Error()})
				return
			}
			s.broadcastHubUpdate("anchors")
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "anchor": saved})
		})(w, r)
	default:
		writeMethodNotAllowed(w, "GET, POST")
	}
}

func (s *Server) handleAnchorDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeMethodNotAllowed(w, http.MethodDelete)
		return
	}
	deviceID := strings.TrimPrefix(r.URL.Path, "/api/v1/anchors/")
	if deviceID == "" || strings.Contains(deviceID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid_device_id"})
		return
	}
	if s.deps.Store != nil {
		_ = s.deps.Store.DeleteAnchor(deviceID)
	}
	s.broadcastHubUpdate("anchors")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "device_id": deviceID})
}

func (s *Server) handleMJPEGStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	sub := strings.TrimPrefix(r.URL.Path, "/stream/")
	if !strings.HasSuffix(sub, ".mjpeg") || strings.Contains(sub, "/") {
		writeJSON(w, http.StatusNotFound, map[string]any{
			"ok":      false,
			"error":   "not_found",
			"message": "expected /stream/:deviceId.mjpeg",
		})
		return
	}
	deviceID := strings.TrimSuffix(sub, ".mjpeg")
	s.deps.Stream.ServeMJPEG(w, r, deviceID)
}

func (s *Server) handleActionConfirm(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req struct {
		DeviceID string `json:"device_id"`
		ActionID string `json:"action_id"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":      false,
			"error":   "invalid_json",
			"message": err.Error(),
		})
		return
	}
	sess := sessionFromContext(r.Context())
	ch, err := s.deps.Engine.RequestConfirmation(sess.ID, req.DeviceID, req.ActionID)
	if err != nil {
		var allowErr *actions.AllowlistError
		if errors.As(err, &allowErr) {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok":      false,
				"error":   "action_not_allowlisted",
				"message": err.Error(),
			})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]any{
			"ok":      false,
			"error":   "confirm_failed",
			"message": err.Error(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"confirm_token": ch.Token,
		"expires_at":    ch.ExpiresAt.UTC().Format(time.RFC3339),
		"device_id":     ch.DeviceID,
		"action_id":     ch.ActionID,
		"hold_ms":       ch.HoldMS,
	})
}

func (s *Server) handleActionExecute(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeMethodNotAllowed(w, http.MethodPost)
		return
	}
	var req actions.ExecuteRequest
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":      false,
			"error":   "invalid_json",
			"message": err.Error(),
		})
		return
	}

	sess := sessionFromContext(r.Context())
	res, err := s.deps.Engine.Execute(r.Context(), sess.ID, req)
	if err != nil {
		var allowErr *actions.AllowlistError
		if errors.As(err, &allowErr) {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok":      false,
				"error":   "action_not_allowlisted",
				"message": err.Error(),
			})
			return
		}
		var confirmErr *actions.ConfirmRequiredError
		if errors.As(err, &confirmErr) {
			resp := map[string]any{
				"ok":               false,
				"error":            "confirmation_required",
				"confirm_required": true,
				"message":          confirmErr.Error(),
			}
			if confirmErr.Challenge != nil {
				resp["confirm_token"] = confirmErr.Challenge.Token
				resp["expires_at"] = confirmErr.Challenge.ExpiresAt.UTC().Format(time.RFC3339)
				resp["hold_ms"] = confirmErr.Challenge.HoldMS
			}
			writeJSON(w, http.StatusPreconditionRequired, resp)
			return
		}
		var cdErr *actions.CooldownError
		if errors.As(err, &cdErr) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"ok":             false,
				"error":          "cooldown_active",
				"retry_after_ms": cdErr.RetryAfterMS,
				"ram_budget":     cdErr.Budget,
				"message":        cdErr.Error(),
			})
			return
		}
		var ramErr *actions.InsufficientRAMError
		if errors.As(err, &ramErr) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{
				"ok":           false,
				"error":        "insufficient_ram",
				"required_ram": ramErr.Required,
				"ram_budget":   ramErr.Budget,
				"message":      ramErr.Error(),
			})
			return
		}
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"ok":      false,
			"error":   "execution_failed",
			"message": err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleTelemetryWS(w http.ResponseWriter, r *http.Request) {
	ws, err := UpgradeWS(w, r)
	if err != nil {
		return
	}
	defer ws.Close()

	if err := ws.WriteJSON(s.deps.Hub.SnapshotEnvelope()); err != nil {
		return
	}

	subCh, unsub := s.deps.Hub.Subscribe()
	defer unsub()

	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			_, payload, err := ws.ReadMessage()
			if err != nil {
				return
			}
			var msg struct {
				Type string `json:"type"`
			}
			if json.Unmarshal(payload, &msg) == nil && msg.Type == "ping" {
				_ = ws.WriteJSON(s.deps.Hub.NextEnvelope("pong", map[string]any{}))
			}
		}
	}()

	pingTicker := time.NewTicker(20 * time.Second)
	defer pingTicker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case env, ok := <-subCh:
			if !ok {
				return
			}
			if err := ws.WriteJSON(env); err != nil {
				return
			}
		case <-pingTicker.C:
			if err := ws.WritePing(); err != nil {
				return
			}
		}
	}
}

// SyncPersistedHubs syncs all user-paired MiIO, ONVIF, SmartTV, and Compute devices from Store into Engine & Stream.
func (s *Server) SyncPersistedHubs() {
	s.syncStoredMiIODevices()
	s.syncStoredONVIFCameras()
	s.syncStoredTVs()
	s.syncStoredComputeHosts()
}

func (s *Server) syncStoredMiIODevices() {
	if s.deps.Store == nil {
		return
	}
	var out []adapters.HubDevice
	for _, m := range s.deps.Store.Credentials().MiIODevices {
		out = append(out, adapters.HubDevice{
			ID:               m.ID,
			Name:             m.Name,
			Kind:             "smart_node",
			Subtitle:         "Mi Home (miIO) · " + firstNonEmptyStr(m.Model, m.IP),
			Protocol:         "miio",
			Protocols:        []string{"miio"},
			OnboardingStatus: discovery.StatusConfigured,
			Host:             m.IP,
			IP:               m.IP,
			Port:             54321,
			Model:            m.Model,
			Actions:          adapters.DefaultActionsForDiscovered(discovery.Device{Protocol: "miio"}),
		})
	}
	s.deps.Engine.SyncHubDevices("miio", out)
}

func (s *Server) syncStoredONVIFCameras() {
	if s.deps.Store == nil {
		return
	}
	var out []adapters.HubDevice
	for _, c := range s.deps.Store.Credentials().ONVIFCameras {
		if s.deps.Stream != nil && (c.RTSPURL != "" || c.SnapshotURL != "") {
			_ = s.deps.Stream.RegisterSource(c.ID, stream.SourceConfig{
				StreamURL:   adapters.InjectURLCredentials(c.RTSPURL, c.Username, c.Password),
				SnapshotURL: c.SnapshotURL,
				Username:    c.Username,
				Password:    c.Password,
			})
		}
		out = append(out, adapters.HubDevice{
			ID:               c.ID,
			Name:             c.Name,
			Kind:             "camera",
			Subtitle:         "ONVIF / RTSP · " + firstNonEmptyStr(c.Host, c.ID),
			Protocol:         "onvif",
			Protocols:        []string{"onvif", "rtsp"},
			OnboardingStatus: discovery.StatusConfigured,
			Host:             c.Host,
			IP:               c.Host,
			Port:             c.Port,
			HasVideo:         c.RTSPURL != "" || c.SnapshotURL != "",
			RTSPURL:          c.RTSPURL,
			Actions:          adapters.DefaultActionsForDiscovered(discovery.Device{Protocol: "onvif"}),
		})
	}
	s.deps.Engine.SyncHubDevices("onvif", out)
}

func (s *Server) syncStoredTVs() {
	if s.deps.Store == nil {
		return
	}
	var out []adapters.HubDevice
	for _, tv := range s.deps.Store.Credentials().SmartTVs {
		out = append(out, adapters.HubDevice{
			ID:               tv.ID,
			Name:             tv.Name,
			Kind:             "tv",
			Subtitle:         strings.ToUpper(tv.Protocol) + " · " + tv.Host,
			Protocol:         tv.Protocol,
			Protocols:        []string{tv.Protocol},
			OnboardingStatus: discovery.StatusConfigured,
			Host:             tv.Host,
			IP:               tv.Host,
			Port:             tv.Port,
			MAC:              tv.MAC,
			Actions:          adapters.DefaultActionsForDiscovered(discovery.Device{Protocol: tv.Protocol, MAC: tv.MAC}),
		})
	}
	s.deps.Engine.SyncHubDevices("tv", out)
}

func (s *Server) syncStoredComputeHosts() {
	if s.deps.Store == nil {
		return
	}
	var out []adapters.HubDevice
	for _, h := range s.deps.Store.Credentials().ComputeHosts {
		out = append(out, adapters.HubDevice{
			ID:               h.ID,
			Name:             h.Name,
			Kind:             "compute",
			Subtitle:         strings.ToUpper(h.Protocol) + " · " + firstNonEmptyStr(h.Host, h.MAC),
			Protocol:         h.Protocol,
			Protocols:        []string{h.Protocol},
			OnboardingStatus: discovery.StatusConfigured,
			Host:             h.Host,
			IP:               h.Host,
			Port:             h.Port,
			MAC:              h.MAC,
			Actions:          adapters.DefaultActionsForDiscovered(discovery.Device{Protocol: h.Protocol, MAC: h.MAC}),
		})
	}
	s.deps.Engine.SyncHubDevices("compute", out)
}

func (s *Server) broadcastHubUpdate(hub string) {
	if s.deps.Hub != nil {
		s.deps.Hub.BroadcastDiscoveryUpdate(map[string]any{
			"hub":        hub,
			"updated_at": time.Now().UTC().Format(time.RFC3339),
		})
	}
}

func firstNonEmptyStr(a, b string) string {
	if strings.TrimSpace(a) != "" {
		return a
	}
	return b
}

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 128<<10))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}

func writeMethodNotAllowed(w http.ResponseWriter, allowed string) {
	w.Header().Set("Allow", allowed)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"ok":      false,
		"error":   "method_not_allowed",
		"message": "expected HTTP " + allowed,
	})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
