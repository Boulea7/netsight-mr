package discovery

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	mdnsAddr   = "224.0.0.251:5353"
	dnsTypeA   = 1
	dnsTypePTR = 12
	dnsTypeTXT = 16
	dnsTypeSRV = 33
	dnsClassIN = 1
	dnsClassQU = 0x8001 // unicast-response bit per RFC 6762 §5.4
)

// MDNSRecord represents one resolved DNS-SD service discovered over mDNS.
type MDNSRecord struct {
	InstanceName string
	ServiceType  string
	HostName     string
	IP           string
	Port         int
	TXT          map[string]string
	LatencyMS    int
}

// BrowseMDNS queries all requested DNS-SD service types via pure-Go mDNS multicast/QU
// sockets and (on macOS) enriches results from mDNSResponder's warm Bonjour cache.
func BrowseMDNS(ctx context.Context, services []string, timeout time.Duration) []MDNSRecord {
	if len(services) == 0 {
		services = DefaultMDNSServices
	}
	if timeout <= 0 {
		timeout = 2500 * time.Millisecond
	}
	subCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		mu      sync.Mutex
		records = make(map[string]*MDNSRecord) // key: lower(serviceType + "|" + instanceName)
		wg      sync.WaitGroup
	)

	merge := func(rec MDNSRecord) {
		svc := normalizeServiceType(rec.ServiceType)
		inst := strings.TrimSpace(rec.InstanceName)
		if svc == "" || inst == "" {
			return
		}
		key := strings.ToLower(svc + "|" + inst)
		mu.Lock()
		defer mu.Unlock()
		cur, ok := records[key]
		if !ok {
			cp := rec
			cp.ServiceType = svc
			cp.InstanceName = inst
			if cp.TXT == nil {
				cp.TXT = make(map[string]string)
			}
			records[key] = &cp
			return
		}
		if cur.HostName == "" && rec.HostName != "" {
			cur.HostName = rec.HostName
		}
		if cur.IP == "" && rec.IP != "" {
			cur.IP = rec.IP
		}
		if cur.Port == 0 && rec.Port > 0 {
			cur.Port = rec.Port
		}
		if cur.LatencyMS == 0 && rec.LatencyMS > 0 {
			cur.LatencyMS = rec.LatencyMS
		}
		for k, v := range rec.TXT {
			if _, exists := cur.TXT[k]; !exists {
				cur.TXT[k] = v
			}
		}
	}

	// 1. Cross-platform pure-Go bidirectional mDNS multicast + unicast-response browser
	wg.Add(1)
	go func() {
		defer wg.Done()
		for _, rec := range browseMDNSWire(subCtx, services) {
			merge(rec)
		}
	}()

	// 2. macOS mDNSResponder warm-cache enrichment via dns-sd (fast, handles sleeping devices)
	if runtime.GOOS == "darwin" {
		if _, err := exec.LookPath("dns-sd"); err == nil {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for _, rec := range browseMDNSDarwin(subCtx, services) {
					merge(rec)
				}
			}()
		}
	}

	wg.Wait()

	// Resolve missing IPs for hostnames that came back with .local targets
	out := make([]MDNSRecord, 0, len(records))
	var resolveWg sync.WaitGroup
	sem := make(chan struct{}, 8)
	for _, rec := range records {
		if rec.IP == "" && rec.HostName != "" {
			r := rec
			resolveWg.Add(1)
			go func() {
				defer resolveWg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				rCtx, rCancel := context.WithTimeout(ctx, 500*time.Millisecond)
				defer rCancel()
				if ip := resolveLocalIPv4(rCtx, r.HostName); ip != "" {
					mu.Lock()
					if r.IP == "" {
						r.IP = ip
					}
					mu.Unlock()
				}
			}()
		}
	}
	resolveWg.Wait()

	for _, rec := range records {
		out = append(out, *rec)
	}
	return out
}

func browseMDNSWire(ctx context.Context, services []string) []MDNSRecord {
	dst, err := net.ResolveUDPAddr("udp4", mdnsAddr)
	if err != nil {
		return nil
	}

	// Open an ephemeral UDP socket to send QU (unicast-response) queries cleanly alongside mDNSResponder,
	// and also listen on multicast 224.0.0.251:5353 when permitted by the host OS.
	ucConn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil
	}
	defer ucConn.Close()
	_ = ucConn.SetReadBuffer(128 * 1024)

	mcConn, _ := net.ListenMulticastUDP("udp4", nil, dst)
	if mcConn != nil {
		defer mcConn.Close()
		_ = mcConn.SetReadBuffer(128 * 1024)
	}

	var (
		mu       sync.Mutex
		ptrMap   = make(map[string]string)            // instanceFQDN -> serviceType
		srvMap   = make(map[string]srvEntry)          // instanceFQDN -> host:port
		txtMap   = make(map[string]map[string]string) // instanceFQDN -> kv
		aMap     = make(map[string]string)            // lower(hostFQDN) -> ipv4
		rttMap   = make(map[string]int)               // ipv4 -> latency ms
		sentAt   = time.Now()
		readDone sync.WaitGroup
	)

	ingest := func(pkt []byte, src *net.UDPAddr) {
		parsed := ParseMDNSResponse(pkt)
		if len(parsed.PTRs) == 0 && len(parsed.SRVs) == 0 && len(parsed.TXTs) == 0 && len(parsed.As) == 0 {
			return
		}
		rtt := int(time.Since(sentAt).Milliseconds())
		if rtt < 1 {
			rtt = 1
		}
		mu.Lock()
		defer mu.Unlock()
		srcIP := ""
		if src != nil && src.IP != nil {
			if v4 := src.IP.To4(); v4 != nil {
				srcIP = v4.String()
				if _, ok := rttMap[srcIP]; !ok {
					rttMap[srcIP] = rtt
				}
			}
		}
		for _, p := range parsed.PTRs {
			svc := extractServiceTypeFromOwner(p.Owner)
			if svc != "" && p.Target != "" {
				ptrMap[strings.TrimSuffix(p.Target, ".")] = svc
			}
		}
		for _, s := range parsed.SRVs {
			inst := strings.TrimSuffix(s.Owner, ".")
			srvMap[inst] = srvEntry{Host: strings.TrimSuffix(s.Target, "."), Port: int(s.Port), SrcIP: srcIP}
			if _, hasPTR := ptrMap[inst]; !hasPTR {
				if svc := extractServiceTypeFromInstance(inst); svc != "" {
					ptrMap[inst] = svc
				}
			}
		}
		for _, t := range parsed.TXTs {
			inst := strings.TrimSuffix(t.Owner, ".")
			if txtMap[inst] == nil {
				txtMap[inst] = make(map[string]string)
			}
			for k, v := range t.KV {
				txtMap[inst][k] = v
			}
		}
		for _, a := range parsed.As {
			hostKey := strings.ToLower(strings.TrimSuffix(a.Owner, "."))
			aMap[hostKey] = a.IP
		}
	}

	readLoop := func(c *net.UDPConn) {
		defer readDone.Done()
		buf := make([]byte, 8192)
		for {
			select {
			case <-ctx.Done():
				return
			default:
			}
			_ = c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
			n, src, rerr := c.ReadFromUDP(buf)
			if rerr != nil {
				if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
					continue
				}
				return
			}
			ingest(buf[:n], src)
		}
	}

	readDone.Add(1)
	go readLoop(ucConn)
	if mcConn != nil {
		readDone.Add(1)
		go readLoop(mcConn)
	}

	// Send batched PTR queries (QU bit for unicast reply + QM for multicast reply)
	sendQueries := func(qclass uint16) {
		for _, svc := range services {
			fqdn := normalizeServiceType(svc) + ".local."
			if pkt, err := BuildMDNSQuery(fqdn, dnsTypePTR, qclass); err == nil {
				_, _ = ucConn.WriteToUDP(pkt, dst)
			}
		}
	}
	sendQueries(dnsClassQU)
	sendQueries(dnsClassIN)

	// Re-burst once mid-window for UDP loss resilience
	select {
	case <-ctx.Done():
	case <-time.After(450 * time.Millisecond):
		sendQueries(dnsClassQU)
		<-ctx.Done()
	}

	_ = ucConn.Close()
	if mcConn != nil {
		_ = mcConn.Close()
	}
	readDone.Wait()

	mu.Lock()
	defer mu.Unlock()

	var out []MDNSRecord
	for instFQDN, svc := range ptrMap {
		instName := extractInstanceName(instFQDN, svc)
		rec := MDNSRecord{
			InstanceName: instName,
			ServiceType:  svc,
			TXT:          make(map[string]string),
		}
		if kv, ok := txtMap[instFQDN]; ok {
			for k, v := range kv {
				rec.TXT[k] = v
			}
		}
		if srv, ok := srvMap[instFQDN]; ok {
			rec.HostName = srv.Host
			rec.Port = srv.Port
			if ip, ok := aMap[strings.ToLower(srv.Host)]; ok {
				rec.IP = ip
			} else if srv.SrcIP != "" {
				rec.IP = srv.SrcIP
			}
		}
		if rec.IP != "" {
			if rtt, ok := rttMap[rec.IP]; ok {
				rec.LatencyMS = rtt
			}
		}
		out = append(out, rec)
	}
	return out
}

type srvEntry struct {
	Host  string
	Port  int
	SrcIP string
}

// browseMDNSDarwin uses macOS's native dns-sd CLI to read mDNSResponder's live Bonjour table
// and resolve service SRV + TXT records in parallel with tight context deadlines.
func browseMDNSDarwin(ctx context.Context, services []string) []MDNSRecord {
	browseBudget := 900 * time.Millisecond
	if dl, ok := ctx.Deadline(); ok {
		rem := time.Until(dl)
		if rem > 0 && rem/2 < browseBudget {
			browseBudget = rem / 2
		}
	}
	if browseBudget < 350*time.Millisecond {
		browseBudget = 350 * time.Millisecond
	}

	type foundInst struct {
		service  string
		instance string
	}
	var (
		mu      sync.Mutex
		found   = make(map[string]foundInst)
		wg      sync.WaitGroup
		sem     = make(chan struct{}, 6)
	)

	for _, svc := range services {
		svcNorm := normalizeServiceType(svc)
		wg.Add(1)
		go func(s string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			bCtx, cancel := context.WithTimeout(ctx, browseBudget)
			defer cancel()
			cmd := exec.CommandContext(bCtx, "dns-sd", "-B", s, "local.")
			var out bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &out
			_ = cmd.Run()

			sc := bufio.NewScanner(&out)
			for sc.Scan() {
				inst, ok := ParseDNSSDBrowseLine(sc.Text())
				if !ok {
					continue
				}
				key := strings.ToLower(s + "|" + inst)
				mu.Lock()
				found[key] = foundInst{service: s, instance: inst}
				mu.Unlock()
			}
		}(svcNorm)
	}
	wg.Wait()

	if len(found) == 0 {
		return nil
	}

	// Resolve SRV + TXT for discovered instances (bounded concurrency & budget)
	resolveBudget := 900 * time.Millisecond
	if dl, ok := ctx.Deadline(); ok {
		rem := time.Until(dl) - 150*time.Millisecond
		if rem > 0 && rem < resolveBudget {
			resolveBudget = rem
		}
	}
	if resolveBudget < 250*time.Millisecond {
		resolveBudget = 250 * time.Millisecond
	}

	var (
		resMu sync.Mutex
		out   []MDNSRecord
		resWg sync.WaitGroup
		rSem  = make(chan struct{}, 8)
	)
	for _, item := range found {
		it := item
		resWg.Add(1)
		go func() {
			defer resWg.Done()
			rSem <- struct{}{}
			defer func() { <-rSem }()
			start := time.Now()
			rec := MDNSRecord{
				InstanceName: it.instance,
				ServiceType:  it.service,
				TXT:          make(map[string]string),
			}
			lCtx, cancel := context.WithTimeout(ctx, resolveBudget)
			defer cancel()
			cmd := exec.CommandContext(lCtx, "dns-sd", "-L", it.instance, it.service, "local.")
			var buf bytes.Buffer
			cmd.Stdout = &buf
			cmd.Stderr = &buf
			_ = cmd.Run()

			host, port, txt := ParseDNSSDLookupOutput(buf.String())
			rec.HostName = host
			rec.Port = port
			if len(txt) > 0 {
				rec.TXT = txt
			}
			if host != "" {
				gCtx, gCancel := context.WithTimeout(ctx, 400*time.Millisecond)
				rec.IP = resolveLocalIPv4(gCtx, host)
				gCancel()
			}
			rec.LatencyMS = int(time.Since(start).Milliseconds())
			resMu.Lock()
			out = append(out, rec)
			resMu.Unlock()
		}()
	}
	resWg.Wait()
	return out
}

// ParseDNSSDBrowseLine parses one `dns-sd -B` output line returning the instance name when an Add row matches.
func ParseDNSSDBrowseLine(line string) (string, bool) {
	fields := strings.Fields(line)
	if len(fields) < 7 {
		return "", false
	}
	if fields[1] != "Add" {
		return "", false
	}
	// Format: Timestamp A/R Flags if Domain ServiceType InstanceName...
	// Preserve spaces inside instance names by locating the service type token.
	svcTok := fields[5]
	idx := strings.Index(line, svcTok)
	if idx < 0 {
		return "", false
	}
	inst := strings.TrimSpace(line[idx+len(svcTok):])
	if inst == "" {
		return "", false
	}
	return inst, true
}

// ParseDNSSDLookupOutput parses `dns-sd -L` output for target host, port, and TXT key=value pairs.
func ParseDNSSDLookupOutput(output string) (host string, port int, txt map[string]string) {
	txt = make(map[string]string)
	lines := strings.Split(output, "\n")
	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if idx := strings.Index(line, "can be reached at "); idx >= 0 {
			rest := line[idx+len("can be reached at "):]
			if sp := strings.IndexByte(rest, ' '); sp >= 0 {
				rest = rest[:sp]
			}
			h, pStr, err := net.SplitHostPort(rest)
			if err == nil {
				host = strings.TrimSuffix(h, ".")
				if p, perr := strconv.Atoi(pStr); perr == nil {
					port = p
				}
			}
			continue
		}
		if host != "" && strings.Contains(line, "=") && !strings.HasPrefix(line, "DATE:") && !strings.HasPrefix(line, "Lookup ") {
			for _, tok := range splitDNSSDTXT(line) {
				if eq := strings.IndexByte(tok, '='); eq > 0 {
					k := strings.TrimSpace(tok[:eq])
					v := strings.TrimSpace(tok[eq+1:])
					if k != "" {
						txt[k] = v
					}
				}
			}
		}
	}
	return host, port, txt
}

func splitDNSSDTXT(line string) []string {
	var parts []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' {
			escaped = true
			continue
		}
		if c == ' ' || c == '\t' {
			if cur.Len() > 0 {
				parts = append(parts, cur.String())
				cur.Reset()
			}
			continue
		}
		cur.WriteByte(c)
	}
	if cur.Len() > 0 {
		parts = append(parts, cur.String())
	}
	return parts
}

func resolveLocalIPv4(ctx context.Context, host string) string {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if host == "" {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4.String()
		}
		return ""
	}
	// In CGO_ENABLED=0 static builds on macOS, net.DefaultResolver skips mDNSResponder for .local hosts.
	// Query mDNSResponder directly via `dns-sd -G v4` first for .local names, then fall back to Go resolver.
	if runtime.GOOS == "darwin" && strings.HasSuffix(strings.ToLower(host), ".local") {
		if ip := resolveLocalIPv4Darwin(ctx, host); ip != "" {
			return ip
		}
	}
	addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err == nil {
		for _, a := range addrs {
			if v4 := a.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
				return v4.String()
			}
		}
	}
	return ""
}

func resolveLocalIPv4Darwin(ctx context.Context, host string) string {
	gCtx, cancel := context.WithTimeout(ctx, 400*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(gCtx, "dns-sd", "-G", "v4", host)
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	_ = cmd.Run()
	return ParseDNSSDGetAddrOutput(buf.String())
}

// ParseDNSSDGetAddrOutput extracts the first valid non-loopback IPv4 address from `dns-sd -G v4` output.
func ParseDNSSDGetAddrOutput(output string) string {
	sc := bufio.NewScanner(strings.NewReader(output))
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 6 || fields[1] != "Add" {
			continue
		}
		for _, tok := range fields[4:] {
			if ip := net.ParseIP(tok); ip != nil {
				if v4 := ip.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
					return v4.String()
				}
			}
		}
	}
	return ""
}

// BuildMDNSQuery builds an RFC 6762 DNS query packet for name/qtype/qclass.
func BuildMDNSQuery(name string, qtype, qclass uint16) ([]byte, error) {
	encoded, err := encodeDNSName(name)
	if err != nil {
		return nil, err
	}
	var pkt bytes.Buffer
	hdr := make([]byte, 12)
	binary.BigEndian.PutUint16(hdr[4:6], 1) // QDCOUNT=1
	pkt.Write(hdr)
	pkt.Write(encoded)
	tail := make([]byte, 4)
	binary.BigEndian.PutUint16(tail[0:2], qtype)
	binary.BigEndian.PutUint16(tail[2:4], qclass)
	pkt.Write(tail)
	return pkt.Bytes(), nil
}

// ParsedMDNSPacket holds decoded PTR, SRV, TXT, and A resource records from an mDNS response.
type ParsedMDNSPacket struct {
	PTRs []PTRRecord
	SRVs []SRVRecord
	TXTs []TXTRecord
	As   []ARecord
}

type PTRRecord struct {
	Owner  string
	Target string
}

type SRVRecord struct {
	Owner  string
	Target string
	Port   uint16
}

type TXTRecord struct {
	Owner string
	KV    map[string]string
}

type ARecord struct {
	Owner string
	IP    string
}

// ParseMDNSResponse decodes resource records from Answer and Additional sections of an mDNS packet.
func ParseMDNSResponse(pkt []byte) ParsedMDNSPacket {
	var out ParsedMDNSPacket
	if len(pkt) < 12 {
		return out
	}
	flags := binary.BigEndian.Uint16(pkt[2:4])
	if flags&0x8000 == 0 {
		// Query, not a response.
		return out
	}
	qdCount := int(binary.BigEndian.Uint16(pkt[4:6]))
	anCount := int(binary.BigEndian.Uint16(pkt[6:8]))
	nsCount := int(binary.BigEndian.Uint16(pkt[8:10]))
	arCount := int(binary.BigEndian.Uint16(pkt[10:12]))

	offset := 12
	for i := 0; i < qdCount; i++ {
		_, next, ok := decodeDNSName(pkt, offset)
		if !ok || next+4 > len(pkt) {
			return out
		}
		offset = next + 4
	}

	totalRR := anCount + nsCount + arCount
	for i := 0; i < totalRR; i++ {
		owner, next, ok := decodeDNSName(pkt, offset)
		if !ok || next+10 > len(pkt) {
			return out
		}
		rtype := binary.BigEndian.Uint16(pkt[next : next+2])
		rdlen := int(binary.BigEndian.Uint16(pkt[next+8 : next+10]))
		rdataStart := next + 10
		if rdataStart+rdlen > len(pkt) {
			return out
		}
		rdata := pkt[rdataStart : rdataStart+rdlen]
		offset = rdataStart + rdlen

		switch rtype {
		case dnsTypePTR:
			if target, _, ok := decodeDNSName(pkt, rdataStart); ok {
				out.PTRs = append(out.PTRs, PTRRecord{Owner: owner, Target: target})
			}
		case dnsTypeSRV:
			if rdlen >= 6 {
				port := binary.BigEndian.Uint16(rdata[4:6])
				if target, _, ok := decodeDNSName(pkt, rdataStart+6); ok {
					out.SRVs = append(out.SRVs, SRVRecord{Owner: owner, Target: target, Port: port})
				}
			}
		case dnsTypeTXT:
			kv := decodeTXTRData(rdata)
			if len(kv) > 0 {
				out.TXTs = append(out.TXTs, TXTRecord{Owner: owner, KV: kv})
			}
		case dnsTypeA:
			if rdlen == 4 {
				ip := net.IPv4(rdata[0], rdata[1], rdata[2], rdata[3]).String()
				out.As = append(out.As, ARecord{Owner: owner, IP: ip})
			}
		}
	}
	return out
}

func decodeTXTRData(rdata []byte) map[string]string {
	kv := make(map[string]string)
	pos := 0
	for pos < len(rdata) {
		l := int(rdata[pos])
		pos++
		if l == 0 || pos+l > len(rdata) {
			break
		}
		s := string(rdata[pos : pos+l])
		pos += l
		if eq := strings.IndexByte(s, '='); eq > 0 {
			kv[s[:eq]] = s[eq+1:]
		}
	}
	return kv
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
			return nil, fmt.Errorf("invalid dns label %q", label)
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

func normalizeServiceType(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, ".")
	s = strings.TrimSuffix(s, ".local")
	return s
}

func extractServiceTypeFromOwner(owner string) string {
	o := normalizeServiceType(owner)
	if strings.HasPrefix(o, "_") {
		return o
	}
	return ""
}

func extractServiceTypeFromInstance(instFQDN string) string {
	idx := strings.Index(instFQDN, "._")
	if idx < 0 {
		return ""
	}
	return normalizeServiceType(instFQDN[idx+1:])
}

func extractInstanceName(instFQDN, serviceType string) string {
	trimmed := strings.TrimSuffix(instFQDN, ".")
	suffix := "." + normalizeServiceType(serviceType) + ".local"
	if strings.HasSuffix(strings.ToLower(trimmed), strings.ToLower(suffix)) {
		return trimmed[:len(trimmed)-len(suffix)]
	}
	if idx := strings.Index(trimmed, "._"); idx > 0 {
		return trimmed[:idx]
	}
	return trimmed
}
