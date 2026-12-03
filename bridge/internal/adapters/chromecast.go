package adapters

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sync/atomic"
	"time"
)

const (
	castDefaultPort = 8009
	castSenderID    = "sender-netsight-0"
	castReceiverID  = "receiver-0"

	nsCastConnection = "urn:x-cast:com.google.cast.tp.connection"
	nsCastHeartbeat  = "urn:x-cast:com.google.cast.tp.heartbeat"
	nsCastReceiver   = "urn:x-cast:com.google.cast.receiver"
	nsCastMedia      = "urn:x-cast:com.google.cast.media"
)

// ChromecastAdapter implements real Google CastV2 TLS (:8009) binary length-prefixed
// protobuf messaging for status, volume, mute, pause, play, and stop (e.g. Samsung Q990H, Nest, Chromecast).
type ChromecastAdapter struct {
	reqSeq atomic.Int64
}

// CastMessage matches the official CastV2 protobuf wire schema (extensions.api.cast_channel.CastMessage).
type CastMessage struct {
	ProtocolVersion uint32 // field 1 (varint, 0 = CASTV2_1_0)
	SourceID        string // field 2
	DestinationID   string // field 3
	Namespace       string // field 4
	PayloadType     uint32 // field 5 (varint, 0 = STRING, 1 = BINARY)
	PayloadUTF8     string // field 6
	PayloadBinary   []byte // field 7
}

// NewChromecastAdapter constructs a real CastV2 TLS adapter.
func NewChromecastAdapter() *ChromecastAdapter {
	return &ChromecastAdapter{}
}

func (a *ChromecastAdapter) Name() string        { return "chromecast" }
func (a *ChromecastAdapter) Protocols() []string { return []string{"chromecast", "googlecast"} }

func (a *ChromecastAdapter) Status() AdapterStatus {
	return AdapterStatus{Name: a.Name(), Configured: true, Connected: true}
}

// EncodeCastMessage encodes a CastMessage into protobuf wire bytes + 4-byte BigEndian length prefix.
func EncodeCastMessage(msg CastMessage) []byte {
	var body bytes.Buffer
	appendProtoVarint(&body, 1, uint64(msg.ProtocolVersion))
	appendProtoString(&body, 2, msg.SourceID)
	appendProtoString(&body, 3, msg.DestinationID)
	appendProtoString(&body, 4, msg.Namespace)
	appendProtoVarint(&body, 5, uint64(msg.PayloadType))
	if msg.PayloadType == 0 {
		appendProtoString(&body, 6, msg.PayloadUTF8)
	} else {
		appendProtoBytes(&body, 7, msg.PayloadBinary)
	}
	framed := make([]byte, 4+body.Len())
	binary.BigEndian.PutUint32(framed[0:4], uint32(body.Len()))
	copy(framed[4:], body.Bytes())
	return framed
}

// DecodeCastMessage parses protobuf wire bytes (without the 4-byte length prefix) into CastMessage.
func DecodeCastMessage(raw []byte) (CastMessage, error) {
	var msg CastMessage
	i := 0
	for i < len(raw) {
		tag, n := binary.Uvarint(raw[i:])
		if n <= 0 {
			return msg, errors.New("corrupt cast protobuf tag")
		}
		i += n
		fieldNum := tag >> 3
		wireType := tag & 0x7

		switch wireType {
		case 0: // varint
			val, vn := binary.Uvarint(raw[i:])
			if vn <= 0 {
				return msg, errors.New("corrupt cast protobuf varint")
			}
			i += vn
			if fieldNum == 1 {
				msg.ProtocolVersion = uint32(val)
			} else if fieldNum == 5 {
				msg.PayloadType = uint32(val)
			}
		case 2: // length-delimited
			l, ln := binary.Uvarint(raw[i:])
			if ln <= 0 || i+ln+int(l) > len(raw) {
				return msg, errors.New("corrupt cast protobuf length-delimited field")
			}
			i += ln
			data := raw[i : i+int(l)]
			i += int(l)
			switch fieldNum {
			case 2:
				msg.SourceID = string(data)
			case 3:
				msg.DestinationID = string(data)
			case 4:
				msg.Namespace = string(data)
			case 6:
				msg.PayloadUTF8 = string(data)
			case 7:
				cp := make([]byte, len(data))
				copy(cp, data)
				msg.PayloadBinary = cp
			}
		default:
			return msg, fmt.Errorf("unsupported cast protobuf wire type %d", wireType)
		}
	}
	return msg, nil
}

// Execute connects over TLS to port 8009 and runs real CastV2 receiver/media commands.
func (a *ChromecastAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("Chromecast host/IP is required")
	}
	port := target.Port
	if port <= 0 {
		port = castDefaultPort
	}

	conn, err := a.dialCast(ctx, host, port)
	if err != nil {
		return nil, fmt.Errorf("CastV2 TLS dial %s:%d: %w", host, port, err)
	}
	defer conn.Close()

	// Connect virtual channel to receiver-0
	if err := a.sendJSON(conn, castReceiverID, nsCastConnection, map[string]any{"type": "CONNECT"}); err != nil {
		return nil, err
	}

	// Fetch receiver status first so we know current volume, mute, active transportId, and sessionId
	rxStatus, err := a.getReceiverStatus(conn)
	if err != nil {
		return nil, err
	}

	switch action {
	case "status", "cast-status":
		state := map[string]any{
			"volume_level": round2(rxStatus.VolumeLevel),
			"muted":        rxStatus.Muted,
			"active_app":   rxStatus.AppName,
		}
		if rxStatus.TransportID != "" {
			if ms, merr := a.getMediaStatus(conn, rxStatus.TransportID); merr == nil {
				state["player_state"] = ms.PlayerState
				if ms.Title != "" {
					state["media_title"] = ms.Title
				}
			}
		}
		return &ActionResult{
			Output: fmt.Sprintf("CastV2 %s | vol=%.0f%% muted=%v app=%q", target.Name, rxStatus.VolumeLevel*100, rxStatus.Muted, rxStatus.AppName),
			State:  state,
			Metrics: map[string]any{
				"volume": int(math.Round(rxStatus.VolumeLevel * 100)),
			},
		}, nil

	case "volume_up", "cast-volume-up":
		nextVol := clampFloat(rxStatus.VolumeLevel+0.10, 0, 1)
		return a.setVolume(conn, &nextVol, nil)

	case "volume_down", "cast-volume-down":
		nextVol := clampFloat(rxStatus.VolumeLevel-0.10, 0, 1)
		return a.setVolume(conn, &nextVol, nil)

	case "set_volume":
		lvl := floatParam(params, "level", rxStatus.VolumeLevel)
		if lvl > 1.0 {
			lvl = lvl / 100.0
		}
		lvl = clampFloat(lvl, 0, 1)
		return a.setVolume(conn, &lvl, nil)

	case "mute_toggle", "cast-mute":
		nextMute := !rxStatus.Muted
		if v, ok := params["muted"].(bool); ok {
			nextMute = v
		}
		return a.setVolume(conn, nil, &nextMute)

	case "play", "pause", "toggle", "cast-play-pause":
		if rxStatus.TransportID == "" {
			return &ActionResult{
				Output: fmt.Sprintf("CastV2 %s has no active media application running", target.Name),
				State:  map[string]any{"active_app": rxStatus.AppName, "player_state": "IDLE"},
			}, nil
		}
		ms, err := a.getMediaStatus(conn, rxStatus.TransportID)
		if err != nil || ms.MediaSessionID == 0 {
			return nil, fmt.Errorf("no active Cast media session on %s", target.Name)
		}
		cmd := "PAUSE"
		switch action {
		case "play":
			cmd = "PLAY"
		case "pause":
			cmd = "PAUSE"
		default:
			if ms.PlayerState == "PAUSED" || ms.PlayerState == "IDLE" {
				cmd = "PLAY"
			}
		}
		reqID := a.reqSeq.Add(1)
		if err := a.sendJSON(conn, rxStatus.TransportID, nsCastMedia, map[string]any{
			"type":           cmd,
			"requestId":      reqID,
			"mediaSessionId": ms.MediaSessionID,
		}); err != nil {
			return nil, err
		}
		_, _ = a.readUntil(conn, nsCastMedia, 2*time.Second)
		return &ActionResult{
			Output: fmt.Sprintf("CastV2 media %s sent to %s", cmd, target.Name),
			State:  map[string]any{"player_state": cmd, "active_app": rxStatus.AppName},
		}, nil

	case "stop", "cast-stop":
		if rxStatus.SessionID == "" {
			return &ActionResult{Output: fmt.Sprintf("CastV2 %s is already idle", target.Name)}, nil
		}
		reqID := a.reqSeq.Add(1)
		if err := a.sendJSON(conn, castReceiverID, nsCastReceiver, map[string]any{
			"type":      "STOP",
			"requestId": reqID,
			"sessionId": rxStatus.SessionID,
		}); err != nil {
			return nil, err
		}
		_, _ = a.readUntil(conn, nsCastReceiver, 2*time.Second)
		return &ActionResult{
			Output: fmt.Sprintf("CastV2 stopped session on %s", target.Name),
			State:  map[string]any{"active_app": "", "player_state": "IDLE"},
		}, nil

	default:
		return nil, fmt.Errorf("unsupported Chromecast action %q", action)
	}
}

type castReceiverStatus struct {
	VolumeLevel float64
	Muted       bool
	AppName     string
	SessionID   string
	TransportID string
}

type castMediaStatus struct {
	MediaSessionID int64
	PlayerState    string
	Title          string
}

func (a *ChromecastAdapter) dialCast(ctx context.Context, host string, port int) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 4 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, fmt.Sprintf("%d", port)))
	if err != nil {
		return nil, err
	}
	tlsConn := tls.Client(rawConn, &tls.Config{
		InsecureSkipVerify: true, // CastV2 devices present self-signed hardware certs on LAN
		MinVersion:         tls.VersionTLS12,
	})
	if err := tlsConn.HandshakeContext(ctx); err != nil {
		_ = rawConn.Close()
		return nil, err
	}
	return tlsConn, nil
}

func (a *ChromecastAdapter) getReceiverStatus(conn net.Conn) (castReceiverStatus, error) {
	reqID := a.reqSeq.Add(1)
	if err := a.sendJSON(conn, castReceiverID, nsCastReceiver, map[string]any{
		"type":      "GET_STATUS",
		"requestId": reqID,
	}); err != nil {
		return castReceiverStatus{}, err
	}
	msg, err := a.readUntil(conn, nsCastReceiver, 4*time.Second)
	if err != nil {
		return castReceiverStatus{}, err
	}
	var payload struct {
		Status struct {
			Applications []struct {
				DisplayName string `json:"displayName"`
				SessionID   string `json:"sessionId"`
				TransportID string `json:"transportId"`
			} `json:"applications"`
			Volume struct {
				Level float64 `json:"level"`
				Muted bool    `json:"muted"`
			} `json:"volume"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(msg.PayloadUTF8), &payload); err != nil {
		return castReceiverStatus{}, err
	}
	st := castReceiverStatus{
		VolumeLevel: payload.Status.Volume.Level,
		Muted:       payload.Status.Volume.Muted,
	}
	if len(payload.Status.Applications) > 0 {
		app := payload.Status.Applications[0]
		st.AppName = app.DisplayName
		st.SessionID = app.SessionID
		st.TransportID = app.TransportID
	}
	return st, nil
}

func (a *ChromecastAdapter) getMediaStatus(conn net.Conn, transportID string) (castMediaStatus, error) {
	if err := a.sendJSON(conn, transportID, nsCastConnection, map[string]any{"type": "CONNECT"}); err != nil {
		return castMediaStatus{}, err
	}
	reqID := a.reqSeq.Add(1)
	if err := a.sendJSON(conn, transportID, nsCastMedia, map[string]any{
		"type":      "GET_STATUS",
		"requestId": reqID,
	}); err != nil {
		return castMediaStatus{}, err
	}
	msg, err := a.readUntil(conn, nsCastMedia, 3*time.Second)
	if err != nil {
		return castMediaStatus{}, err
	}
	var payload struct {
		Status []struct {
			MediaSessionID int64  `json:"mediaSessionId"`
			PlayerState    string `json:"playerState"`
			Media          struct {
				Metadata struct {
					Title string `json:"title"`
				} `json:"metadata"`
			} `json:"media"`
		} `json:"status"`
	}
	if err := json.Unmarshal([]byte(msg.PayloadUTF8), &payload); err != nil || len(payload.Status) == 0 {
		return castMediaStatus{}, errors.New("no media status returned")
	}
	return castMediaStatus{
		MediaSessionID: payload.Status[0].MediaSessionID,
		PlayerState:    payload.Status[0].PlayerState,
		Title:          payload.Status[0].Media.Metadata.Title,
	}, nil
}

func (a *ChromecastAdapter) setVolume(conn net.Conn, level *float64, muted *bool) (*ActionResult, error) {
	volObj := map[string]any{}
	if level != nil {
		volObj["level"] = round2(*level)
	}
	if muted != nil {
		volObj["muted"] = *muted
	}
	reqID := a.reqSeq.Add(1)
	if err := a.sendJSON(conn, castReceiverID, nsCastReceiver, map[string]any{
		"type":      "SET_VOLUME",
		"requestId": reqID,
		"volume":    volObj,
	}); err != nil {
		return nil, err
	}
	_, _ = a.readUntil(conn, nsCastReceiver, 3*time.Second)
	st := map[string]any{}
	if level != nil {
		st["volume_level"] = round2(*level)
	}
	if muted != nil {
		st["muted"] = *muted
	}
	return &ActionResult{
		Output: fmt.Sprintf("CastV2 volume updated (%v)", volObj),
		State:  st,
	}, nil
}

func (a *ChromecastAdapter) sendJSON(conn net.Conn, dest, namespace string, body any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	pkt := EncodeCastMessage(CastMessage{
		ProtocolVersion: 0,
		SourceID:        castSenderID,
		DestinationID:   dest,
		Namespace:       namespace,
		PayloadType:     0,
		PayloadUTF8:     string(raw),
	})
	_ = conn.SetWriteDeadline(time.Now().Add(4 * time.Second))
	_, err = conn.Write(pkt)
	return err
}

func (a *ChromecastAdapter) readUntil(conn net.Conn, wantNS string, timeout time.Duration) (CastMessage, error) {
	_ = conn.SetReadDeadline(time.Now().Add(timeout))
	for i := 0; i < 8; i++ {
		msg, err := readCastFrame(conn)
		if err != nil {
			return CastMessage{}, err
		}
		if msg.Namespace == nsCastHeartbeat && bytes.Contains([]byte(msg.PayloadUTF8), []byte("PING")) {
			_ = a.sendJSON(conn, msg.SourceID, nsCastHeartbeat, map[string]any{"type": "PONG"})
			continue
		}
		if msg.Namespace == wantNS {
			return msg, nil
		}
	}
	return CastMessage{}, fmt.Errorf("timed out waiting for CastV2 namespace %s", wantNS)
}

func readCastFrame(r io.Reader) (CastMessage, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return CastMessage{}, err
	}
	msgLen := binary.BigEndian.Uint32(lenBuf[:])
	if msgLen == 0 || msgLen > 1<<20 {
		return CastMessage{}, fmt.Errorf("invalid CastV2 frame length %d", msgLen)
	}
	payload := make([]byte, msgLen)
	if _, err := io.ReadFull(r, payload); err != nil {
		return CastMessage{}, err
	}
	return DecodeCastMessage(payload)
}

func appendProtoVarint(b *bytes.Buffer, fieldNum uint64, val uint64) {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], (fieldNum<<3)|0)
	b.Write(tmp[:n])
	n = binary.PutUvarint(tmp[:], val)
	b.Write(tmp[:n])
}

func appendProtoString(b *bytes.Buffer, fieldNum uint64, s string) {
	appendProtoBytes(b, fieldNum, []byte(s))
}

func appendProtoBytes(b *bytes.Buffer, fieldNum uint64, data []byte) {
	var tmp [binary.MaxVarintLen64]byte
	n := binary.PutUvarint(tmp[:], (fieldNum<<3)|2)
	b.Write(tmp[:n])
	n = binary.PutUvarint(tmp[:], uint64(len(data)))
	b.Write(tmp[:n])
	b.Write(data)
}

func clampFloat(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
