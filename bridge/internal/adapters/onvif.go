package adapters

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"encoding/base64"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

// ONVIFAdapter implements real ONVIF Profile S/T SOAP 1.2 device control:
//   - Calls GetSystemDateAndTime FIRST (unauthenticated) to compute exact camera clock skew
//   - Computes clock-skew-safe WS-Security UsernameToken PasswordDigest = Base64(SHA1(nonce + created + password))
//   - Calls GetCapabilities, GetProfiles, GetStreamUri, GetSnapshotUri, and PTZ ContinuousMove + Stop
type ONVIFAdapter struct {
	store      *store.Store
	httpClient *http.Client
}

// ONVIFProbeResult holds resolved media/PTZ endpoints and stream URIs for an ONVIF camera.
type ONVIFProbeResult struct {
	DeviceXAddr  string
	MediaXAddr   string
	PTZXAddr     string
	ProfileToken string
	RTSPURL      string
	SnapshotURL  string
	HasPTZ       bool
	ClockSkewSec int64
}

// NewONVIFAdapter creates a real ONVIF SOAP 1.2 adapter.
func NewONVIFAdapter(st *store.Store, client *http.Client) *ONVIFAdapter {
	if client == nil {
		client = &http.Client{Timeout: 6 * time.Second}
	}
	return &ONVIFAdapter{store: st, httpClient: client}
}

func (a *ONVIFAdapter) Name() string        { return "onvif" }
func (a *ONVIFAdapter) Protocols() []string { return []string{"onvif", "rtsp"} }

func (a *ONVIFAdapter) Status() AdapterStatus {
	cnt := 0
	if a.store != nil {
		cnt = len(a.store.Credentials().ONVIFCameras)
	}
	return AdapterStatus{
		Name:        a.Name(),
		Configured:  cnt > 0,
		Connected:   cnt > 0,
		DeviceCount: cnt,
	}
}

// BuildWSSecurityHeader builds a standards-compliant WS-Security UsernameToken SOAP header
// adjusted by clockSkew so cameras with drifted internal clocks accept the digest.
func BuildWSSecurityHeader(username, password string, now time.Time, clockSkew time.Duration) string {
	if strings.TrimSpace(username) == "" {
		return ""
	}
	nonceRaw := make([]byte, 16)
	_, _ = rand.Read(nonceRaw)
	created := now.Add(clockSkew).UTC().Format("2006-01-02T15:04:05.000Z")
	digest := ComputeWSSecurityDigest(nonceRaw, created, password)
	nonceB64 := base64.StdEncoding.EncodeToString(nonceRaw)

	return fmt.Sprintf(`<s:Header>
  <Security s:mustUnderstand="1" xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-secext-1.0.xsd">
    <UsernameToken>
      <Username>%s</Username>
      <Password Type="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-username-token-profile-1.0#PasswordDigest">%s</Password>
      <Nonce EncodingType="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-soap-message-security-1.0#Base64Binary">%s</Nonce>
      <Created xmlns="http://docs.oasis-open.org/wss/2004/01/oasis-200401-wss-wssecurity-utility-1.0.xsd">%s</Created>
    </UsernameToken>
  </Security>
</s:Header>`, xmlEscape(username), digest, nonceB64, created)
}

// ComputeWSSecurityDigest computes Base64(SHA1(rawNonce || created || password)).
func ComputeWSSecurityDigest(rawNonce []byte, created, password string) string {
	h := sha1.New()
	h.Write(rawNonce)
	h.Write([]byte(created))
	h.Write([]byte(password))
	return base64.StdEncoding.EncodeToString(h.Sum(nil))
}

// ProbeCamera runs the canonical ONVIF sequence:
// 1. GetSystemDateAndTime (clock skew detection)
// 2. GetCapabilities (Media & PTZ XAddrs)
// 3. GetProfiles (first media profile token)
// 4. GetStreamUri (RTSP) & GetSnapshotUri (JPEG)
func (a *ONVIFAdapter) ProbeCamera(ctx context.Context, xaddr, username, password string) (*ONVIFProbeResult, error) {
	xaddr = strings.TrimSpace(xaddr)
	if xaddr == "" {
		return nil, errors.New("ONVIF XAddr is required")
	}

	// Step 1: Unauthenticated GetSystemDateAndTime FIRST for clock-skew-safe WS-Security digest!
	clockSkew := a.getClockSkew(ctx, xaddr)

	res := &ONVIFProbeResult{
		DeviceXAddr:  xaddr,
		MediaXAddr:   xaddr,
		ClockSkewSec: int64(clockSkew.Seconds()),
	}

	// Step 2: GetCapabilities to locate Media & PTZ service URLs
	capBody := `<tds:GetCapabilities xmlns:tds="http://www.onvif.org/ver10/device/wsdl"><tds:Category>All</tds:Category></tds:GetCapabilities>`
	if respBytes, err := a.soapCall(ctx, xaddr, username, password, clockSkew, capBody); err == nil {
		if mAddr, pAddr := parseCapabilitiesXAddrs(respBytes); mAddr != "" || pAddr != "" {
			if mAddr != "" {
				res.MediaXAddr = mAddr
			}
			if pAddr != "" {
				res.PTZXAddr = pAddr
				res.HasPTZ = true
			}
		}
	}

	// Step 3: GetProfiles
	profBody := `<trt:GetProfiles xmlns:trt="http://www.onvif.org/ver10/media/wsdl"/>`
	profResp, err := a.soapCall(ctx, res.MediaXAddr, username, password, clockSkew, profBody)
	if err != nil {
		return nil, fmt.Errorf("ONVIF GetProfiles failed: %w", err)
	}
	token, hasPTZ := parseFirstProfile(profResp)
	if token == "" {
		return nil, errors.New("ONVIF camera returned no media profiles")
	}
	res.ProfileToken = token
	if hasPTZ && res.PTZXAddr == "" {
		res.PTZXAddr = res.MediaXAddr
		res.HasPTZ = true
	}

	// Step 4: GetStreamUri (RTP-Unicast RTSP)
	streamBody := fmt.Sprintf(`<trt:GetStreamUri xmlns:trt="http://www.onvif.org/ver10/media/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema">
  <trt:StreamSetup>
    <tt:Stream>RTP-Unicast</tt:Stream>
    <tt:Transport><tt:Protocol>RTSP</tt:Protocol></tt:Transport>
  </trt:StreamSetup>
  <trt:ProfileToken>%s</trt:ProfileToken>
</trt:GetStreamUri>`, xmlEscape(token))
	if streamResp, err := a.soapCall(ctx, res.MediaXAddr, username, password, clockSkew, streamBody); err == nil {
		res.RTSPURL = parseMediaURI(streamResp)
	}

	// Step 5: GetSnapshotUri
	snapBody := fmt.Sprintf(`<trt:GetSnapshotUri xmlns:trt="http://www.onvif.org/ver10/media/wsdl"><trt:ProfileToken>%s</trt:ProfileToken></trt:GetSnapshotUri>`, xmlEscape(token))
	if snapResp, err := a.soapCall(ctx, res.MediaXAddr, username, password, clockSkew, snapBody); err == nil {
		res.SnapshotURL = parseMediaURI(snapResp)
	}
	return res, nil
}

// ContinuousMove sends an ONVIF PTZ ContinuousMove velocity vector.
func (a *ONVIFAdapter) ContinuousMove(ctx context.Context, ptzXAddr, profileToken, username, password string, clockSkew time.Duration, panX, tiltY, zoom float64) error {
	body := fmt.Sprintf(`<tptz:ContinuousMove xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl" xmlns:tt="http://www.onvif.org/ver10/schema">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:Velocity>
    <tt:PanTilt x="%.2f" y="%.2f"/>
    <tt:Zoom x="%.2f"/>
  </tptz:Velocity>
</tptz:ContinuousMove>`, xmlEscape(profileToken), panX, tiltY, zoom)
	_, err := a.soapCall(ctx, ptzXAddr, username, password, clockSkew, body)
	return err
}

// StopPTZ halts active ONVIF PTZ movement.
func (a *ONVIFAdapter) StopPTZ(ctx context.Context, ptzXAddr, profileToken, username, password string, clockSkew time.Duration) error {
	body := fmt.Sprintf(`<tptz:Stop xmlns:tptz="http://www.onvif.org/ver20/ptz/wsdl">
  <tptz:ProfileToken>%s</tptz:ProfileToken>
  <tptz:PanTilt>true</tptz:PanTilt>
  <tptz:Zoom>true</tptz:Zoom>
</tptz:Stop>`, xmlEscape(profileToken))
	_, err := a.soapCall(ctx, ptzXAddr, username, password, clockSkew, body)
	return err
}

// Execute dispatches ONVIF inspect or PTZ actions against a paired camera.
func (a *ONVIFAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	cam, ok := a.lookupCamera(target)
	if !ok {
		return nil, fmt.Errorf("ONVIF camera %q is not paired (configure credentials via /api/v1/hubs/onvif)", target.Name)
	}
	xaddr := cam.XAddr
	if xaddr == "" && cam.Host != "" {
		port := cam.Port
		if port <= 0 {
			port = 80
		}
		xaddr = fmt.Sprintf("http://%s/onvif/device_service", net.JoinHostPort(cam.Host, fmt.Sprintf("%d", port)))
	}

	switch action {
	case "info", "onvif-info":
		if xaddr == "" {
			return &ActionResult{
				Output: fmt.Sprintf("RTSP camera configured (%s)", redactURLCreds(cam.RTSPURL)),
				State:  map[string]any{"configured": true},
			}, nil
		}
		probe, err := a.ProbeCamera(ctx, xaddr, cam.Username, cam.Password)
		if err != nil {
			return nil, err
		}
		return &ActionResult{
			Output: fmt.Sprintf("ONVIF profile=%s skew=%ds ptz=%v", probe.ProfileToken, probe.ClockSkewSec, probe.HasPTZ),
			State: map[string]any{
				"profile_token": probe.ProfileToken,
				"clock_skew_s":  probe.ClockSkewSec,
				"has_ptz":       probe.HasPTZ,
			},
		}, nil

	case "ptz", "ptz-left", "ptz-right", "ptz-up", "ptz-down":
		ptzAddr := cam.PTZXAddr
		if ptzAddr == "" {
			ptzAddr = xaddr
		}
		if ptzAddr == "" || cam.ProfileToken == "" {
			return nil, errors.New("ONVIF PTZ requires a probed ONVIF camera profile")
		}
		skew := a.getClockSkew(ctx, xaddr)
		pan, tilt, zoom := 0.0, 0.0, 0.0
		dir, _ := params["direction"].(string)
		if dir == "" {
			dir = strings.TrimPrefix(action, "ptz-")
		}
		switch dir {
		case "left":
			pan = -0.45
		case "right":
			pan = 0.45
		case "up":
			tilt = 0.45
		case "down":
			tilt = -0.45
		case "zoom_in":
			zoom = 0.4
		case "zoom_out":
			zoom = -0.4
		default:
			pan = floatParam(params, "pan", 0.35)
			tilt = floatParam(params, "tilt", 0)
			zoom = floatParam(params, "zoom", 0)
		}
		if err := a.ContinuousMove(ctx, ptzAddr, cam.ProfileToken, cam.Username, cam.Password, skew, pan, tilt, zoom); err != nil {
			return nil, fmt.Errorf("ONVIF ContinuousMove failed: %w", err)
		}
		// Step move briefly then send Stop so the camera never runs into its mechanical stop
		select {
		case <-ctx.Done():
		case <-time.After(450 * time.Millisecond):
		}
		_ = a.StopPTZ(ctx, ptzAddr, cam.ProfileToken, cam.Username, cam.Password, skew)
		return &ActionResult{
			Output: fmt.Sprintf("ONVIF PTZ moved (pan=%.2f tilt=%.2f zoom=%.2f) and stopped", pan, tilt, zoom),
			State:  map[string]any{"last_ptz": dir},
		}, nil

	case "ptz_stop", "ptz-stop":
		ptzAddr := cam.PTZXAddr
		if ptzAddr == "" {
			ptzAddr = xaddr
		}
		skew := a.getClockSkew(ctx, xaddr)
		if err := a.StopPTZ(ctx, ptzAddr, cam.ProfileToken, cam.Username, cam.Password, skew); err != nil {
			return nil, fmt.Errorf("ONVIF StopPTZ failed: %w", err)
		}
		return &ActionResult{Output: "ONVIF PTZ stopped"}, nil

	default:
		return nil, fmt.Errorf("unsupported ONVIF action %q", action)
	}
}

func (a *ONVIFAdapter) getClockSkew(ctx context.Context, xaddr string) time.Duration {
	body := `<tds:GetSystemDateAndTime xmlns:tds="http://www.onvif.org/ver10/device/wsdl"/>`
	resp, err := a.soapCall(ctx, xaddr, "", "", 0, body)
	if err != nil {
		return 0
	}
	camTime, ok := ParseONVIFSystemDateAndTime(resp)
	if !ok {
		return 0
	}
	return camTime.Sub(time.Now().UTC())
}

// ParseONVIFSystemDateAndTime extracts the camera's UTCDateTime from GetSystemDateAndTimeResponse.
func ParseONVIFSystemDateAndTime(raw []byte) (time.Time, bool) {
	var env struct {
		Body struct {
			Resp struct {
				SystemDateAndTime struct {
					UTCDateTime struct {
						Time struct {
							Hour   int `xml:"Hour"`
							Minute int `xml:"Minute"`
							Second int `xml:"Second"`
						} `xml:"Time"`
						Date struct {
							Year  int `xml:"Year"`
							Month int `xml:"Month"`
							Day   int `xml:"Day"`
						} `xml:"Date"`
					} `xml:"UTCDateTime"`
				} `xml:"SystemDateAndTime"`
			} `xml:"GetSystemDateAndTimeResponse"`
		} `xml:"Body"`
	}
	if err := xml.Unmarshal(raw, &env); err != nil {
		return time.Time{}, false
	}
	dt := env.Body.Resp.SystemDateAndTime.UTCDateTime
	if dt.Date.Year < 2000 || dt.Date.Month < 1 || dt.Date.Day < 1 {
		return time.Time{}, false
	}
	return time.Date(dt.Date.Year, time.Month(dt.Date.Month), dt.Date.Day, dt.Time.Hour, dt.Time.Minute, dt.Time.Second, 0, time.UTC), true
}

func (a *ONVIFAdapter) soapCall(ctx context.Context, endpoint, username, password string, clockSkew time.Duration, bodyXML string) ([]byte, error) {
	header := BuildWSSecurityHeader(username, password, time.Now().UTC(), clockSkew)
	envelope := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope">%s<s:Body>%s</s:Body></s:Envelope>`, header, bodyXML)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewBufferString(envelope))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/soap+xml; charset=utf-8")
	resp, err := a.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return nil, errors.New("ONVIF authentication failed (HTTP 401/403)")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("ONVIF HTTP %d", resp.StatusCode)
	}
	return raw, nil
}

func parseCapabilitiesXAddrs(raw []byte) (mediaXAddr, ptzXAddr string) {
	var env struct {
		Body struct {
			Resp struct {
				Capabilities struct {
					Media struct {
						XAddr string `xml:"XAddr"`
					} `xml:"Media"`
					PTZ struct {
						XAddr string `xml:"XAddr"`
					} `xml:"PTZ"`
				} `xml:"Capabilities"`
			} `xml:"GetCapabilitiesResponse"`
		} `xml:"Body"`
	}
	if xml.Unmarshal(raw, &env) != nil {
		return "", ""
	}
	return strings.TrimSpace(env.Body.Resp.Capabilities.Media.XAddr),
		strings.TrimSpace(env.Body.Resp.Capabilities.PTZ.XAddr)
}

func parseFirstProfile(raw []byte) (token string, hasPTZ bool) {
	var env struct {
		Body struct {
			Resp struct {
				Profiles []struct {
					Token    string `xml:"token,attr"`
					PTZCfg   *struct {
						Name string `xml:"Name"`
					} `xml:"PTZConfiguration"`
				} `xml:"Profiles"`
			} `xml:"GetProfilesResponse"`
		} `xml:"Body"`
	}
	if xml.Unmarshal(raw, &env) != nil || len(env.Body.Resp.Profiles) == 0 {
		return "", false
	}
	p := env.Body.Resp.Profiles[0]
	return strings.TrimSpace(p.Token), p.PTZCfg != nil
}

func parseMediaURI(raw []byte) string {
	var env struct {
		Body struct {
			StreamResp struct {
				MediaUri struct {
					Uri string `xml:"Uri"`
				} `xml:"MediaUri"`
			} `xml:"GetStreamUriResponse"`
			SnapResp struct {
				MediaUri struct {
					Uri string `xml:"Uri"`
				} `xml:"MediaUri"`
			} `xml:"GetSnapshotUriResponse"`
		} `xml:"Body"`
	}
	if xml.Unmarshal(raw, &env) != nil {
		return ""
	}
	if env.Body.StreamResp.MediaUri.Uri != "" {
		return strings.TrimSpace(env.Body.StreamResp.MediaUri.Uri)
	}
	return strings.TrimSpace(env.Body.SnapResp.MediaUri.Uri)
}

func (a *ONVIFAdapter) lookupCamera(target DeviceTarget) (store.ONVIFCameraCreds, bool) {
	if a.store == nil {
		return store.ONVIFCameraCreds{}, false
	}
	for _, c := range a.store.Credentials().ONVIFCameras {
		if c.ID == target.ID || (target.IP != "" && c.Host == target.IP) {
			return c, true
		}
	}
	return store.ONVIFCameraCreds{}, false
}

// InjectURLCredentials embeds username/password into an RTSP/HTTP URL for internal ffmpeg/HTTP relay only.
func InjectURLCredentials(rawURL, username, password string) string {
	if rawURL == "" || username == "" {
		return rawURL
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return rawURL
	}
	if u.User != nil {
		return rawURL
	}
	u.User = url.UserPassword(username, password)
	return u.String()
}

// RedactURLCreds strips any embedded userinfo from a URL before logging or returning to clients.
func redactURLCreds(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	u.User = nil
	return u.String()
}

func xmlEscape(s string) string {
	var buf bytes.Buffer
	_ = xml.EscapeText(&buf, []byte(s))
	return buf.String()
}

func floatParam(params map[string]any, key string, fallback float64) float64 {
	if params == nil {
		return fallback
	}
	switch v := params[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	}
	return fallback
}
