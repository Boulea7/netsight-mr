package discovery

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/mdns"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

func TestMACNormalizationAndOfflineOUILookup(t *testing.T) {
	cases := []struct {
		raw      string
		wantMAC  string
		wantVend string
	}{
		{"0:3:93:1a:2b:3c", "00:03:93:1A:2B:3C", "Apple"},
		{"fc-a1-3e-01-02-03", "FC:A1:3E:01:02:03", "Samsung"},
		{"78:5d:c8:aa:bb:cc", "78:5D:C8:AA:BB:CC", "LG Electronics"},
		{"64:09:80:11:22:33", "64:09:80:11:22:33", "Xiaomi"},
		{"18:68:cb:44:55:66", "18:68:CB:44:55:66", "Hikvision"},
		{"88:b4:a6:00:11:22", "88:B4:A6:00:11:22", "Pico Interactive"},
		{"(incomplete)", "", ""},
		{"ff:ff:ff:ff:ff:ff", "", ""},
	}
	for _, tc := range cases {
		gotMAC := NormalizeMAC(tc.raw)
		if gotMAC != tc.wantMAC {
			t.Fatalf("NormalizeMAC(%q) = %q, want %q", tc.raw, gotMAC, tc.wantMAC)
		}
		if tc.wantVend != "" {
			if gotV := LookupVendor(gotMAC); gotV != tc.wantVend {
				t.Fatalf("LookupVendor(%q) = %q, want %q", gotMAC, gotV, tc.wantVend)
			}
		}
	}
}

func TestMDNSResponseAndDNSSDParsers(t *testing.T) {
	// Round-trip a real RFC 6762/6763 DNS-SD packet using RFC 5737 TEST-NET-3 IP
	pkt, err := mdns.BuildAnnouncementPacket(mdns.ServiceConfig{
		InstanceName: "Q990H-f7c9de7ef52ee0b0c8816e9453526339",
		ServiceType:  "_googlecast._tcp",
		HostName:     "q990h-soundbar",
		Port:         8009,
		TXT:          []string{"fn=Q990H", "md=HW-Q990H"},
		IPs:          []net.IP{net.IPv4(203, 0, 113, 25)},
	}, 120)
	if err != nil {
		t.Fatalf("BuildAnnouncementPacket failed: %v", err)
	}
	parsed := ParseMDNSResponse(pkt)
	if len(parsed.PTRs) == 0 || len(parsed.SRVs) != 1 || len(parsed.TXTs) != 1 || len(parsed.As) != 1 {
		t.Fatalf("unexpected parsed mDNS packet: %+v", parsed)
	}
	if parsed.SRVs[0].Port != 8009 || parsed.TXTs[0].KV["fn"] != "Q990H" || parsed.As[0].IP != "203.0.113.25" {
		t.Fatalf("parsed fields mismatch: srv=%+v txt=%+v a=%+v", parsed.SRVs[0], parsed.TXTs[0], parsed.As[0])
	}

	// Test macOS dns-sd -B and -L output parsing
	inst, ok := ParseDNSSDBrowseLine("12:24:35.375  Add        3   8 local.               _airplay._tcp.       客厅")
	if !ok || inst != "客厅" {
		t.Fatalf("ParseDNSSDBrowseLine failed: inst=%q ok=%v", inst, ok)
	}
	host, port, txt := ParseDNSSDLookupOutput(`Lookup Q990H._googlecast._tcp.local
12:25:01.000  Q990H._googlecast._tcp.local. can be reached at Q990H.local.:8009 (interface 8)
 fn=Q990H md=HW-Q990H id=abc123`)
	if host != "Q990H.local" || port != 8009 || txt["fn"] != "Q990H" || txt["md"] != "HW-Q990H" {
		t.Fatalf("ParseDNSSDLookupOutput mismatch: host=%q port=%d txt=%+v", host, port, txt)
	}
	if ip := ParseDNSSDGetAddrOutput("12:25:01.100  Add  2  8  Q990H.local.  203.0.113.25  120"); ip != "203.0.113.25" {
		t.Fatalf("ParseDNSSDGetAddrOutput mismatch: got %q", ip)
	}
}

func TestSSDPAndONVIFParsers(t *testing.T) {
	rawSSDP := "HTTP/1.1 200 OK\r\nLOCATION: http://198.51.100.20:1400/xml/device_description.xml\r\nST: urn:schemas-upnp-org:device:MediaRenderer:1\r\nUSN: uuid:demo-tv-1\r\nSERVER: Linux/4.14 UPnP/1.0 LGE WebOS TV/1.0\r\n\r\n"
	rec, ok := ParseSSDPResponse(rawSSDP)
	if !ok || rec.Location != "http://198.51.100.20:1400/xml/device_description.xml" {
		t.Fatalf("ParseSSDPResponse failed: %+v ok=%v", rec, ok)
	}
	upnpXML := []byte(`<?xml version="1.0"?><root><device><deviceType>urn:schemas-upnp-org:device:MediaRenderer:1</deviceType><friendlyName>Living Room OLED</friendlyName><manufacturer>LG Electronics</manufacturer><modelName>OLED65C4</modelName><UDN>uuid:1234</UDN></device></root>`)
	meta, err := ParseUPnPDescriptionXML(upnpXML)
	if err != nil || meta.FriendlyName != "Living Room OLED" || meta.Manufacturer != "LG Electronics" || meta.ModelName != "OLED65C4" {
		t.Fatalf("ParseUPnPDescriptionXML mismatch: %+v err=%v", meta, err)
	}

	probeSOAP := BuildONVIFProbeSOAP("11111111-2222-3333-4444-555555555555")
	if len(probeSOAP) == 0 {
		t.Fatalf("empty ONVIF probe SOAP")
	}
	matchXML := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope" xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery" xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing">
  <e:Body><d:ProbeMatches><d:ProbeMatch>
    <w:EndpointReference><w:Address>urn:uuid:cam-front-1</w:Address></w:EndpointReference>
    <d:Scopes>onvif://www.onvif.org/type/Network_Video_Transmitter onvif://www.onvif.org/name/Front%20Door onvif://www.onvif.org/hardware/IPC-4K</d:Scopes>
    <d:XAddrs>http://198.51.100.50:8080/onvif/device_service</d:XAddrs>
  </d:ProbeMatch></d:ProbeMatches></e:Body>
</e:Envelope>`)
	matches := ParseONVIFProbeMatches(matchXML)
	if len(matches) != 1 || matches[0].IP != "198.51.100.50" || matches[0].Port != 8080 || matches[0].Name != "Front Door" || matches[0].Hardware != "IPC-4K" {
		t.Fatalf("ParseONVIFProbeMatches mismatch: %+v", matches)
	}
}

func TestARPAndBoundedTCPQuickProbe(t *testing.T) {
	bsdOut := `? (198.51.100.10) at 0:3:93:aa:bb:cc on en0 ifscope [ethernet]
? (198.51.100.11) at (incomplete) on en0 ifscope [ethernet]
? (198.51.100.255) at ff:ff:ff:ff:ff:ff on en0 ifscope [ethernet]
? (198.51.100.12) at fc:a1:3e:11:22:33 on en0 ifscope [ethernet]`
	entries := ParseBSDARPOutput(bsdOut)
	if len(entries) != 2 {
		t.Fatalf("expected 2 valid BSD ARP entries, got %+v", entries)
	}
	if entries[0].MAC != "00:03:93:AA:BB:CC" || entries[0].Vendor != "Apple" {
		t.Fatalf("unexpected first ARP entry: %+v", entries[0])
	}
	if entries[1].Vendor != "Samsung" {
		t.Fatalf("unexpected second ARP entry: %+v", entries[1])
	}

	// Start a real ephemeral local TCP listener and verify QuickProbeHosts finds it cleanly
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen failed: %v", err)
	}
	defer ln.Close()
	port := ln.Addr().(*net.TCPAddr).Port

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	res := QuickProbeHosts(ctx, []string{"127.0.0.1"}, []int{port}, 300*time.Millisecond)
	pr, ok := res["127.0.0.1"]
	if !ok || len(pr.OpenPorts) != 1 || pr.OpenPorts[0] != port {
		t.Fatalf("QuickProbeHosts did not detect open loopback port %d: %+v", port, res)
	}
}

func TestScannerMergeAndTruthfulClassification(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("store.Open failed: %v", err)
	}
	_ = st.UpsertONVIF(store.ONVIFCameraCreds{
		ID:      "onvif-cam",
		Name:    "Door Cam",
		Host:    "198.51.100.50",
		Port:    80,
		RTSPURL: "rtsp://198.51.100.50:554/stream1",
	})

	sc := NewScanner(st)
	merged := sc.mergeDiscoveries(
		[]MDNSRecord{
			{InstanceName: "Q990H-001122334455667788", ServiceType: "_googlecast._tcp", HostName: "q990h.local", IP: "198.51.100.30", Port: 8009, TXT: map[string]string{"fn": "Q990H", "md": "HW-Q990H"}},
			{InstanceName: "客厅", ServiceType: "_airplay._tcp", HostName: "living.local", IP: "198.51.100.31", Port: 7000},
		},
		nil,
		[]ONVIFProbeMatch{
			{IP: "198.51.100.50", Port: 80, Name: "Door Cam", XAddr: "http://198.51.100.50/onvif/device_service"},
		},
		[]ARPEntry{
			{IP: "198.51.100.30", MAC: "FC:A1:3E:01:02:03", Vendor: "Samsung"},
		},
		map[string]PortProbeResult{
			"198.51.100.30": {IP: "198.51.100.30", OpenPorts: []int{8009}, LatencyMS: 3},
		},
		st.Credentials(),
		time.Now().UTC().Format(time.RFC3339),
	)

	byName := make(map[string]Device)
	for _, d := range merged {
		byName[d.Name] = d
	}
	if d, ok := byName["Q990H"]; !ok || d.OnboardingStatus != StatusLiveReady || d.Vendor != "Samsung" {
		t.Fatalf("expected Q990H LIVE_READY Samsung, got %+v ok=%v", d, ok)
	}
	if d, ok := byName["客厅"]; !ok || d.OnboardingStatus != StatusPairingRequired || d.Protocol != "airplay" {
		t.Fatalf("expected 客厅 PAIRING_REQUIRED airplay, got %+v ok=%v", d, ok)
	}
	if d, ok := byName["Door Cam"]; !ok || d.OnboardingStatus != StatusConfigured || !d.HasVideo {
		t.Fatalf("expected Door Cam CONFIGURED with video, got %+v ok=%v", d, ok)
	}
}
