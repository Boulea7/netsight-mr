package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

// HomeAssistantAdapter implements real Home Assistant REST + WebSocket APIs:
//   - /api/websocket: auth, get_states, config/area_registry/list, subscribe_events(state_changed),
//     call_service (light/switch/climate/media_player/lock/scene), camera/webrtc_offer
//   - REST: /api/, /api/states, /api/services/<domain>/<service>, /api/camera_proxy/<entity_id>,
//     /api/camera_proxy_stream/<entity_id>
//   - Auto-detects ha_xiaomi_home & Matter entities exposed via Home Assistant!
type HomeAssistantAdapter struct {
	httpClient *http.Client
	onChange   func(StateChangeEvent)

	mu         sync.RWMutex
	baseURL    string
	token      string
	connected  bool
	lastErr    string
	areas      map[string]string // area_id -> area name
	entities   map[string]haEntityState
	cancelSub  context.CancelFunc
	msgCounter atomic.Int64
}

type haEntityState struct {
	EntityID    string         `json:"entity_id"`
	State       string         `json:"state"`
	Attributes  map[string]any `json:"attributes"`
	LastChanged string         `json:"last_changed"`
	LastUpdated string         `json:"last_updated"`
}

// NewHomeAssistantAdapter constructs a real Home Assistant adapter.
func NewHomeAssistantAdapter(client *http.Client, onChange func(StateChangeEvent)) *HomeAssistantAdapter {
	if client == nil {
		client = &http.Client{Timeout: 8 * time.Second}
	}
	return &HomeAssistantAdapter{
		httpClient: client,
		onChange:   onChange,
		areas:      make(map[string]string),
		entities:   make(map[string]haEntityState),
	}
}

func (a *HomeAssistantAdapter) Name() string { return "homeassistant" }
func (a *HomeAssistantAdapter) Protocols() []string {
	return []string{"home_assistant", "homeassistant", "ha_xiaomi_home"}
}

func (a *HomeAssistantAdapter) Status() AdapterStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return AdapterStatus{
		Name:        a.Name(),
		Configured:  a.baseURL != "" && a.token != "",
		Connected:   a.connected,
		Endpoint:    a.baseURL,
		DeviceCount: len(a.entities),
		Error:       a.lastErr,
	}
}

// Configure validates connectivity against a real Home Assistant instance, fetches areas & states
// via /api/websocket (with REST fallback), and starts the live state_changed subscriber loop.
func (a *HomeAssistantAdapter) Configure(ctx context.Context, rawURL, token string) ([]HubDevice, error) {
	u, err := normalizeHTTPBaseURL(rawURL)
	if err != nil {
		return nil, err
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return nil, errors.New("home assistant access token is required")
	}

	// Verify REST /api/ first
	if err := a.pingREST(ctx, u, token); err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.connected = false
		a.mu.Unlock()
		return nil, fmt.Errorf("home assistant auth/health check failed: %w", err)
	}

	// Fetch states + area registry over WebSocket (falling back to REST /api/states if WS unavailable)
	states, areas, wsErr := a.fetchViaWS(ctx, u, token)
	if wsErr != nil {
		var restErr error
		states, restErr = a.fetchStatesREST(ctx, u, token)
		if restErr != nil {
			a.mu.Lock()
			a.lastErr = restErr.Error()
			a.connected = false
			a.mu.Unlock()
			return nil, fmt.Errorf("fetch home assistant states: %w", restErr)
		}
		areas = map[string]string{}
	}

	a.mu.Lock()
	if a.cancelSub != nil {
		a.cancelSub()
	}
	a.baseURL = u
	a.token = token
	a.connected = true
	a.lastErr = ""
	a.areas = areas
	a.entities = make(map[string]haEntityState, len(states))
	for _, st := range states {
		if isSupportedHADomain(st.EntityID) {
			a.entities[st.EntityID] = st
		}
	}
	subCtx, cancel := context.WithCancel(context.Background())
	a.cancelSub = cancel
	a.mu.Unlock()

	// Start background WS state_changed subscriber
	go a.runEventSubscription(subCtx, u, token)

	return a.Devices(), nil
}

// Disconnect stops any active WS subscription and clears credentials in memory.
func (a *HomeAssistantAdapter) Disconnect() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancelSub != nil {
		a.cancelSub()
		a.cancelSub = nil
	}
	a.baseURL = ""
	a.token = ""
	a.connected = false
	a.lastErr = ""
	a.entities = make(map[string]haEntityState)
	a.areas = make(map[string]string)
}

// CameraProxyRequest returns the authenticated upstream HA camera_proxy_stream and snapshot URLs + Bearer token
// for internal bridge stream relay (never exposed raw to unauthenticated callers).
func (a *HomeAssistantAdapter) CameraProxyInfo(entityID string) (streamURL, snapshotURL, bearerToken string, ok bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.baseURL == "" || a.token == "" || !strings.HasPrefix(entityID, "camera.") {
		return "", "", "", false
	}
	return a.baseURL + "/api/camera_proxy_stream/" + url.PathEscape(entityID),
		a.baseURL + "/api/camera_proxy/" + url.PathEscape(entityID),
		a.token,
		true
}

// CameraWebRTCOffer forwards a client WebRTC SDP offer to Home Assistant's `camera/webrtc_offer` WS command
// and returns the camera's real SDP answer.
func (a *HomeAssistantAdapter) CameraWebRTCOffer(ctx context.Context, entityID, offerSDP string) (string, error) {
	a.mu.RLock()
	baseURL, token := a.baseURL, a.token
	a.mu.RUnlock()
	if baseURL == "" || token == "" {
		return "", errors.New("home assistant is not configured")
	}
	wsURL, err := toWSURL(baseURL, "/api/websocket")
	if err != nil {
		return "", err
	}
	conn, err := a.dialAndAuthWS(ctx, wsURL, token)
	if err != nil {
		return "", err
	}
	defer conn.Close()

	id := a.msgCounter.Add(1)
	if err := conn.WriteJSON(map[string]any{
		"id":        id,
		"type":      "camera/webrtc_offer",
		"entity_id": entityID,
		"offer":     offerSDP,
	}); err != nil {
		return "", err
	}

	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	for i := 0; i < 8; i++ {
		var msg struct {
			ID      int64 `json:"id"`
			Type    string `json:"type"`
			Success bool   `json:"success"`
			Result  struct {
				Answer string `json:"answer"`
			} `json:"result"`
			Event struct {
				Type   string `json:"type"`
				Answer string `json:"answer"`
			} `json:"event"`
			Error *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return "", fmt.Errorf("read webrtc answer: %w", err)
		}
		if msg.ID != id {
			continue
		}
		if msg.Error != nil {
			return "", fmt.Errorf("HA webrtc_offer error (%s): %s", msg.Error.Code, msg.Error.Message)
		}
		if msg.Result.Answer != "" {
			return msg.Result.Answer, nil
		}
		if msg.Event.Answer != "" {
			return msg.Event.Answer, nil
		}
	}
	return "", errors.New("home assistant did not return a WebRTC SDP answer")
}

// Devices converts all imported Home Assistant entities into HubDevice records with truthful actions.
func (a *HomeAssistantAdapter) Devices() []HubDevice {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]HubDevice, 0, len(a.entities))
	for _, st := range a.entities {
		out = append(out, a.entityToHubDeviceLocked(st))
	}
	return out
}

// Execute runs a real Home Assistant service call (via REST /api/services/<domain>/<service>)
// or state refresh for the targeted HA entity.
func (a *HomeAssistantAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	a.mu.RLock()
	baseURL, token := a.baseURL, a.token
	a.mu.RUnlock()
	if baseURL == "" || token == "" {
		return nil, errors.New("home assistant hub is not configured")
	}

	entityID := target.EntityID
	if entityID == "" && target.Metadata != nil {
		entityID, _ = target.Metadata["entity_id"].(string)
	}
	if entityID == "" {
		entityID = strings.TrimPrefix(target.ID, "ha-")
	}
	domain := haDomain(entityID)
	if domain == "" {
		return nil, fmt.Errorf("invalid Home Assistant entity_id %q", entityID)
	}

	if action == "refresh" || action == "inspect" {
		st, err := a.fetchSingleStateREST(ctx, baseURL, token, entityID)
		if err != nil {
			return nil, err
		}
		a.mu.Lock()
		a.entities[entityID] = st
		a.mu.Unlock()
		return &ActionResult{
			Output: fmt.Sprintf("%s state=%s", entityID, st.State),
			State:  haEntityStateMap(st),
		}, nil
	}

	serviceDomain, serviceName, svcData := mapHAActionToService(domain, entityID, action, params)
	if serviceDomain == "" || serviceName == "" {
		return nil, fmt.Errorf("unsupported Home Assistant action %q for domain %q", action, domain)
	}

	if err := a.callServiceREST(ctx, baseURL, token, serviceDomain, serviceName, svcData); err != nil {
		return nil, err
	}

	// Read back real updated entity state after service call
	updatedState := map[string]any{"last_service": serviceDomain + "." + serviceName}
	if st, err := a.fetchSingleStateREST(ctx, baseURL, token, entityID); err == nil {
		a.mu.Lock()
		a.entities[entityID] = st
		a.mu.Unlock()
		updatedState = haEntityStateMap(st)
	}
	return &ActionResult{
		Output: fmt.Sprintf("Home Assistant %s.%s executed on %s", serviceDomain, serviceName, entityID),
		State:  updatedState,
	}, nil
}

func (a *HomeAssistantAdapter) pingREST(ctx context.Context, baseURL, token string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/", nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("invalid Home Assistant access token (HTTP 401/403)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Home Assistant /api/ returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (a *HomeAssistantAdapter) fetchStatesREST(ctx context.Context, baseURL, token string) ([]haEntityState, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/states", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HA /api/states returned HTTP %d", resp.StatusCode)
	}
	var states []haEntityState
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&states); err != nil {
		return nil, err
	}
	return states, nil
}

func (a *HomeAssistantAdapter) fetchSingleStateREST(ctx context.Context, baseURL, token, entityID string) (haEntityState, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/api/states/"+url.PathEscape(entityID), nil)
	if err != nil {
		return haEntityState{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return haEntityState{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return haEntityState{}, fmt.Errorf("HA state read HTTP %d", resp.StatusCode)
	}
	var st haEntityState
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&st); err != nil {
		return haEntityState{}, err
	}
	return st, nil
}

func (a *HomeAssistantAdapter) callServiceREST(ctx context.Context, baseURL, token, domain, service string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	endpoint := fmt.Sprintf("%s/api/services/%s/%s", baseURL, url.PathEscape(domain), url.PathEscape(service))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("HA service %s.%s failed (HTTP %d): %s", domain, service, resp.StatusCode, strings.TrimSpace(string(b)))
	}
	return nil
}

func (a *HomeAssistantAdapter) dialAndAuthWS(ctx context.Context, wsURL, token string) (*wsclient.Conn, error) {
	conn, err := wsclient.Dial(ctx, wsURL, &wsclient.DialOptions{
		InsecureSkipVerify: true,
		Timeout:            6 * time.Second,
	})
	if err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello struct {
		Type string `json:"type"`
	}
	if err := conn.ReadJSON(&hello); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read HA auth_required: %w", err)
	}
	if hello.Type != "auth_required" {
		_ = conn.Close()
		return nil, fmt.Errorf("unexpected HA WS greeting %q", hello.Type)
	}
	if err := conn.WriteJSON(map[string]any{
		"type":         "auth",
		"access_token": token,
	}); err != nil {
		_ = conn.Close()
		return nil, err
	}
	var authResp struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	if err := conn.ReadJSON(&authResp); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("read HA auth response: %w", err)
	}
	if authResp.Type != "auth_ok" {
		_ = conn.Close()
		return nil, fmt.Errorf("HA WebSocket auth rejected: %s", authResp.Message)
	}
	_ = conn.SetReadDeadline(time.Time{})
	return conn, nil
}

func (a *HomeAssistantAdapter) fetchViaWS(ctx context.Context, baseURL, token string) ([]haEntityState, map[string]string, error) {
	wsURL, err := toWSURL(baseURL, "/api/websocket")
	if err != nil {
		return nil, nil, err
	}
	conn, err := a.dialAndAuthWS(ctx, wsURL, token)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close()

	statesID := a.msgCounter.Add(1)
	if err := conn.WriteJSON(map[string]any{"id": statesID, "type": "get_states"}); err != nil {
		return nil, nil, err
	}
	areasID := a.msgCounter.Add(1)
	if err := conn.WriteJSON(map[string]any{"id": areasID, "type": "config/area_registry/list"}); err != nil {
		return nil, nil, err
	}

	var states []haEntityState
	areas := make(map[string]string)
	gotStates, gotAreas := false, false
	_ = conn.SetReadDeadline(time.Now().Add(6 * time.Second))
	for i := 0; i < 6 && (!gotStates || !gotAreas); i++ {
		var raw struct {
			ID      int64           `json:"id"`
			Type    string          `json:"type"`
			Success bool            `json:"success"`
			Result  json.RawMessage `json:"result"`
		}
		if err := conn.ReadJSON(&raw); err != nil {
			return nil, nil, err
		}
		if raw.ID == statesID && raw.Success {
			_ = json.Unmarshal(raw.Result, &states)
			gotStates = true
		} else if raw.ID == areasID {
			if raw.Success {
				var areaList []struct {
					AreaID string `json:"area_id"`
					Name   string `json:"name"`
				}
				if json.Unmarshal(raw.Result, &areaList) == nil {
					for _, ar := range areaList {
						areas[ar.AreaID] = ar.Name
					}
				}
			}
			gotAreas = true
		}
	}
	return states, areas, nil
}

func (a *HomeAssistantAdapter) runEventSubscription(ctx context.Context, baseURL, token string) {
	wsURL, err := toWSURL(baseURL, "/api/websocket")
	if err != nil {
		return
	}
	backoff := 2 * time.Second
	for {
		if ctx.Err() != nil {
			return
		}
		conn, derr := a.dialAndAuthWS(ctx, wsURL, token)
		if derr != nil {
			a.mu.Lock()
			a.connected = false
			a.lastErr = derr.Error()
			a.mu.Unlock()
			select {
			case <-ctx.Done():
				return
			case <-time.After(backoff):
				if backoff < 30*time.Second {
					backoff *= 2
				}
				continue
			}
		}
		backoff = 2 * time.Second
		a.mu.Lock()
		a.connected = true
		a.lastErr = ""
		a.mu.Unlock()

		subID := a.msgCounter.Add(1)
		_ = conn.WriteJSON(map[string]any{
			"id":         subID,
			"type":       "subscribe_events",
			"event_type": "state_changed",
		})

		doneRead := make(chan struct{})
		go func() {
			defer close(doneRead)
			for {
				var msg struct {
					Type  string `json:"type"`
					Event struct {
						EventType string `json:"event_type"`
						Data      struct {
							EntityID string         `json:"entity_id"`
							NewState *haEntityState `json:"new_state"`
						} `json:"data"`
					} `json:"event"`
				}
				if err := conn.ReadJSON(&msg); err != nil {
					return
				}
				if msg.Type == "event" && msg.Event.EventType == "state_changed" && msg.Event.Data.NewState != nil {
					st := *msg.Event.Data.NewState
					if !isSupportedHADomain(st.EntityID) {
						continue
					}
					a.mu.Lock()
					a.entities[st.EntityID] = st
					a.mu.Unlock()
					if a.onChange != nil {
						a.onChange(StateChangeEvent{
							DeviceID: "ha-" + sanitizeEntityID(st.EntityID),
							Protocol: "home_assistant",
							Status:   haStatusFromState(st.State),
							State:    haEntityStateMap(st),
						})
					}
				}
			}
		}()

		select {
		case <-ctx.Done():
			_ = conn.Close()
			<-doneRead
			return
		case <-doneRead:
			_ = conn.Close()
		}
	}
}

func (a *HomeAssistantAdapter) entityToHubDeviceLocked(st haEntityState) HubDevice {
	domain := haDomain(st.EntityID)
	friendly, _ := st.Attributes["friendly_name"].(string)
	if friendly == "" {
		friendly = st.EntityID
	}
	proto := "home_assistant"
	protos := []string{"home_assistant"}
	lowEntity := strings.ToLower(st.EntityID + " " + fmt.Sprint(st.Attributes["attribution"]) + " " + fmt.Sprint(st.Attributes["model"]))
	if strings.Contains(lowEntity, "xiaomi") || strings.Contains(lowEntity, "miio") || strings.Contains(lowEntity, "mijia") {
		protos = append(protos, "ha_xiaomi_home", "miio")
	}
	if strings.Contains(lowEntity, "matter") {
		protos = append(protos, "matter")
	}

	kind := "smart_node"
	switch domain {
	case "camera":
		kind = "camera"
	case "media_player":
		kind = "media"
	}

	areaName := ""
	if areaID, ok := st.Attributes["area_id"].(string); ok {
		areaName = a.areas[areaID]
	}

	devID := "ha-" + sanitizeEntityID(st.EntityID)
	dev := HubDevice{
		ID:               devID,
		Name:             friendly,
		Kind:             kind,
		Subtitle:         fmt.Sprintf("Home Assistant · %s (%s)", domain, st.State),
		Protocol:         proto,
		Protocols:        protos,
		OnboardingStatus: discovery.StatusConfigured,
		Area:             areaName,
		EntityID:         st.EntityID,
		HasVideo:         domain == "camera",
		WHEPEnabled:      domain == "camera",
		State:            haEntityStateMap(st),
		Metrics:          map[string]any{},
		Metadata:         map[string]any{"entity_id": st.EntityID, "domain": domain},
		Actions:          actionsForHAEntity(domain),
	}
	if b, ok := st.Attributes["brightness"]; ok {
		dev.Metrics["brightness"] = b
	}
	if t, ok := st.Attributes["current_temperature"]; ok {
		dev.Metrics["current_temperature"] = t
	}
	if v, ok := st.Attributes["volume_level"]; ok {
		dev.Metrics["volume_level"] = v
	}
	return dev
}

func actionsForHAEntity(domain string) []config.ActionConfig {
	base := []config.ActionConfig{
		{
			ID:          "ha-refresh",
			Label:       "Refresh State",
			Description: "Query live entity state from Home Assistant",
			Tier:        1,
			RAMCost:     2,
			CooldownSec: 2,
			Handler:     "homeassistant",
			Args:        []string{"refresh"},
		},
	}
	switch domain {
	case "light":
		return append(base,
			config.ActionConfig{ID: "ha-toggle", Label: "Toggle Light", Description: "Call light.toggle", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"toggle"}},
			config.ActionConfig{ID: "ha-turn-on", Label: "Turn On", Description: "Call light.turn_on (supports brightness_pct)", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"turn_on"}},
			config.ActionConfig{ID: "ha-turn-off", Label: "Turn Off", Description: "Call light.turn_off", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"turn_off"}},
		)
	case "switch":
		return append(base,
			config.ActionConfig{ID: "ha-toggle", Label: "Toggle Switch", Description: "Call switch.toggle", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"toggle"}},
			config.ActionConfig{ID: "ha-turn-off", Label: "Cut Power", Description: "Turn off switch (Hold 1.5s to confirm)", Tier: 3, RAMCost: 6, CooldownSec: 5, RequiresConfirm: true, Handler: "homeassistant", Args: []string{"turn_off"}},
		)
	case "climate":
		return append(base,
			config.ActionConfig{ID: "ha-set-temp", Label: "Set Temperature", Description: "Call climate.set_temperature", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "homeassistant", Args: []string{"set_temperature"}},
			config.ActionConfig{ID: "ha-turn-off", Label: "HVAC Off", Description: "Call climate.turn_off", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "homeassistant", Args: []string{"turn_off"}},
		)
	case "media_player":
		return append(base,
			config.ActionConfig{ID: "ha-play-pause", Label: "Play / Pause", Description: "Call media_player.media_play_pause", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"play_pause"}},
			config.ActionConfig{ID: "ha-mute", Label: "Mute", Description: "Call media_player.volume_mute", Tier: 2, RAMCost: 4, CooldownSec: 2, Handler: "homeassistant", Args: []string{"mute"}},
			config.ActionConfig{ID: "ha-turn-off", Label: "Power Off", Description: "Turn off media player (Hold 1.5s to confirm)", Tier: 3, RAMCost: 6, CooldownSec: 5, RequiresConfirm: true, Handler: "homeassistant", Args: []string{"turn_off"}},
		)
	case "lock":
		return append(base,
			config.ActionConfig{ID: "ha-lock", Label: "Lock", Description: "Call lock.lock", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "homeassistant", Args: []string{"lock"}},
			config.ActionConfig{ID: "ha-unlock", Label: "Unlock Door", Description: "Call lock.unlock (Hold 1.5s to confirm)", Tier: 3, RAMCost: 6, CooldownSec: 8, RequiresConfirm: true, Handler: "homeassistant", Args: []string{"unlock"}},
		)
	case "scene":
		return append(base,
			config.ActionConfig{ID: "ha-activate", Label: "Activate Scene", Description: "Call scene.turn_on", Tier: 2, RAMCost: 4, CooldownSec: 3, Handler: "homeassistant", Args: []string{"turn_on"}},
		)
	case "camera":
		return base
	default:
		return base
	}
}

func mapHAActionToService(domain, entityID, action string, params map[string]any) (string, string, map[string]any) {
	data := map[string]any{"entity_id": entityID}
	for k, v := range params {
		if k != "entity_id" {
			data[k] = v
		}
	}
	switch action {
	case "toggle", "ha-toggle":
		return domain, "toggle", data
	case "turn_on", "ha-turn-on", "ha-activate":
		return domain, "turn_on", data
	case "turn_off", "ha-turn-off":
		return domain, "turn_off", data
	case "play_pause", "ha-play-pause":
		return "media_player", "media_play_pause", data
	case "mute", "ha-mute":
		if _, ok := data["is_volume_muted"]; !ok {
			data["is_volume_muted"] = true
		}
		return "media_player", "volume_mute", data
	case "set_temperature", "ha-set-temp":
		return "climate", "set_temperature", data
	case "lock", "ha-lock":
		return "lock", "lock", data
	case "unlock", "ha-unlock":
		return "lock", "unlock", data
	default:
		return domain, action, data
	}
}

func isSupportedHADomain(entityID string) bool {
	switch haDomain(entityID) {
	case "light", "switch", "climate", "media_player", "lock", "scene", "camera":
		return true
	default:
		return false
	}
}

func haDomain(entityID string) string {
	if idx := strings.IndexByte(entityID, '.'); idx > 0 {
		return entityID[:idx]
	}
	return ""
}

func haEntityStateMap(st haEntityState) map[string]any {
	out := map[string]any{
		"entity_id":    st.EntityID,
		"state":        st.State,
		"last_updated": st.LastUpdated,
	}
	for _, k := range []string{"brightness", "color_temp_kelvin", "hvac_action", "current_temperature", "temperature", "media_title", "volume_level", "is_volume_muted"} {
		if v, ok := st.Attributes[k]; ok {
			out[k] = v
		}
	}
	return out
}

func haStatusFromState(s string) string {
	if s == "unavailable" || s == "unknown" {
		return "offline"
	}
	return "online"
}

func sanitizeEntityID(entityID string) string {
	return strings.ReplaceAll(strings.ToLower(entityID), ".", "-")
}

func normalizeHTTPBaseURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("URL is required")
	}
	if !strings.HasPrefix(raw, "http://") && !strings.HasPrefix(raw, "https://") {
		raw = "http://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid URL %q", raw)
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func toWSURL(httpBase, path string) (string, error) {
	u, err := url.Parse(httpBase)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(u.Scheme, "https") {
		u.Scheme = "wss"
	} else {
		u.Scheme = "ws"
	}
	u.Path = strings.TrimRight(u.Path, "/") + path
	return u.String(), nil
}
