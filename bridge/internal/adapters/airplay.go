package adapters

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"
)

// AirPlayAdapter probes live AirPlay/AirPlay 2 receivers (/info plist/XML/RTSP headers)
// and issues playback controls where unauthenticated HTTP/RTSP commands are accepted,
// truthfully reporting AirPlay 2 HomeKit/HAP pairing requirements when protected.
type AirPlayAdapter struct {
	httpClient *http.Client
}

// NewAirPlayAdapter creates a real AirPlay metadata & control adapter.
func NewAirPlayAdapter(client *http.Client) *AirPlayAdapter {
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	return &AirPlayAdapter{httpClient: client}
}

func (a *AirPlayAdapter) Name() string        { return "airplay" }
func (a *AirPlayAdapter) Protocols() []string { return []string{"airplay"} }

func (a *AirPlayAdapter) Status() AdapterStatus {
	return AdapterStatus{Name: a.Name(), Configured: true, Connected: true}
}

// Execute probes AirPlay /info or sends playback commands to the discovered receiver.
func (a *AirPlayAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("AirPlay receiver host/IP is required")
	}
	port := target.Port
	if port <= 0 {
		port = 7000
	}
	baseURL := fmt.Sprintf("http://%s", net.JoinHostPort(host, fmt.Sprintf("%d", port)))

	switch action {
	case "info", "airplay-info":
		info, statusCode, err := a.probeInfo(ctx, baseURL)
		if err != nil {
			return nil, fmt.Errorf("AirPlay probe %s failed: %w", baseURL, err)
		}
		if statusCode == http.StatusUnauthorized || statusCode == http.StatusForbidden {
			return &ActionResult{
				Output: fmt.Sprintf("AirPlay 2 receiver %s reachable (HTTP %d — HAP/PIN pairing required for control)", target.Name, statusCode),
				State:  map[string]any{"pairing_required": true, "http_status": statusCode},
			}, nil
		}
		return &ActionResult{
			Output: fmt.Sprintf("AirPlay %s model=%s os=%s", target.Name, info["model"], info["osBuildVersion"]),
			State:  info,
		}, nil

	case "toggle", "airplay-play-pause", "pause", "play":
		rate := "0"
		if action == "play" {
			rate = "1"
		}
		if v, ok := params["rate"].(string); ok && v != "" {
			rate = v
		}
		endpoint := fmt.Sprintf("%s/rate?value=%s", baseURL, rate)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, nil)
		if err != nil {
			return nil, err
		}
		resp, err := a.httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf("AirPlay command failed: %w", err)
		}
		defer resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return nil, fmt.Errorf("AirPlay receiver %s requires HAP/PIN pairing (HTTP %d); pair via Home Assistant Apple TV integration for encrypted control", target.Name, resp.StatusCode)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return nil, fmt.Errorf("AirPlay receiver returned HTTP %d", resp.StatusCode)
		}
		return &ActionResult{
			Output: fmt.Sprintf("AirPlay rate=%s sent to %s", rate, target.Name),
			State:  map[string]any{"rate": rate},
		}, nil

	default:
		return nil, fmt.Errorf("unsupported AirPlay action %q", action)
	}
}

func (a *AirPlayAdapter) probeInfo(ctx context.Context, baseURL string) (map[string]any, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/info", nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("User-Agent", "NetSight-Bridge/0.2")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	info := map[string]any{
		"http_status":  resp.StatusCode,
		"server":       resp.Header.Get("Server"),
		"content_type": resp.Header.Get("Content-Type"),
	}
	if strings.Contains(string(body), "<plist") {
		for k, v := range parseSimpleXMLPlist(body) {
			info[k] = v
		}
	} else if len(body) >= 6 && string(body[:6]) == "bplist" {
		info["format"] = "binary_plist"
		info["bytes"] = len(body)
	}
	return info, resp.StatusCode, nil
}

func parseSimpleXMLPlist(raw []byte) map[string]string {
	out := make(map[string]string)
	dec := xml.NewDecoder(strings.NewReader(string(raw)))
	var curKey string
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		se, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch se.Name.Local {
		case "key":
			var k string
			if dec.DecodeElement(&k, &se) == nil {
				curKey = strings.TrimSpace(k)
			}
		case "string", "integer":
			var v string
			if dec.DecodeElement(&v, &se) == nil && curKey != "" {
				out[curKey] = strings.TrimSpace(v)
				curKey = ""
			}
		}
	}
	return out
}
