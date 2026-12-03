package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/config"
	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

// MatterAdapter implements the WebSocket API for `python-matter-server` / `matter.js`
// (`ws://<host>:5580/ws`: `start_listening`, `device_command`, `read_attribute`) plus
// optional passthrough to Home Assistant Matter entities.
type MatterAdapter struct {
	haFallback *HomeAssistantAdapter

	mu        sync.RWMutex
	wsURL     string
	connected bool
	lastErr   string
	nodes     map[int]matterNode
	msgSeq    atomic.Int64
}

type matterNode struct {
	NodeID     int            `json:"node_id"`
	Available  bool           `json:"available"`
	Attributes map[string]any `json:"attributes"`
}

// NewMatterAdapter constructs a real Matter WebSocket adapter.
func NewMatterAdapter(ha *HomeAssistantAdapter) *MatterAdapter {
	return &MatterAdapter{
		haFallback: ha,
		nodes:      make(map[int]matterNode),
	}
}

func (a *MatterAdapter) Name() string        { return "matter" }
func (a *MatterAdapter) Protocols() []string { return []string{"matter"} }

func (a *MatterAdapter) Status() AdapterStatus {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return AdapterStatus{
		Name:        a.Name(),
		Configured:  a.wsURL != "",
		Connected:   a.connected,
		Endpoint:    a.wsURL,
		DeviceCount: len(a.nodes),
		Error:       a.lastErr,
	}
}

// Configure connects to `ws://<host>:5580/ws`, reads server_info, sends `start_listening`,
// and imports all real commissioned Matter nodes.
func (a *MatterAdapter) Configure(ctx context.Context, rawWSURL string) ([]HubDevice, error) {
	wsURL := normalizeMatterWSURL(rawWSURL)
	if wsURL == "" {
		return nil, errors.New("matter server WebSocket URL is required (e.g. ws://localhost:5580/ws)")
	}

	nodes, err := a.fetchNodes(ctx, wsURL)
	if err != nil {
		a.mu.Lock()
		a.lastErr = err.Error()
		a.connected = false
		a.mu.Unlock()
		return nil, err
	}

	a.mu.Lock()
	a.wsURL = wsURL
	a.connected = true
	a.lastErr = ""
	a.nodes = make(map[int]matterNode, len(nodes))
	for _, n := range nodes {
		a.nodes[n.NodeID] = n
	}
	a.mu.Unlock()

	return a.Devices(), nil
}

// Disconnect clears active Matter server configuration.
func (a *MatterAdapter) Disconnect() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.wsURL = ""
	a.connected = false
	a.lastErr = ""
	a.nodes = make(map[int]matterNode)
}

// Devices returns HubDevice entries for all commissioned Matter nodes.
func (a *MatterAdapter) Devices() []HubDevice {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]HubDevice, 0, len(a.nodes))
	for _, n := range a.nodes {
		out = append(out, matterNodeToHubDevice(n))
	}
	return out
}

// Execute invokes real Matter `read_attribute` or `device_command` over WebSocket
// (or delegates to Home Assistant Matter passthrough when targeting an HA entity).
func (a *MatterAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	// HA Matter bridge passthrough if entity_id looks like a Home Assistant entity
	if a.haFallback != nil && strings.Contains(target.EntityID, ".") {
		return a.haFallback.Execute(ctx, target, action, params)
	}

	a.mu.RLock()
	wsURL := a.wsURL
	a.mu.RUnlock()
	if wsURL == "" {
		return nil, errors.New("matter server is not configured")
	}

	nodeID, err := parseMatterNodeID(target)
	if err != nil {
		return nil, err
	}
	endpointID := intParam(params, "endpoint_id", 1)

	switch action {
	case "read_attribute", "matter-read":
		attrPath, _ := params["attribute_path"].(string)
		if attrPath == "" {
			attrPath = fmt.Sprintf("%d/6/0", endpointID) // OnOff cluster attribute 0 (OnOff)
		}
		res, err := a.sendCommand(ctx, wsURL, "read_attribute", map[string]any{
			"node_id":        nodeID,
			"attribute_path": attrPath,
		})
		if err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: fmt.Sprintf("Matter node %d attr %s = %s", nodeID, attrPath, string(res)),
			State:  map[string]any{"attribute_path": attrPath, "value": string(res)},
		}, nil

	case "toggle", "matter-toggle":
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 6, "Toggle", map[string]any{})
	case "on", "matter-on":
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 6, "On", map[string]any{})
	case "off", "matter-off":
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 6, "Off", map[string]any{})
	case "set_level", "matter-level":
		level := intParam(params, "level", 128)
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 8, "MoveToLevelWithOnOff", map[string]any{
			"level":          level,
			"transitionTime": 5,
		})
	case "lock", "matter-lock":
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 257, "LockDoor", map[string]any{})
	case "unlock", "matter-unlock":
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, 257, "UnlockDoor", map[string]any{})
	default:
		clusterID := intParam(params, "cluster_id", 6)
		cmdName, _ := params["command_name"].(string)
		if cmdName == "" {
			cmdName = action
		}
		payload, _ := params["payload"].(map[string]any)
		if payload == nil {
			payload = map[string]any{}
		}
		return a.runDeviceCommand(ctx, wsURL, nodeID, endpointID, clusterID, cmdName, payload)
	}
}

func (a *MatterAdapter) runDeviceCommand(ctx context.Context, wsURL string, nodeID, endpointID, clusterID int, cmdName string, payload map[string]any) (*ActionResult, error) {
	res, err := a.sendCommand(ctx, wsURL, "device_command", map[string]any{
		"node_id":      nodeID,
		"endpoint_id":  endpointID,
		"cluster_id":   clusterID,
		"command_name": cmdName,
		"payload":      payload,
	})
	if err != nil {
		return nil, err
	}
	return &ActionResult{
		Output: fmt.Sprintf("Matter node %d ep %d cluster %d %s OK (%s)", nodeID, endpointID, clusterID, cmdName, strings.TrimSpace(string(res))),
		State: map[string]any{
			"last_command": cmdName,
			"node_id":      nodeID,
		},
	}, nil
}

func (a *MatterAdapter) fetchNodes(ctx context.Context, wsURL string) ([]matterNode, error) {
	raw, err := a.sendCommand(ctx, wsURL, "start_listening", map[string]any{})
	if err != nil {
		return nil, err
	}
	var nodes []matterNode
	if err := json.Unmarshal(raw, &nodes); err != nil {
		return nil, fmt.Errorf("decode matter nodes: %w", err)
	}
	return nodes, nil
}

func (a *MatterAdapter) sendCommand(ctx context.Context, wsURL, command string, args map[string]any) (json.RawMessage, error) {
	conn, err := wsclient.Dial(ctx, wsURL, &wsclient.DialOptions{
		InsecureSkipVerify: true,
		Timeout:            6 * time.Second,
	})
	if err != nil {
		return nil, fmt.Errorf("dial matter server %q: %w", wsURL, err)
	}
	defer conn.Close()

	// python-matter-server sends an initial server_info JSON object upon connect
	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	var initMsg map[string]any
	if err := conn.ReadJSON(&initMsg); err != nil {
		return nil, fmt.Errorf("read matter server_info: %w", err)
	}

	msgID := fmt.Sprintf("ns-%d", a.msgSeq.Add(1))
	req := map[string]any{
		"message_id": msgID,
		"command":    command,
	}
	if len(args) > 0 {
		req["args"] = args
	}
	if err := conn.WriteJSON(req); err != nil {
		return nil, err
	}

	_ = conn.SetReadDeadline(time.Now().Add(6 * time.Second))
	for i := 0; i < 8; i++ {
		var resp struct {
			MessageID string          `json:"message_id"`
			Result    json.RawMessage `json:"result"`
			ErrorCode int             `json:"error_code"`
			Details   string          `json:"details"`
		}
		if err := conn.ReadJSON(&resp); err != nil {
			return nil, fmt.Errorf("read matter %s response: %w", command, err)
		}
		if resp.MessageID != msgID {
			continue
		}
		if resp.ErrorCode != 0 {
			return nil, fmt.Errorf("matter command %s error %d: %s", command, resp.ErrorCode, resp.Details)
		}
		return resp.Result, nil
	}
	return nil, fmt.Errorf("matter server did not respond to %s", command)
}

func matterNodeToHubDevice(n matterNode) HubDevice {
	name := firstMatterAttrString(n.Attributes, "0/40/5", "0/40/3") // NodeLabel / ProductName
	if name == "" {
		name = fmt.Sprintf("Matter Node %d", n.NodeID)
	}
	vendor := firstMatterAttrString(n.Attributes, "0/40/1") // VendorName
	model := firstMatterAttrString(n.Attributes, "0/40/3")  // ProductName

	hasLock := hasMatterCluster(n.Attributes, "/257/")
	hasLevel := hasMatterCluster(n.Attributes, "/8/")

	acts := []config.ActionConfig{
		{
			ID:          "matter-read",
			Label:       "Read Attribute",
			Description: "Read live Matter cluster attribute via python-matter-server",
			Tier:        1,
			RAMCost:     2,
			CooldownSec: 2,
			Handler:     "matter",
			Args:        []string{"read_attribute"},
		},
		{
			ID:          "matter-toggle",
			Label:       "Toggle On/Off",
			Description: "Send Matter OnOff cluster Toggle command",
			Tier:        2,
			RAMCost:     4,
			CooldownSec: 2,
			Handler:     "matter",
			Args:        []string{"toggle"},
		},
	}
	if hasLevel {
		acts = append(acts, config.ActionConfig{
			ID:          "matter-level",
			Label:       "Dim Level",
			Description: "Send LevelControl MoveToLevelWithOnOff",
			Tier:        2,
			RAMCost:     4,
			CooldownSec: 2,
			Handler:     "matter",
			Args:        []string{"set_level"},
		})
	}
	if hasLock {
		acts = append(acts, config.ActionConfig{
			ID:              "matter-unlock",
			Label:           "Unlock Door",
			Description:     "Send Matter DoorLock UnlockDoor (Hold 1.5s to confirm)",
			Tier:            3,
			RAMCost:         6,
			CooldownSec:     8,
			RequiresConfirm: true,
			Handler:         "matter",
			Args:            []string{"unlock"},
		})
	}

	state := map[string]any{
		"node_id":   n.NodeID,
		"available": n.Available,
	}
	if onVal, ok := n.Attributes["1/6/0"]; ok {
		state["on"] = onVal
	}

	return HubDevice{
		ID:               fmt.Sprintf("matter-node-%d", n.NodeID),
		Name:             name,
		Kind:             "smart_node",
		Subtitle:         strings.TrimSpace("Matter · " + vendor + " " + model),
		Protocol:         "matter",
		Protocols:        []string{"matter"},
		OnboardingStatus: discovery.StatusConfigured,
		Vendor:           vendor,
		Model:            model,
		EntityID:         strconv.Itoa(n.NodeID),
		State:            state,
		Metrics:          map[string]any{},
		Metadata:         map[string]any{"node_id": n.NodeID},
		Actions:          acts,
	}
}

func firstMatterAttrString(attrs map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := attrs[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func hasMatterCluster(attrs map[string]any, substr string) bool {
	for k := range attrs {
		if strings.Contains(k, substr) {
			return true
		}
	}
	return false
}

func parseMatterNodeID(target DeviceTarget) (int, error) {
	if target.EntityID != "" {
		if id, err := strconv.Atoi(target.EntityID); err == nil {
			return id, nil
		}
	}
	if target.Metadata != nil {
		switch v := target.Metadata["node_id"].(type) {
		case int:
			return v, nil
		case float64:
			return int(v), nil
		}
	}
	trimmed := strings.TrimPrefix(target.ID, "matter-node-")
	if id, err := strconv.Atoi(trimmed); err == nil {
		return id, nil
	}
	return 0, fmt.Errorf("missing numeric Matter node_id for device %q", target.ID)
}

func normalizeMatterWSURL(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if !strings.HasPrefix(s, "ws://") && !strings.HasPrefix(s, "wss://") {
		if !strings.Contains(s, ":") {
			s += ":5580"
		}
		s = "ws://" + s
	}
	if !strings.HasSuffix(s, "/ws") && !strings.Contains(strings.TrimPrefix(strings.TrimPrefix(s, "ws://"), "wss://"), "/") {
		s += "/ws"
	}
	return s
}

func intParam(params map[string]any, key string, fallback int) int {
	if params == nil {
		return fallback
	}
	switch v := params[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
