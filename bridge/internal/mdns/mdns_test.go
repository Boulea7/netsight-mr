package mdns

import (
	"bytes"
	"encoding/binary"
	"net"
	"testing"
)

func TestBuildAnnouncementAndQueryMatching(t *testing.T) {
	cfg := ServiceConfig{
		InstanceName: "NetDeck Bridge",
		ServiceType:  "_netsight._tcp",
		Domain:       "local",
		HostName:     "netsight-demo",
		Port:         9477,
		TXT:          []string{"version=0.1.0", "mode=demo", "ws=/ws/telemetry"},
		// RFC 5737 TEST-NET-3 documentation IP (zero RFC1918/Tailscale leak)
		IPs: []net.IP{net.IPv4(203, 0, 113, 10)},
	}

	pkt, err := BuildAnnouncementPacket(cfg, defaultTTL)
	if err != nil {
		t.Fatalf("BuildAnnouncementPacket failed: %v", err)
	}
	if len(pkt) < 12 {
		t.Fatalf("packet too short: %d", len(pkt))
	}
	flags := binary.BigEndian.Uint16(pkt[2:4])
	if flags != 0x8400 {
		t.Fatalf("expected authoritative response flags 0x8400, got 0x%04x", flags)
	}
	anCount := binary.BigEndian.Uint16(pkt[6:8])
	if anCount != 5 {
		t.Fatalf("expected 5 DNS answer records (2 PTR + SRV + TXT + A), got %d", anCount)
	}
	if !bytes.Contains(pkt, []byte("_netsight")) || !bytes.Contains(pkt, []byte("mode=demo")) {
		t.Fatalf("announcement packet missing expected DNS-SD labels/TXT payload")
	}

	// Verify ShouldRespond on matching queries
	qService, err := BuildQueryPacket("_netsight._tcp.local.", dnsTypePTR)
	if err != nil {
		t.Fatalf("BuildQueryPacket failed: %v", err)
	}
	if !ShouldRespond(qService, cfg) {
		t.Fatalf("expected ShouldRespond=true for _netsight._tcp.local. PTR query")
	}

	qEnum, _ := BuildQueryPacket("_services._dns-sd._udp.local.", dnsTypePTR)
	if !ShouldRespond(qEnum, cfg) {
		t.Fatalf("expected ShouldRespond=true for service enumeration query")
	}

	qHost, _ := BuildQueryPacket("netsight-demo.local.", dnsTypeA)
	if !ShouldRespond(qHost, cfg) {
		t.Fatalf("expected ShouldRespond=true for host A query")
	}

	// Unrelated query and response packets must be ignored
	qOther, _ := BuildQueryPacket("_http._tcp.local.", dnsTypePTR)
	if ShouldRespond(qOther, cfg) {
		t.Fatalf("expected ShouldRespond=false for unrelated service query")
	}
	if ShouldRespond(pkt, cfg) {
		t.Fatalf("expected ShouldRespond=false for DNS response packets")
	}
}
