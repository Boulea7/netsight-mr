package mdns

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log"
	"net"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	mdnsMulticastAddr = "224.0.0.251:5353"
	dnsTypeA          = 1
	dnsTypePTR        = 12
	dnsTypeTXT        = 16
	dnsTypeSRV        = 33
	dnsTypeANY        = 255
	dnsClassIN        = 1
	dnsClassINFlush   = 0x8001
	defaultTTL        = 120
)

// ServiceConfig describes a DNS-SD service to advertise on the LAN.
type ServiceConfig struct {
	InstanceName string
	ServiceType  string // e.g. "_netsight._tcp"
	Domain       string // defaults to "local"
	HostName     string // defaults to sanitized os.Hostname()
	Port         int
	TXT          []string
	IPs          []net.IP
}

// Advertiser broadcasts and responds to mDNS queries for _netsight._tcp.local.
type Advertiser struct {
	cfg    ServiceConfig
	conn   *net.UDPConn
	dst    *net.UDPAddr
	stopCh chan struct{}
	wg     sync.WaitGroup
	mu     sync.Mutex
	closed bool
}

// Start creates and starts an mDNS advertiser. If multicast sockets are unavailable
// in a restricted environment, it returns an error so callers can log and continue gracefully.
func Start(cfg ServiceConfig) (*Advertiser, error) {
	cfg = normalizeConfig(cfg)
	dst, err := net.ResolveUDPAddr("udp4", mdnsMulticastAddr)
	if err != nil {
		return nil, fmt.Errorf("resolve mdns address: %w", err)
	}

	conn, err := net.ListenMulticastUDP("udp4", nil, dst)
	if err != nil {
		return nil, fmt.Errorf("listen mdns multicast: %w", err)
	}
	_ = conn.SetReadBuffer(65536)

	adv := &Advertiser{
		cfg:    cfg,
		conn:   conn,
		dst:    dst,
		stopCh: make(chan struct{}),
	}

	// Send initial unsolicited announcement.
	if pkt, err := BuildAnnouncementPacket(cfg, defaultTTL); err == nil {
		_, _ = conn.WriteToUDP(pkt, dst)
	}

	adv.wg.Add(1)
	go adv.serveLoop()
	return adv, nil
}

// Close sends a TTL=0 goodbye packet and closes the multicast listener.
func (a *Advertiser) Close() error {
	if a == nil {
		return nil
	}
	a.mu.Lock()
	if a.closed {
		a.mu.Unlock()
		return nil
	}
	a.closed = true
	close(a.stopCh)
	if a.conn != nil {
		if pkt, err := BuildAnnouncementPacket(a.cfg, 0); err == nil {
			_, _ = a.conn.WriteToUDP(pkt, a.dst)
		}
		_ = a.conn.Close()
	}
	a.mu.Unlock()
	a.wg.Wait()
	return nil
}

func (a *Advertiser) serveLoop() {
	defer a.wg.Done()
	buf := make([]byte, 4096)
	for {
		_ = a.conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
		n, _, err := a.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-a.stopCh:
				return
			default:
			}
			if ne, ok := err.(net.Error); ok && ne.Timeout() {
				continue
			}
			return
		}
		if ShouldRespond(buf[:n], a.cfg) {
			if pkt, err := BuildAnnouncementPacket(a.cfg, defaultTTL); err == nil {
				if _, werr := a.conn.WriteToUDP(pkt, a.dst); werr != nil {
					log.Printf("mdns write warning: %v", werr)
				}
			}
		}
	}
}

func normalizeConfig(cfg ServiceConfig) ServiceConfig {
	if strings.TrimSpace(cfg.InstanceName) == "" {
		cfg.InstanceName = "NetDeck Bridge"
	}
	if strings.TrimSpace(cfg.ServiceType) == "" {
		cfg.ServiceType = "_netsight._tcp"
	}
	cfg.ServiceType = strings.TrimSuffix(cfg.ServiceType, ".")
	cfg.ServiceType = strings.TrimSuffix(cfg.ServiceType, ".local")
	if strings.TrimSpace(cfg.Domain) == "" {
		cfg.Domain = "local"
	}
	cfg.Domain = strings.Trim(cfg.Domain, ".")
	if strings.TrimSpace(cfg.HostName) == "" {
		if h, err := os.Hostname(); err == nil && h != "" {
			cfg.HostName = sanitizeHostLabel(h)
		} else {
			cfg.HostName = "netsight-host"
		}
	} else {
		cfg.HostName = sanitizeHostLabel(cfg.HostName)
	}
	if cfg.Port <= 0 {
		cfg.Port = 9477
	}
	if len(cfg.IPs) == 0 {
		cfg.IPs = discoverLocalIPv4()
	}
	return cfg
}

func sanitizeHostLabel(h string) string {
	h = strings.TrimSuffix(h, ".local")
	if idx := strings.IndexByte(h, '.'); idx > 0 {
		h = h[:idx]
	}
	var b strings.Builder
	for _, r := range h {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "netsight-host"
	}
	return b.String()
}

func discoverLocalIPv4() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	var ips []net.IP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok {
				continue
			}
			v4 := ipNet.IP.To4()
			if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() {
				continue
			}
			ips = append(ips, v4)
		}
	}
	if len(ips) == 0 {
		return []net.IP{net.IPv4(127, 0, 0, 1)}
	}
	return ips
}

// ServiceFQDN returns the full PTR service name, e.g. "_netsight._tcp.local.".
func (c ServiceConfig) ServiceFQDN() string {
	n := normalizeConfig(c)
	return fmt.Sprintf("%s.%s.", n.ServiceType, n.Domain)
}

// InstanceFQDN returns the full instance name, e.g. "NetDeck Bridge._netsight._tcp.local.".
func (c ServiceConfig) InstanceFQDN() string {
	n := normalizeConfig(c)
	return fmt.Sprintf("%s.%s.%s.", n.InstanceName, n.ServiceType, n.Domain)
}

// HostFQDN returns the target host name, e.g. "netsight-host.local.".
func (c ServiceConfig) HostFQDN() string {
	n := normalizeConfig(c)
	return fmt.Sprintf("%s.%s.", n.HostName, n.Domain)
}

// BuildAnnouncementPacket builds an RFC 6762 / RFC 6763 DNS-SD response packet.
func BuildAnnouncementPacket(cfg ServiceConfig, ttl uint32) ([]byte, error) {
	cfg = normalizeConfig(cfg)
	serviceName := cfg.ServiceFQDN()
	instanceName := cfg.InstanceFQDN()
	hostName := cfg.HostFQDN()
	enumName := fmt.Sprintf("_services._dns-sd._udp.%s.", cfg.Domain)

	var records [][]byte
	// 1. Service-type enumeration PTR
	ptrEnum, err := encodePTRRecord(enumName, serviceName, ttl)
	if err != nil {
		return nil, err
	}
	records = append(records, ptrEnum)

	// 2. Service PTR -> Instance
	ptrSvc, err := encodePTRRecord(serviceName, instanceName, ttl)
	if err != nil {
		return nil, err
	}
	records = append(records, ptrSvc)

	// 3. SRV Instance -> Host:Port
	srvRec, err := encodeSRVRecord(instanceName, hostName, uint16(cfg.Port), ttl)
	if err != nil {
		return nil, err
	}
	records = append(records, srvRec)

	// 4. TXT Instance -> metadata pairs
	txtRec, err := encodeTXTRecord(instanceName, cfg.TXT, ttl)
	if err != nil {
		return nil, err
	}
	records = append(records, txtRec)

	// 5. A records for host IPv4 addresses
	for _, ip := range cfg.IPs {
		v4 := ip.To4()
		if v4 == nil {
			continue
		}
		aRec, err := encodeARecord(hostName, v4, ttl)
		if err != nil {
			return nil, err
		}
		records = append(records, aRec)
	}

	var pkt bytes.Buffer
	header := make([]byte, 12)
	binary.BigEndian.PutUint16(header[0:2], 0)                  // ID = 0 for mDNS
	binary.BigEndian.PutUint16(header[2:4], 0x8400)             // QR=1, AA=1
	binary.BigEndian.PutUint16(header[4:6], 0)                  // QDCOUNT
	binary.BigEndian.PutUint16(header[6:8], uint16(len(records))) // ANCOUNT
	binary.BigEndian.PutUint16(header[8:10], 0)                 // NSCOUNT
	binary.BigEndian.PutUint16(header[10:12], 0)                // ARCOUNT
	pkt.Write(header)
	for _, rec := range records {
		pkt.Write(rec)
	}
	return pkt.Bytes(), nil
}

// ShouldRespond inspects an incoming raw mDNS DNS packet and reports whether any
// question asks for our service type, service enumeration, instance, or host.
func ShouldRespond(pkt []byte, cfg ServiceConfig) bool {
	if len(pkt) < 12 {
		return false
	}
	flags := binary.BigEndian.Uint16(pkt[2:4])
	// Ignore responses (QR bit set).
	if flags&0x8000 != 0 {
		return false
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	if qdCount == 0 {
		return false
	}
	cfg = normalizeConfig(cfg)
	wantService := strings.ToLower(strings.TrimSuffix(cfg.ServiceFQDN(), "."))
	wantInstance := strings.ToLower(strings.TrimSuffix(cfg.InstanceFQDN(), "."))
	wantHost := strings.ToLower(strings.TrimSuffix(cfg.HostFQDN(), "."))
	wantEnum := strings.ToLower(fmt.Sprintf("_services._dns-sd._udp.%s", cfg.Domain))

	offset := 12
	for i := 0; i < qdCount; i++ {
		name, nextOffset, ok := decodeDNSName(pkt, offset)
		if !ok || nextOffset+4 > len(pkt) {
			return false
		}
		qtype := binary.BigEndian.Uint16(pkt[nextOffset : nextOffset+2])
		offset = nextOffset + 4

		lower := strings.ToLower(strings.TrimSuffix(name, "."))
		switch lower {
		case wantEnum, wantService:
			if qtype == dnsTypePTR || qtype == dnsTypeANY {
				return true
			}
		case wantInstance:
			if qtype == dnsTypeSRV || qtype == dnsTypeTXT || qtype == dnsTypeANY {
				return true
			}
		case wantHost:
			if qtype == dnsTypeA || qtype == dnsTypeANY {
				return true
			}
		}
	}
	return false
}

// BuildQueryPacket constructs an mDNS query packet for testing and discovery helpers.
func BuildQueryPacket(name string, qtype uint16) ([]byte, error) {
	encoded, err := encodeDNSName(name)
	if err != nil {
		return nil, err
	}
	var pkt bytes.Buffer
	header := make([]byte, 12)
	binary.BigEndian.PutUint16(header[4:6], 1) // QDCOUNT=1
	pkt.Write(header)
	pkt.Write(encoded)
	tail := make([]byte, 4)
	binary.BigEndian.PutUint16(tail[0:2], qtype)
	binary.BigEndian.PutUint16(tail[2:4], dnsClassIN)
	pkt.Write(tail)
	return pkt.Bytes(), nil
}

func encodePTRRecord(owner, target string, ttl uint32) ([]byte, error) {
	rdata, err := encodeDNSName(target)
	if err != nil {
		return nil, err
	}
	return encodeRR(owner, dnsTypePTR, dnsClassIN, ttl, rdata)
}

func encodeSRVRecord(owner, target string, port uint16, ttl uint32) ([]byte, error) {
	targetBytes, err := encodeDNSName(target)
	if err != nil {
		return nil, err
	}
	var rdata bytes.Buffer
	meta := make([]byte, 6)
	binary.BigEndian.PutUint16(meta[0:2], 0)    // priority
	binary.BigEndian.PutUint16(meta[2:4], 0)    // weight
	binary.BigEndian.PutUint16(meta[4:6], port) // port
	rdata.Write(meta)
	rdata.Write(targetBytes)
	return encodeRR(owner, dnsTypeSRV, dnsClassINFlush, ttl, rdata.Bytes())
}

func encodeTXTRecord(owner string, kv []string, ttl uint32) ([]byte, error) {
	var rdata bytes.Buffer
	if len(kv) == 0 {
		rdata.WriteByte(0)
	} else {
		for _, item := range kv {
			if len(item) > 255 {
				item = item[:255]
			}
			rdata.WriteByte(byte(len(item)))
			rdata.WriteString(item)
		}
	}
	return encodeRR(owner, dnsTypeTXT, dnsClassINFlush, ttl, rdata.Bytes())
}

func encodeARecord(owner string, ip net.IP, ttl uint32) ([]byte, error) {
	return encodeRR(owner, dnsTypeA, dnsClassINFlush, ttl, ip.To4())
}

func encodeRR(owner string, rtype, rclass uint16, ttl uint32, rdata []byte) ([]byte, error) {
	nameBytes, err := encodeDNSName(owner)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.Write(nameBytes)
	fixed := make([]byte, 10)
	binary.BigEndian.PutUint16(fixed[0:2], rtype)
	binary.BigEndian.PutUint16(fixed[2:4], rclass)
	binary.BigEndian.PutUint32(fixed[4:8], ttl)
	binary.BigEndian.PutUint16(fixed[8:10], uint16(len(rdata)))
	b.Write(fixed)
	b.Write(rdata)
	return b.Bytes(), nil
}

func encodeDNSName(name string) ([]byte, error) {
	trimmed := strings.TrimSuffix(name, ".")
	if trimmed == "" {
		return []byte{0}, nil
	}
	labels := strings.Split(trimmed, ".")
	var b bytes.Buffer
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return nil, fmt.Errorf("invalid dns label %q in %q", label, name)
		}
		b.WriteByte(byte(len(label)))
		b.WriteString(label)
	}
	b.WriteByte(0)
	return b.Bytes(), nil
}

func decodeDNSName(pkt []byte, start int) (string, int, bool) {
	var labels []string
	offset := start
	endOffset := start
	jumped := false
	seen := 0

	for {
		if offset >= len(pkt) {
			return "", 0, false
		}
		length := int(pkt[offset])
		if length == 0 {
			if !jumped {
				endOffset = offset + 1
			}
			break
		}
		// Pointer compression
		if length&0xC0 == 0xC0 {
			if offset+1 >= len(pkt) {
				return "", 0, false
			}
			ptr := int(binary.BigEndian.Uint16(pkt[offset:offset+2]) & 0x3FFF)
			if !jumped {
				endOffset = offset + 2
				jumped = true
			}
			offset = ptr
			seen++
			if seen > 16 {
				return "", 0, false
			}
			continue
		}
		offset++
		if offset+length > len(pkt) {
			return "", 0, false
		}
		labels = append(labels, string(pkt[offset:offset+length]))
		offset += length
		seen++
		if seen > 64 {
			return "", 0, false
		}
	}
	return strings.Join(labels, "."), endOffset, true
}
