package adapters

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

func TestHomeAssistantRESTWebSocketAndWebRTC(t *testing.T) {
	var calledService string
	var stateChangedDelivered = make(chan StateChangeEvent, 2)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/api/":
			if r.Header.Get("Authorization") != "Bearer test-ha-tok" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"message":"API running."}`))
		case r.URL.Path == "/api/websocket":
			ws, err := wsclient.Upgrade(w, r)
			if err != nil {
				return
			}
			defer ws.Close()
			_ = ws.WriteJSON(map[string]any{"type": "auth_required"})
			var auth struct {
				AccessToken string `json:"access_token"`
			}
			if err := ws.ReadJSON(&auth); err != nil || auth.AccessToken != "test-ha-tok" {
				_ = ws.WriteJSON(map[string]any{"type": "auth_invalid"})
				return
			}
			_ = ws.WriteJSON(map[string]any{"type": "auth_ok"})
			for {
				var cmd map[string]any
				if err := ws.ReadJSON(&cmd); err != nil {
					return
				}
				id := cmd["id"]
				switch cmd["type"] {
				case "get_states":
					_ = ws.WriteJSON(map[string]any{
						"id": id, "type": "result", "success": true,
						"result": []map[string]any{
							{"entity_id": "light.xiaomi_desk_lamp", "state": "on", "attributes": map[string]any{"friendly_name": "Xiaomi Desk Lamp", "brightness": 180}},
							{"entity_id": "camera.front_door", "state": "streaming", "attributes": map[string]any{"friendly_name": "Front Door Cam"}},
						},
					})
				case "config/area_registry/list":
					_ = ws.WriteJSON(map[string]any{
						"id": id, "type": "result", "success": true,
						"result": []map[string]any{{"area_id": "studio", "name": "Studio"}},
					})
				case "subscribe_events":
					_ = ws.WriteJSON(map[string]any{"id": id, "type": "result", "success": true})
					_ = ws.WriteJSON(map[string]any{
						"id": id, "type": "event",
						"event": map[string]any{
							"event_type": "state_changed",
							"data": map[string]any{
								"entity_id": "light.xiaomi_desk_lamp",
								"new_state": map[string]any{"entity_id": "light.xiaomi_desk_lamp", "state": "off", "attributes": map[string]any{}},
							},
						},
					})
				case "camera/webrtc_offer":
					_ = ws.WriteJSON(map[string]any{
						"id": id, "type": "result", "success": true,
						"result": map[string]any{"answer": "v=0\r\no=- 1 1 IN IP4 127.0.0.1\r\n"},
					})
				}
			}
		case strings.HasPrefix(r.URL.Path, "/api/services/"):
			calledService = strings.TrimPrefix(r.URL.Path, "/api/services/")
			_, _ = w.Write([]byte(`[]`))
		case strings.HasPrefix(r.URL.Path, "/api/states/"):
			_, _ = w.Write([]byte(`{"entity_id":"light.xiaomi_desk_lamp","state":"off","attributes":{"friendly_name":"Xiaomi Desk Lamp"}}`))
		}
	}))
	defer srv.Close()

	ha := NewHomeAssistantAdapter(srv.Client(), func(ev StateChangeEvent) {
		select {
		case stateChangedDelivered <- ev:
		default:
		}
	})
	defer ha.Disconnect()

	devs, err := ha.Configure(context.Background(), srv.URL, "test-ha-tok")
	if err != nil {
		t.Fatalf("HA Configure failed: %v", err)
	}
	if len(devs) != 2 {
		t.Fatalf("expected 2 imported HA devices, got %d", len(devs))
	}

	// Verify live state_changed subscription delivered
	select {
	case ev := <-stateChangedDelivered:
		if ev.DeviceID != "ha-light-xiaomi_desk_lamp" {
			t.Fatalf("unexpected state_changed event: %+v", ev)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for HA state_changed event")
	}

	// Verify service call
	res, err := ha.Execute(context.Background(), DeviceTarget{ID: "ha-light-xiaomi_desk_lamp", EntityID: "light.xiaomi_desk_lamp"}, "toggle", nil)
	if err != nil || calledService != "light/toggle" {
		t.Fatalf("HA Execute failed: called=%q res=%+v err=%v", calledService, res, err)
	}

	// Verify camera/webrtc_offer SDP exchange
	ans, err := ha.CameraWebRTCOffer(context.Background(), "camera.front_door", "v=0\r\n")
	if err != nil || !strings.HasPrefix(ans, "v=0") {
		t.Fatalf("HA CameraWebRTCOffer failed: ans=%q err=%v", ans, err)
	}
}

func TestMatterWebSocketAdapter(t *testing.T) {
	var gotCmd string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := wsclient.Upgrade(w, r)
		if err != nil {
			return
		}
		defer ws.Close()
		_ = ws.WriteJSON(map[string]any{"fabric_id": 1, "schema_version": 11})
		var req struct {
			MessageID string         `json:"message_id"`
			Command   string         `json:"command"`
			Args      map[string]any `json:"args"`
		}
		if err := ws.ReadJSON(&req); err != nil {
			return
		}
		gotCmd = req.Command
		switch req.Command {
		case "start_listening":
			_ = ws.WriteJSON(map[string]any{
				"message_id": req.MessageID,
				"result": []map[string]any{
					{
						"node_id":   7,
						"available": true,
						"attributes": map[string]any{
							"0/40/1": "Nanoleaf",
							"0/40/3": "Essentials Bulb",
							"1/6/0":  true,
							"1/8/0":  180,
						},
					},
				},
			})
		case "device_command":
			_ = ws.WriteJSON(map[string]any{"message_id": req.MessageID, "result": map[string]any{"ok": true}})
		case "read_attribute":
			_ = ws.WriteJSON(map[string]any{"message_id": req.MessageID, "result": true})
		}
	}))
	defer srv.Close()

	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	m := NewMatterAdapter(nil)
	devs, err := m.Configure(context.Background(), wsURL)
	if err != nil || len(devs) != 1 || devs[0].ID != "matter-node-7" {
		t.Fatalf("Matter Configure failed: devs=%+v err=%v", devs, err)
	}
	res, err := m.Execute(context.Background(), DeviceTarget{ID: "matter-node-7", EntityID: "7"}, "toggle", nil)
	if err != nil || gotCmd != "device_command" || !strings.Contains(res.Output, "Toggle") {
		t.Fatalf("Matter toggle failed: cmd=%q res=%+v err=%v", gotCmd, res, err)
	}
	resR, err := m.Execute(context.Background(), DeviceTarget{ID: "matter-node-7", EntityID: "7"}, "read_attribute", nil)
	if err != nil || gotCmd != "read_attribute" || !strings.Contains(resR.Output, "true") {
		t.Fatalf("Matter read_attribute failed: cmd=%q res=%+v err=%v", gotCmd, resR, err)
	}
}

func TestMiIOAES128CBCAndLiveUDPHandshake(t *testing.T) {
	tokenHex := "0123456789abcdef0123456789abcdef"
	tokenBytes, _ := hex.DecodeString(tokenHex)

	// 1. Verify packet encode/decode & MD5 checksum tamper rejection
	plain := []byte(`{"id":1,"method":"get_properties","params":[{"did":"123","siid":2,"piid":1}]}`)
	pkt, err := EncodeMiIOPacket(0x04050607, 1000, tokenBytes, plain)
	if err != nil {
		t.Fatalf("EncodeMiIOPacket failed: %v", err)
	}
	did, stamp, decoded, err := DecodeMiIOPacket(pkt, tokenBytes)
	if err != nil || did != 0x04050607 || stamp != 1000 || !bytes.Equal(decoded, plain) {
		t.Fatalf("DecodeMiIOPacket mismatch: did=%x stamp=%d plain=%q err=%v", did, stamp, string(decoded), err)
	}
	// Corrupt checksum byte -> must reject
	pkt[20] ^= 0xFF
	if _, _, _, err := DecodeMiIOPacket(pkt, tokenBytes); err == nil {
		t.Fatalf("expected tampered miIO packet to fail MD5 verification")
	}

	// 2. End-to-end local UDP server handling Hello + miIO.info + set_properties
	udpConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("ListenUDP failed: %v", err)
	}
	defer udpConn.Close()
	port := udpConn.LocalAddr().(*net.UDPAddr).Port

	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, rerr := udpConn.ReadFromUDP(buf)
			if rerr != nil {
				return
			}
			if bytes.Equal(buf[:n], MiIOHelloPacket) {
				helloResp := make([]byte, 32)
				copy(helloResp, MiIOHelloPacket)
				helloResp[8], helloResp[9], helloResp[10], helloResp[11] = 0x01, 0x02, 0x03, 0x04
				helloResp[12], helloResp[13], helloResp[14], helloResp[15] = 0x00, 0x00, 0x01, 0x00
				_, _ = udpConn.WriteToUDP(helloResp, addr)
				continue
			}
			gotDID, gotStamp, reqPlain, derr := DecodeMiIOPacket(buf[:n], tokenBytes)
			if derr != nil {
				continue
			}
			var rpc struct {
				ID     int    `json:"id"`
				Method string `json:"method"`
			}
			_ = json.Unmarshal(reqPlain, &rpc)
			var respJSON []byte
			if rpc.Method == "miIO.info" {
				respJSON, _ = json.Marshal(map[string]any{"id": rpc.ID, "result": map[string]any{"model": "yeelink.light.lamp4"}})
			} else {
				respJSON, _ = json.Marshal(map[string]any{"id": rpc.ID, "result": []map[string]any{{"code": 0}}})
			}
			if outPkt, eerr := EncodeMiIOPacket(gotDID, gotStamp+1, tokenBytes, respJSON); eerr == nil {
				_, _ = udpConn.WriteToUDP(outPkt, addr)
			}
		}
	}()

	st, _ := store.Open(t.TempDir())
	miio := NewMiIOAdapter(st, nil)
	gotDID, model, _, err := miio.ProbeAndInfo(context.Background(), "127.0.0.1", port, tokenHex)
	if err != nil || gotDID != 0x01020304 || model != "yeelink.light.lamp4" {
		t.Fatalf("ProbeAndInfo mismatch: did=%x model=%q err=%v", gotDID, model, err)
	}
	_ = st.UpsertMiIO(store.MiIODeviceCreds{ID: "miio-lamp", Name: "Lamp", IP: "127.0.0.1", Token: tokenHex, DID: gotDID, Model: model})
	res, err := miio.Execute(context.Background(), DeviceTarget{ID: "miio-lamp", IP: "127.0.0.1", Port: port}, "set_properties", map[string]any{"siid": 2, "piid": 1, "value": true})
	if err != nil || !strings.Contains(res.Output, "set_properties") {
		t.Fatalf("miIO set_properties failed: res=%+v err=%v", res, err)
	}
}

func TestONVIFClockSkewDigestProfilesStreamAndPTZ(t *testing.T) {
	var sawOrder []string
	var sawDigest bool
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, _ := io.ReadAll(r.Body)
		body := string(bodyBytes)
		w.Header().Set("Content-Type", "application/soap+xml")
		switch {
		case strings.Contains(body, "GetSystemDateAndTime"):
			sawOrder = append(sawOrder, "GetSystemDateAndTime")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetSystemDateAndTimeResponse><SystemDateAndTime><UTCDateTime><Time><Hour>12</Hour><Minute>0</Minute><Second>0</Second></Time><Date><Year>2026</Year><Month>12</Month><Day>3</Day></Date></UTCDateTime></SystemDateAndTime></GetSystemDateAndTimeResponse></s:Body></s:Envelope>`))
		case strings.Contains(body, "GetCapabilities"):
			sawOrder = append(sawOrder, "GetCapabilities")
			if strings.Contains(body, "PasswordDigest") {
				sawDigest = true
			}
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetCapabilitiesResponse><Capabilities><Media><XAddr>` + srv.URL + `/media</XAddr></Media><PTZ><XAddr>` + srv.URL + `/ptz</XAddr></PTZ></Capabilities></GetCapabilitiesResponse></s:Body></s:Envelope>`))
		case strings.Contains(body, "GetProfiles"):
			sawOrder = append(sawOrder, "GetProfiles")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetProfilesResponse><Profiles token="Profile_1"><PTZConfiguration><Name>PTZ1</Name></PTZConfiguration></Profiles></GetProfilesResponse></s:Body></s:Envelope>`))
		case strings.Contains(body, "GetStreamUri"):
			sawOrder = append(sawOrder, "GetStreamUri")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetStreamUriResponse><MediaUri><Uri>rtsp://198.51.100.50:554/h264</Uri></MediaUri></GetStreamUriResponse></s:Body></s:Envelope>`))
		case strings.Contains(body, "GetSnapshotUri"):
			sawOrder = append(sawOrder, "GetSnapshotUri")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><GetSnapshotUriResponse><MediaUri><Uri>http://198.51.100.50/snap.jpg</Uri></MediaUri></GetSnapshotUriResponse></s:Body></s:Envelope>`))
		case strings.Contains(body, "ContinuousMove"):
			sawOrder = append(sawOrder, "ContinuousMove")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><ContinuousMoveResponse/></s:Body></s:Envelope>`))
		case strings.Contains(body, "Stop"):
			sawOrder = append(sawOrder, "Stop")
			_, _ = w.Write([]byte(`<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body><StopResponse/></s:Body></s:Envelope>`))
		}
	}))
	defer srv.Close()

	st, _ := store.Open(t.TempDir())
	onvif := NewONVIFAdapter(st, srv.Client())
	probe, err := onvif.ProbeCamera(context.Background(), srv.URL+"/device", "admin", "cam-pass")
	if err != nil {
		t.Fatalf("ONVIF ProbeCamera failed: %v", err)
	}
	if len(sawOrder) < 5 || sawOrder[0] != "GetSystemDateAndTime" || !sawDigest {
		t.Fatalf("ONVIF must call GetSystemDateAndTime FIRST and send PasswordDigest: order=%v digest=%v", sawOrder, sawDigest)
	}
	if probe.ProfileToken != "Profile_1" || probe.RTSPURL != "rtsp://198.51.100.50:554/h264" || !probe.HasPTZ {
		t.Fatalf("unexpected ONVIF probe: %+v", probe)
	}

	_ = st.UpsertONVIF(store.ONVIFCameraCreds{
		ID: "cam-1", Name: "Entry", XAddr: srv.URL + "/device", PTZXAddr: probe.PTZXAddr,
		ProfileToken: probe.ProfileToken, Username: "admin", Password: "cam-pass", HasPTZ: true,
	})
	if _, err := onvif.Execute(context.Background(), DeviceTarget{ID: "cam-1"}, "ptz-left", nil); err != nil {
		t.Fatalf("ONVIF PTZ failed: %v", err)
	}
	joined := strings.Join(sawOrder, ",")
	if !strings.Contains(joined, "ContinuousMove,Stop") {
		t.Fatalf("expected ContinuousMove followed by Stop, got %s", joined)
	}
}

func TestWebOSAndTizenAdapters(t *testing.T) {
	// LG webOS SSAP mock server
	var gotToast string
	webosSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := wsclient.Upgrade(w, r)
		if err != nil {
			return
		}
		defer ws.Close()
		var reg map[string]any
		if err := ws.ReadJSON(&reg); err != nil {
			return
		}
		_ = ws.WriteJSON(map[string]any{"type": "registered", "id": reg["id"], "payload": map[string]any{"client-key": "lg-key-123"}})
		var req struct {
			ID      string         `json:"id"`
			URI     string         `json:"uri"`
			Payload map[string]any `json:"payload"`
		}
		if err := ws.ReadJSON(&req); err != nil {
			return
		}
		if req.URI == "ssap://system.notifications/createToast" {
			gotToast, _ = req.Payload["message"].(string)
		}
		_ = ws.WriteJSON(map[string]any{"type": "response", "id": req.ID, "payload": map[string]any{"returnValue": true}})
	}))
	defer webosSrv.Close()

	h, pStr, _ := net.SplitHostPort(strings.TrimPrefix(webosSrv.URL, "http://"))
	port := 0
	_, _ = io.WriteString(io.Discard, pStr)
	port = webosSrv.Listener.Addr().(*net.TCPAddr).Port

	st, _ := store.Open(t.TempDir())
	lg := NewWebOSAdapter(st)
	res, err := lg.Execute(context.Background(), DeviceTarget{ID: "lg-1", Name: "LG OLED", IP: h, Port: port}, "toast", map[string]any{"message": "Cyber Optics Link"})
	if err != nil || gotToast != "Cyber Optics Link" || !strings.Contains(res.Output, "Cyber Optics Link") {
		t.Fatalf("webOS toast failed: toast=%q res=%+v err=%v", gotToast, res, err)
	}

	// Samsung Tizen WS mock server
	gotTizenKeyCh := make(chan string, 1)
	tizenSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := wsclient.Upgrade(w, r)
		if err != nil {
			return
		}
		defer ws.Close()
		_ = ws.WriteJSON(map[string]any{"event": "ms.channel.connect", "data": map[string]any{"token": "tizen-tok-9"}})
		var cmd struct {
			Params map[string]any `json:"params"`
		}
		if err := ws.ReadJSON(&cmd); err == nil {
			if k, _ := cmd.Params["DataOfCmd"].(string); k != "" {
				gotTizenKeyCh <- k
			}
		}
	}))
	defer tizenSrv.Close()

	th := "127.0.0.1"
	tp := tizenSrv.Listener.Addr().(*net.TCPAddr).Port
	tz := NewTizenAdapter(st, tizenSrv.Client())
	if _, err := tz.Execute(context.Background(), DeviceTarget{ID: "tz-1", Name: "Samsung TV", IP: th, Port: tp}, "mute", nil); err != nil {
		t.Fatalf("Tizen mute failed: %v", err)
	}
	select {
	case gotTizenKey := <-gotTizenKeyCh:
		if gotTizenKey != "KEY_MUTE" {
			t.Fatalf("expected Tizen KEY_MUTE, got %q", gotTizenKey)
		}
	case <-time.After(time.Second):
		t.Fatalf("timed out waiting for Tizen KEY_MUTE")
	}

	// AirPlay /info XML plist probe + 401 HAP pairing truth check
	apSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/info" {
			_, _ = w.Write([]byte(`<?xml version="1.0"?><plist><dict><key>model</key><string>AppleTV14,1</string><key>osBuildVersion</key><string>22J357</string></dict></plist>`))
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer apSrv.Close()
	apPort := apSrv.Listener.Addr().(*net.TCPAddr).Port
	ap := NewAirPlayAdapter(apSrv.Client())
	apRes, err := ap.Execute(context.Background(), DeviceTarget{ID: "ap-1", Name: "客厅", IP: "127.0.0.1", Port: apPort}, "info", nil)
	if err != nil || !strings.Contains(apRes.Output, "AppleTV14,1") {
		t.Fatalf("AirPlay info probe failed: res=%+v err=%v", apRes, err)
	}
	if _, err := ap.Execute(context.Background(), DeviceTarget{ID: "ap-1", Name: "客厅", IP: "127.0.0.1", Port: apPort}, "toggle", nil); err == nil {
		t.Fatalf("expected AirPlay 401 toggle to return pairing-required error")
	}
}

func TestChromecastCastV2ProtobufTLSAndWOL(t *testing.T) {
	// 1. CastV2 protobuf wire codec roundtrip
	orig := CastMessage{
		ProtocolVersion: 0,
		SourceID:        castSenderID,
		DestinationID:   castReceiverID,
		Namespace:       nsCastReceiver,
		PayloadType:     0,
		PayloadUTF8:     `{"type":"GET_STATUS","requestId":1}`,
	}
	framed := EncodeCastMessage(orig)
	dec, err := DecodeCastMessage(framed[4:])
	if err != nil || dec.Namespace != orig.Namespace || dec.PayloadUTF8 != orig.PayloadUTF8 {
		t.Fatalf("CastMessage codec mismatch: %+v err=%v", dec, err)
	}

	// 2. Live TLS CastV2 mock server
	cert := selfSignedTestCert(t)
	tlsLn, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatalf("tls.Listen failed: %v", err)
	}
	defer tlsLn.Close()
	go func() {
		conn, err := tlsLn.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		for {
			msg, err := readCastFrame(conn)
			if err != nil {
				return
			}
			if msg.Namespace == nsCastReceiver {
				reply := EncodeCastMessage(CastMessage{
					SourceID:      castReceiverID,
					DestinationID: msg.SourceID,
					Namespace:     nsCastReceiver,
					PayloadUTF8:   `{"type":"RECEIVER_STATUS","status":{"volume":{"level":0.42,"muted":false},"applications":[{"displayName":"Spotify","sessionId":"s1","transportId":""}]}}`,
				})
				_, _ = conn.Write(reply)
			}
		}
	}()

	cast := NewChromecastAdapter()
	port := tlsLn.Addr().(*net.TCPAddr).Port
	res, err := cast.Execute(context.Background(), DeviceTarget{ID: "cast-q990h", Name: "Q990H", IP: "127.0.0.1", Port: port}, "status", nil)
	if err != nil || !strings.Contains(res.Output, "42%") || !strings.Contains(res.Output, "Spotify") {
		t.Fatalf("Chromecast CastV2 status failed: res=%+v err=%v", res, err)
	}

	// 3. Real Wake-on-LAN 102-byte UDP magic packet
	wolRecv, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 0})
	if err != nil {
		t.Fatalf("WOL udp listen failed: %v", err)
	}
	defer wolRecv.Close()

	wol := &WOLAdapter{broadcastAddr: wolRecv.LocalAddr().String()}
	if _, err := wol.Execute(context.Background(), DeviceTarget{MAC: "AA:BB:CC:11:22:33"}, "wake", nil); err != nil {
		t.Fatalf("WOL Execute failed: %v", err)
	}
	_ = wolRecv.SetReadDeadline(time.Now().Add(time.Second))
	buf := make([]byte, 256)
	n, _, err := wolRecv.ReadFromUDP(buf)
	if err != nil || n != 102 {
		t.Fatalf("expected 102-byte WOL packet, got n=%d err=%v", n, err)
	}
	for i := 0; i < 6; i++ {
		if buf[i] != 0xFF {
			t.Fatalf("WOL sync header byte %d = 0x%x, want 0xFF", i, buf[i])
		}
	}
}

func selfSignedTestCert(t *testing.T) tls.Certificate {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "cast-test"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		t.Fatalf("create cert: %v", err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: priv}
}
