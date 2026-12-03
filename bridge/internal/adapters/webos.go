package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

// WebOSAdapter implements real LG webOS SSAP WebSocket control over :3000 (ws) and :3001 (wss).
// Supports register/client-key pairing, createToast, setMute, setVolume, getVolume,
// getForegroundAppInfo, launch, and turnOff (Tier-3 confirmed).
type WebOSAdapter struct {
	store  *store.Store
	reqSeq atomic.Int64
}

// NewWebOSAdapter constructs an LG webOS SSAP adapter.
func NewWebOSAdapter(st *store.Store) *WebOSAdapter {
	return &WebOSAdapter{store: st}
}

func (a *WebOSAdapter) Name() string        { return "webos" }
func (a *WebOSAdapter) Protocols() []string { return []string{"webos", "lg_webos"} }

func (a *WebOSAdapter) Status() AdapterStatus {
	cnt := 0
	if a.store != nil {
		for _, tv := range a.store.Credentials().SmartTVs {
			if tv.Protocol == "webos" {
				cnt++
			}
		}
	}
	return AdapterStatus{Name: a.Name(), Configured: cnt > 0, Connected: cnt > 0, DeviceCount: cnt}
}

// Pair initiates an LG webOS SSAP PROMPT registration handshake and returns the persisted client-key
// once accepted on the TV screen.
func (a *WebOSAdapter) Pair(ctx context.Context, host string, port int, existingKey string) (string, error) {
	conn, err := a.dialWebOS(ctx, host, port)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	return a.register(ctx, conn, existingKey)
}

// Execute runs real SSAP commands against an LG webOS TV.
func (a *WebOSAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("webOS target host is required")
	}
	port := target.Port
	if port <= 0 {
		port = 3000
	}
	clientKey := a.findClientKey(target)

	conn, err := a.dialWebOS(ctx, host, port)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	newKey, err := a.register(ctx, conn, clientKey)
	if err != nil {
		return nil, err
	}
	if newKey != "" && newKey != clientKey && a.store != nil {
		_ = a.store.UpsertSmartTV(store.SmartTVCreds{
			ID:        target.ID,
			Name:      target.Name,
			Protocol:  "webos",
			Host:      host,
			Port:      port,
			ClientKey: newKey,
			MAC:       target.MAC,
		})
	}

	switch action {
	case "status", "webos-volume":
		vol, err := a.ssapRequest(conn, "ssap://audio/getVolume", nil)
		if err != nil {
			return nil, err
		}
		app, _ := a.ssapRequest(conn, "ssap://com.webos.applicationManager/getForegroundAppInfo", nil)
		state := map[string]any{"volume": vol["volume"], "muted": vol["muted"]}
		if appID, ok := app["appId"]; ok {
			state["foreground_app"] = appID
		}
		return &ActionResult{
			Output: fmt.Sprintf("LG webOS volume=%v muted=%v app=%v", vol["volume"], vol["muted"], app["appId"]),
			State:  state,
		}, nil

	case "toast", "webos-toast":
		msg, _ := params["message"].(string)
		if strings.TrimSpace(msg) == "" {
			msg = "NetSight MR // Signal Link Active"
		}
		if _, err := a.ssapRequest(conn, "ssap://system.notifications/createToast", map[string]any{
			"message": msg,
		}); err != nil {
			return nil, err
		}
		return &ActionResult{Output: fmt.Sprintf("LG webOS toast sent: %s", msg)}, nil

	case "mute_toggle", "webos-mute":
		vol, _ := a.ssapRequest(conn, "ssap://audio/getVolume", nil)
		curMuted, _ := vol["muted"].(bool)
		nextMuted := !curMuted
		if v, ok := params["mute"].(bool); ok {
			nextMuted = v
		}
		if _, err := a.ssapRequest(conn, "ssap://audio/setMute", map[string]any{"mute": nextMuted}); err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: fmt.Sprintf("LG webOS mute set to %v", nextMuted),
			State:  map[string]any{"muted": nextMuted},
		}, nil

	case "set_volume":
		level := intParam(params, "volume", 20)
		if level < 0 {
			level = 0
		}
		if level > 100 {
			level = 100
		}
		if _, err := a.ssapRequest(conn, "ssap://audio/setVolume", map[string]any{"volume": level}); err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: fmt.Sprintf("LG webOS volume set to %d", level),
			State:  map[string]any{"volume": level},
		}, nil

	case "launch", "webos-launch":
		appID, _ := params["app_id"].(string)
		if strings.TrimSpace(appID) == "" {
			appID = "com.webos.app.hdmi1"
		}
		if _, err := a.ssapRequest(conn, "ssap://system.launcher/launch", map[string]any{"id": appID}); err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: fmt.Sprintf("LG webOS launched %s", appID),
			State:  map[string]any{"foreground_app": appID},
		}, nil

	case "power_off", "webos-power-off":
		if _, err := a.ssapRequest(conn, "ssap://system/turnOff", nil); err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: "LG webOS power-off signal transmitted",
			State:  map[string]any{"power": "off"},
		}, nil

	default:
		return nil, fmt.Errorf("unsupported webOS action %q", action)
	}
}

func (a *WebOSAdapter) dialWebOS(ctx context.Context, host string, port int) (*wsclient.Conn, error) {
	scheme := "ws"
	if port == 3001 {
		scheme = "wss"
	}
	u := fmt.Sprintf("%s://%s/", scheme, net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	conn, err := wsclient.Dial(ctx, u, &wsclient.DialOptions{
		InsecureSkipVerify: true,
		Timeout:            5 * time.Second,
	})
	if err != nil && port == 3000 {
		// Newer LG webOS firmware enforces wss://:3001; retry automatically
		u2 := fmt.Sprintf("wss://%s/", net.JoinHostPort(host, "3001"))
		return wsclient.Dial(ctx, u2, &wsclient.DialOptions{
			InsecureSkipVerify: true,
			Timeout:            5 * time.Second,
		})
	}
	return conn, err
}

func (a *WebOSAdapter) register(ctx context.Context, conn *wsclient.Conn, clientKey string) (string, error) {
	payload := map[string]any{
		"forcePairing": false,
		"pairingType":  "PROMPT",
		"manifest": map[string]any{
			"manifestVersion": 1,
			"appVersion":      "0.2.0",
			"signed":          map[string]any{"appId": "dev.netsight.mr"},
			"permissions": []string{
				"LAUNCH",
				"CONTROL_AUDIO",
				"CONTROL_POWER",
				"CONTROL_DISPLAY",
				"CONTROL_INPUT_MEDIA_PLAYBACK",
				"READ_CURRENT_CHANNEL",
				"READ_RUNNING_APPS",
				"WRITE_NOTIFICATION_TOAST",
			},
		},
	}
	if clientKey != "" {
		payload["client-key"] = clientKey
	}

	regID := fmt.Sprintf("reg-%d", a.reqSeq.Add(1))
	if err := conn.WriteJSON(map[string]any{
		"type":    "register",
		"id":      regID,
		"payload": payload,
	}); err != nil {
		return "", err
	}

	deadline := time.Now().Add(15 * time.Second)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetReadDeadline(deadline)

	for i := 0; i < 6; i++ {
		var msg struct {
			Type    string         `json:"type"`
			ID      string         `json:"id"`
			Error   string         `json:"error"`
			Payload map[string]any `json:"payload"`
		}
		if err := conn.ReadJSON(&msg); err != nil {
			return "", fmt.Errorf("webOS register read: %w", err)
		}
		switch msg.Type {
		case "registered":
			key, _ := msg.Payload["client-key"].(string)
			return key, nil
		case "response":
			// PROMPT waiting for user acceptance on TV
			continue
		case "error":
			return "", fmt.Errorf("webOS registration rejected: %s", msg.Error)
		}
	}
	return "", errors.New("webOS pairing timed out waiting for TV confirmation")
}

func (a *WebOSAdapter) ssapRequest(conn *wsclient.Conn, uri string, payload map[string]any) (map[string]any, error) {
	id := fmt.Sprintf("ssap-%d", a.reqSeq.Add(1))
	req := map[string]any{
		"id":   id,
		"type": "request",
		"uri":  uri,
	}
	if payload != nil {
		req["payload"] = payload
	}
	if err := conn.WriteJSON(req); err != nil {
		return nil, err
	}
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	for i := 0; i < 5; i++ {
		var resp struct {
			ID      string          `json:"id"`
			Type    string          `json:"type"`
			Error   string          `json:"error"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := conn.ReadJSON(&resp); err != nil {
			return nil, fmt.Errorf("webOS response for %s: %w", uri, err)
		}
		if resp.ID != id {
			continue
		}
		if resp.Type == "error" || resp.Error != "" {
			return nil, fmt.Errorf("webOS %s error: %s", uri, resp.Error)
		}
		out := map[string]any{}
		_ = json.Unmarshal(resp.Payload, &out)
		return out, nil
	}
	return nil, fmt.Errorf("webOS timed out waiting for %s", uri)
}

func (a *WebOSAdapter) findClientKey(target DeviceTarget) string {
	if a.store == nil {
		return ""
	}
	for _, tv := range a.store.Credentials().SmartTVs {
		if tv.Protocol == "webos" && (tv.ID == target.ID || (target.IP != "" && tv.Host == target.IP)) {
			return tv.ClientKey
		}
	}
	return ""
}
