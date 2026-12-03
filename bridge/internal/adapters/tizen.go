package adapters

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

// TizenAdapter implements real Samsung Tizen Smart TV control over REST (:8001/api/v2/)
// and WebSocket remote channel (:8001 ws / :8002 wss with persisted pairing token).
type TizenAdapter struct {
	store      *store.Store
	httpClient *http.Client
}

// NewTizenAdapter constructs a Samsung Tizen TV adapter.
func NewTizenAdapter(st *store.Store, client *http.Client) *TizenAdapter {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &TizenAdapter{store: st, httpClient: client}
}

func (a *TizenAdapter) Name() string        { return "tizen" }
func (a *TizenAdapter) Protocols() []string { return []string{"tizen", "samsung_tizen"} }

func (a *TizenAdapter) Status() AdapterStatus {
	cnt := 0
	if a.store != nil {
		for _, tv := range a.store.Credentials().SmartTVs {
			if tv.Protocol == "tizen" {
				cnt++
			}
		}
	}
	return AdapterStatus{Name: a.Name(), Configured: cnt > 0, Connected: cnt > 0, DeviceCount: cnt}
}

// Pair opens the Samsung Tizen remote WebSocket channel and waits for ms.channel.connect token.
func (a *TizenAdapter) Pair(ctx context.Context, host string, port int, existingToken string) (string, error) {
	conn, tok, err := a.connectWS(ctx, host, port, existingToken)
	if err != nil {
		return "", err
	}
	_ = conn.Close()
	return tok, nil
}

// Execute queries Samsung Tizen TV info or sends real remote key clicks over WS :8001/:8002.
func (a *TizenAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("Tizen TV host is required")
	}
	port := target.Port
	if port <= 0 {
		port = 8001
	}

	if action == "info" || action == "tizen-info" {
		info, err := a.fetchDeviceInfo(ctx, host, 8001)
		if err != nil {
			return nil, err
		}
		model, _ := info["modelName"].(string)
		name, _ := info["name"].(string)
		power, _ := info["PowerState"].(string)
		return &ActionResult{
			Output: fmt.Sprintf("Samsung Tizen %s (%s) power=%s", name, model, power),
			State:  info,
		}, nil
	}

	keyName, _ := params["key"].(string)
	if keyName == "" {
		switch action {
		case "tizen-mute", "mute":
			keyName = "KEY_MUTE"
		case "tizen-vol-up", "volume_up":
			keyName = "KEY_VOLUP"
		case "tizen-vol-down", "volume_down":
			keyName = "KEY_VOLDOWN"
		case "tizen-power", "power":
			keyName = "KEY_POWER"
		case "home":
			keyName = "KEY_HOME"
		case "play":
			keyName = "KEY_PLAY"
		case "pause":
			keyName = "KEY_PAUSE"
		default:
			if strings.HasPrefix(strings.ToUpper(action), "KEY_") {
				keyName = strings.ToUpper(action)
			} else {
				return nil, fmt.Errorf("unsupported Tizen action %q", action)
			}
		}
	}

	savedTok := a.findToken(target)
	conn, newTok, err := a.connectWS(ctx, host, port, savedTok)
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if newTok != "" && newTok != savedTok && a.store != nil {
		_ = a.store.UpsertSmartTV(store.SmartTVCreds{
			ID:       target.ID,
			Name:     target.Name,
			Protocol: "tizen",
			Host:     host,
			Port:     port,
			Token:    newTok,
			MAC:      target.MAC,
		})
	}

	if err := conn.WriteJSON(map[string]any{
		"method": "ms.remote.control",
		"params": map[string]any{
			"Cmd":          "Click",
			"DataOfCmd":    keyName,
			"Option":       "false",
			"TypeOfRemote": "SendRemoteKey",
		},
	}); err != nil {
		return nil, fmt.Errorf("send Tizen key %s: %w", keyName, err)
	}
	return &ActionResult{
		Output: fmt.Sprintf("Samsung Tizen key %s sent", keyName),
		State:  map[string]any{"last_key": keyName},
	}, nil
}

func (a *TizenAdapter) fetchDeviceInfo(ctx context.Context, host string, port int) (map[string]any, error) {
	endpoint := fmt.Sprintf("http://%s/api/v2/", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("Tizen REST /api/v2/ returned HTTP %d", resp.StatusCode)
	}
	var root struct {
		Name   string         `json:"name"`
		Device map[string]any `json:"device"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&root); err != nil {
		return nil, err
	}
	out := map[string]any{"name": root.Name}
	for k, v := range root.Device {
		out[k] = v
	}
	return out, nil
}

func (a *TizenAdapter) connectWS(ctx context.Context, host string, port int, token string) (*wsclient.Conn, string, error) {
	appNameB64 := base64.StdEncoding.EncodeToString([]byte("NetSightMR"))
	scheme := "ws"
	if port == 8002 {
		scheme = "wss"
	}
	wsURL := fmt.Sprintf("%s://%s/api/v2/channels/samsung.remote.control?name=%s",
		scheme, net.JoinHostPort(host, fmt.Sprintf("%d", port)), appNameB64)
	if token != "" {
		wsURL += "&token=" + token
	}
	conn, err := wsclient.Dial(ctx, wsURL, &wsclient.DialOptions{
		InsecureSkipVerify: true,
		Timeout:            5 * time.Second,
	})
	if err != nil && port == 8001 {
		// Modern Samsung Tizen TVs enforce wss://:8002
		wsURL2 := fmt.Sprintf("wss://%s/api/v2/channels/samsung.remote.control?name=%s",
			net.JoinHostPort(host, "8002"), appNameB64)
		if token != "" {
			wsURL2 += "&token=" + token
		}
		conn, err = wsclient.Dial(ctx, wsURL2, &wsclient.DialOptions{
			InsecureSkipVerify: true,
			Timeout:            5 * time.Second,
		})
	}
	if err != nil {
		return nil, "", err
	}

	_ = conn.SetReadDeadline(time.Now().Add(8 * time.Second))
	var msg struct {
		Event string `json:"event"`
		Data  struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := conn.ReadJSON(&msg); err != nil {
		_ = conn.Close()
		return nil, "", fmt.Errorf("Tizen channel connect read: %w", err)
	}
	if msg.Event == "ms.channel.unauthorized" {
		_ = conn.Close()
		return nil, "", errors.New("Samsung Tizen rejected connection (click Allow on TV screen)")
	}
	return conn, msg.Data.Token, nil
}

func (a *TizenAdapter) findToken(target DeviceTarget) string {
	if a.store == nil {
		return ""
	}
	for _, tv := range a.store.Credentials().SmartTVs {
		if tv.Protocol == "tizen" && (tv.ID == target.ID || (target.IP != "" && tv.Host == target.IP)) {
			return tv.Token
		}
	}
	return ""
}
