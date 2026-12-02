package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/actions"
	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/pairing"
	"github.com/Boulea7/netsight-mr/bridge/internal/stream"
	"github.com/Boulea7/netsight-mr/bridge/internal/telemetry"
)

const (
	// ServiceName identifies this bridge service in health checks.
	ServiceName = "netdeck-bridge"
	// ServiceVersion is the protocol & binary version string.
	ServiceVersion = "0.1.0"
)

type ctxKeySession struct{}

// Dependencies bundles the runtime subsystems wired into the HTTP/WS server.
type Dependencies struct {
	Config    *config.Config
	Pairing   *pairing.Manager
	Engine    *actions.Engine
	Collector *telemetry.Collector
	Hub       *telemetry.Hub
	Stream    *stream.Manager
	DemoMode  bool
}

// Server serves the NetSight MR REST API, WebSocket telemetry stream, and MJPEG video endpoints.
type Server struct {
	deps   Dependencies
	router http.Handler
}

// New constructs a configured HTTP/WebSocket handler.
func New(deps Dependencies) *Server {
	s := &Server{deps: deps}
	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("/api/v1/health", s.handleHealth)
	mux.HandleFunc("/api/v1/pair/claim", s.handlePairClaim)

	// Authenticated REST & stream endpoints
	mux.HandleFunc("/api/v1/devices", s.requireAuth("telemetry:read", s.handleDevices))
	mux.HandleFunc("/api/v1/devices/", s.handleDeviceSubroutes)
	mux.HandleFunc("/api/v1/actions/confirm", s.requireAuth("actions:execute", s.handleActionConfirm))
	mux.HandleFunc("/api/v1/actions/execute", s.requireAuth("actions:execute", s.handleActionExecute))
	mux.HandleFunc("/stream/", s.requireAuth("stream:read", s.handleMJPEGStream))
	mux.HandleFunc("/ws/telemetry", s.requireAuth("telemetry:read", s.handleTelemetryWS))

	s.router = s.withCORS(mux)
	return s
}

// Handler returns the root http.Handler with CORS enabled.
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) withCORS(next http.Handler) http.Handler {
	allowOrigin := "*"
	if s.deps.Config != nil && s.deps.Config.Server.CORSAllowOrigin != "" {
		allowOrigin = s.deps.Config.Server.CORSAllowOrigin
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if allowOrigin == "*" {
			w.Header().Set("Access-Control-Allow-Origin", "*")
		} else if origin != "" && origin == allowOrigin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
		} else {
			w.Header().Set("Access-Control-Allow-Origin", allowOrigin)
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
		w.Header().Set("Access-Control-Max-Age", "86400")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		tok := pairing.ExtractToken(r)
		sess, ok := s.deps.Pairing.ValidateToken(tok)
		if !ok {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"ok":      false,
				"error":   "unauthorized",
				"message": "valid Bearer session token required; claim one via POST /api/v1/pair/claim",
			})
			return
		}
		if scope != "" && !sess.HasScope(scope) {
			writeJSON(w, http.StatusForbidden, map[string]any{
				"ok":      false,
				"error":   "insufficient_scope",
				"message": "session lacks required scope: " + scope,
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
	mode := "live"
	resp := map[string]any{
		"status":        "ok",
		"ok":            true,
		"service":       ServiceName,
		"version":       ServiceVersion,
		"mode":          mode,
		"pair_required": true,
		"devices_count": len(s.deps.Engine.Devices()),
		"ws_path":       "/ws/telemetry",
	}
	if s.deps.DemoMode {
		resp["mode"] = "demo"
		code, _ := s.deps.Pairing.CurrentCode()
		// Demo pairing code hint is ONLY exposed in explicit --demo mode, never in live mode.
		resp["demo_pair_code"] = code
	}
	writeJSON(w, http.StatusOK, resp)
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
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"ok":      false,
			"error":   "invalid_json",
			"message": err.Error(),
		})
		return
	}
	sess, err := s.deps.Pairing.Claim(req.Code, req.ClientName, req.Platform)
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
	mode := "live"
	if s.deps.DemoMode {
		mode = "demo"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      sess.Token,
		"expires_at": sess.ExpiresAt.UTC().Format(time.RFC3339),
		"scopes":     sess.Scopes,
		"session_id": sess.ID,
		"mode":       mode,
	})
}

func (s *Server) handleDevices(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeMethodNotAllowed(w, http.MethodGet)
		return
	}
	mode := "live"
	if s.deps.DemoMode {
		mode = "demo"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"mode":       mode,
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
		"ram_budget": s.deps.Engine.RAMBudget(),
		"host":       s.deps.Collector.SampleHost(),
		"devices":    s.deps.Engine.Devices(),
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
		s.requireAuth("stream:read", func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				writeMethodNotAllowed(w, http.MethodGet)
				return
			}
			s.deps.Stream.ServeSnapshot(w, r, deviceID)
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

	// Send initial full telemetry snapshot immediately on connect.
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

func decodeJSONBody(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 64<<10))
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
