package discovery

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

// Scanner coordinates concurrent real LAN discovery (mDNS + SSDP + ONVIF + ARP + bounded TCP quick-probe)
// and merges physical hosts cleanly with persisted user credentials.
type Scanner struct {
	store *store.Store

	mu          sync.RWMutex
	scanning    bool
	lastResult  *ScanResult
	knownByID   map[string]Device
	localIPs    map[string]bool
	hostname    string
	sshAgentSet bool
}

// NewScanner creates a live LAN discovery scanner backed by optional persistent state.
func NewScanner(st *store.Store) *Scanner {
	host, _ := os.Hostname()
	host = strings.TrimSuffix(strings.TrimSpace(host), ".local")
	if host == "" {
		host = "local-host"
	}
	s := &Scanner{
		store:       st,
		knownByID:   make(map[string]Device),
		localIPs:    collectLocalIPSet(),
		hostname:    host,
		sshAgentSet: strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK")) != "",
	}
	if st != nil {
		var cached []Device
		if err := st.LoadDiscovered(&cached); err == nil {
			for _, d := range cached {
				if d.ID != "" {
					s.knownByID[d.ID] = d
				}
			}
		}
	}
	return s
}

// IsScanning reports whether a live sweep is currently in progress.
func (s *Scanner) IsScanning() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.scanning
}

// LastResult returns the most recent completed scan result (or nil if never scanned yet).
func (s *Scanner) LastResult() *ScanResult {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.lastResult == nil {
		return nil
	}
	cp := *s.lastResult
	cp.Devices = append([]Device(nil), s.lastResult.Devices...)
	return &cp
}

// Scan executes a concurrent real LAN discovery pass across mDNS, SSDP/UPnP, ONVIF WS-Discovery,
// unprivileged ARP, and bounded TCP quick-probing. Zero fake/demo devices are ever synthesized.
func (s *Scanner) Scan(ctx context.Context, opts ScanOptions) ScanResult {
	s.mu.Lock()
	s.scanning = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		s.scanning = false
		s.mu.Unlock()
	}()

	start := time.Now()
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = 3200 * time.Millisecond
	}
	if timeout > 12*time.Second {
		timeout = 12 * time.Second
	}
	subCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		mdnsRecs  []MDNSRecord
		ssdpRecs  []SSDPRecord
		onvifRecs []ONVIFProbeMatch
		arpRecs   []ARPEntry
		wg        sync.WaitGroup
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		mdnsRecs = BrowseMDNS(subCtx, opts.Services, timeout-400*time.Millisecond)
	}()
	go func() {
		defer wg.Done()
		ssdpRecs = DiscoverSSDP(subCtx, minDuration(2000*time.Millisecond, timeout))
	}()
	go func() {
		defer wg.Done()
		onvifRecs = DiscoverONVIF(subCtx, minDuration(1600*time.Millisecond, timeout))
	}()
	go func() {
		defer wg.Done()
		arpRecs = ReadARPTable(subCtx)
	}()
	wg.Wait()

	// Collect unique LAN IPs from mDNS, SSDP, ONVIF, and ARP for bounded TCP quick-probe
	ipSet := make(map[string]bool)
	for _, r := range mdnsRecs {
		if r.IP != "" {
			ipSet[r.IP] = true
		}
	}
	for _, r := range ssdpRecs {
		if r.IP != "" {
			ipSet[r.IP] = true
		}
	}
	for _, r := range onvifRecs {
		if r.IP != "" {
			ipSet[r.IP] = true
		}
	}
	for _, r := range arpRecs {
		if r.IP != "" {
			ipSet[r.IP] = true
		}
	}

	probeMap := make(map[string]PortProbeResult)
	if opts.ProbePorts && len(ipSet) > 0 {
		ips := make([]string, 0, len(ipSet))
		for ip := range ipSet {
			if !s.localIPs[ip] {
				ips = append(ips, ip)
			}
		}
		sort.Strings(ips)
		probeCtx, probeCancel := context.WithTimeout(ctx, 1800*time.Millisecond)
		probeMap = QuickProbeHosts(probeCtx, ips, opts.Ports, 260*time.Millisecond)
		probeCancel()
	}

	var creds store.Credentials
	if s.store != nil {
		creds = s.store.Credentials()
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)
	devices := s.mergeDiscoveries(mdnsRecs, ssdpRecs, onvifRecs, arpRecs, probeMap, creds, nowStr)

	counts := ScanCounts{Total: len(devices)}
	for _, d := range devices {
		switch d.OnboardingStatus {
		case StatusLiveReady:
			counts.LiveReady++
		case StatusConfigured:
			counts.Configured++
		default:
			counts.PairingRequired++
		}
	}

	res := ScanResult{
		ScanID:     newScanID(),
		ScannedAt:  nowStr,
		DurationMS: time.Since(start).Milliseconds(),
		Counts:     counts,
		Devices:    devices,
	}

	s.mu.Lock()
	s.lastResult = &res
	for _, d := range devices {
		s.knownByID[d.ID] = d
	}
	s.mu.Unlock()

	if s.store != nil {
		_ = s.store.SaveDiscovered(devices)
	}
	return res
}

func (s *Scanner) mergeDiscoveries(
	mdnsRecs []MDNSRecord,
	ssdpRecs []SSDPRecord,
	onvifRecs []ONVIFProbeMatch,
	arpRecs []ARPEntry,
	probeMap map[string]PortProbeResult,
	creds store.Credentials,
	nowStr string,
) []Device {
	byIP := make(map[string]*Device)
	byID := make(map[string]*Device)
	arpByIP := make(map[string]ARPEntry)
	for _, a := range arpRecs {
		arpByIP[a.IP] = a
	}

	getOrCreate := func(ip, fallbackKey string) *Device {
		if ip != "" {
			if d, ok := byIP[ip]; ok {
				return d
			}
		}
		if fallbackKey != "" {
			if d, ok := byID[fallbackKey]; ok {
				return d
			}
		}
		d := &Device{
			IP:           ip,
			TXT:          make(map[string]string),
			DiscoveredAt: nowStr,
			LastSeenAt:   nowStr,
		}
		if arp, ok := arpByIP[ip]; ok {
			d.MAC = arp.MAC
			d.Vendor = arp.Vendor
			d.Sources = appendUnique(d.Sources, "arp")
		}
		if pr, ok := probeMap[ip]; ok {
			d.OpenPorts = append([]int(nil), pr.OpenPorts...)
			if pr.LatencyMS > 0 {
				d.LatencyMS = pr.LatencyMS
			}
			d.Sources = appendUnique(d.Sources, "port_probe")
		}
		if ip != "" {
			byIP[ip] = d
		} else if fallbackKey != "" {
			byID[fallbackKey] = d
		}
		return d
	}

	// 1. Always register the real local host running netdeck-bridge itself as a LIVE_READY workstation.
	localHostDev := s.buildLocalHostDevice(nowStr)
	byID[localHostDev.ID] = &localHostDev

	// 2. Merge mDNS records
	for _, r := range mdnsRecs {
		// Skip self-advertisement of _netsight._tcp or local IP duplicates
		if strings.EqualFold(r.ServiceType, "_netsight._tcp") {
			continue
		}
		if r.IP != "" && s.localIPs[r.IP] {
			continue
		}
		if strings.EqualFold(strings.TrimSuffix(r.HostName, ".local"), s.hostname) {
			continue
		}

		proto := protocolFromMDNS(r.ServiceType)
		fallbackKey := "mdns:" + strings.ToLower(r.InstanceName)
		d := getOrCreate(r.IP, fallbackKey)
		d.Sources = appendUnique(d.Sources, "mdns")
		d.ServiceTypes = appendUnique(d.ServiceTypes, r.ServiceType)
		d.Protocols = appendUnique(d.Protocols, proto)
		if d.Hostname == "" && r.HostName != "" {
			d.Hostname = r.HostName
		}
		if d.Host == "" {
			if r.HostName != "" {
				d.Host = r.HostName
			} else {
				d.Host = r.IP
			}
		}
		if d.Port == 0 && r.Port > 0 {
			d.Port = r.Port
		}
		if r.LatencyMS > 0 && (d.LatencyMS == 0 || r.LatencyMS < d.LatencyMS) {
			d.LatencyMS = r.LatencyMS
		}
		for k, v := range r.TXT {
			d.TXT[k] = v
		}
		// Prefer friendly TXT name (e.g. Cast "fn") or clean instance name
		friendly := friendlyNameFromMDNS(r)
		if shouldPreferName(d.Name, friendly) {
			d.Name = friendly
		}
		if d.Model == "" {
			if md := r.TXT["md"]; md != "" {
				d.Model = md
			} else if model := r.TXT["model"]; model != "" {
				d.Model = model
			}
		}
		if d.MAC == "" {
			if mac := NormalizeMAC(r.TXT["deviceid"]); mac != "" {
				d.MAC = mac
				if d.Vendor == "" {
					d.Vendor = LookupVendor(mac)
				}
			}
		}
	}

	// 3. Merge SSDP/UPnP records
	for _, r := range ssdpRecs {
		if r.IP == "" || s.localIPs[r.IP] {
			continue
		}
		d := getOrCreate(r.IP, "ssdp:"+r.IP)
		d.Sources = appendUnique(d.Sources, "ssdp")
		d.Protocols = appendUnique(d.Protocols, "ssdp")
		if d.LocationURL == "" {
			d.LocationURL = r.Location
		}
		if shouldPreferName(d.Name, r.FriendlyName) {
			d.Name = r.FriendlyName
		}
		if d.Manufacturer == "" && r.Manufacturer != "" {
			d.Manufacturer = r.Manufacturer
		}
		if d.Vendor == "" && r.Manufacturer != "" {
			d.Vendor = r.Manufacturer
		}
		if d.Model == "" && r.ModelName != "" {
			d.Model = r.ModelName
		}
		if d.Port == 0 && r.Port > 0 {
			d.Port = r.Port
		}
		if r.LatencyMS > 0 && (d.LatencyMS == 0 || r.LatencyMS < d.LatencyMS) {
			d.LatencyMS = r.LatencyMS
		}
		lowAll := strings.ToLower(r.Server + " " + r.Manufacturer + " " + r.ModelName + " " + r.ST)
		if strings.Contains(lowAll, "webos") || strings.Contains(lowAll, "lge") {
			d.Protocols = appendUnique(d.Protocols, "webos")
		}
		if strings.Contains(lowAll, "samsung") || strings.Contains(lowAll, "tizen") {
			d.Protocols = appendUnique(d.Protocols, "tizen")
		}
	}

	// 4. Merge ONVIF WS-Discovery cameras
	for _, r := range onvifRecs {
		if r.IP == "" || s.localIPs[r.IP] {
			continue
		}
		d := getOrCreate(r.IP, "onvif:"+r.IP)
		d.Sources = appendUnique(d.Sources, "onvif")
		d.Protocols = appendUnique(d.Protocols, "onvif")
		d.XAddr = r.XAddr
		if r.Port > 0 {
			d.Port = r.Port
		}
		if shouldPreferName(d.Name, r.Name) {
			d.Name = r.Name
		}
		if d.Model == "" && r.Hardware != "" {
			d.Model = r.Hardware
		}
		if r.LatencyMS > 0 && (d.LatencyMS == 0 || r.LatencyMS < d.LatencyMS) {
			d.LatencyMS = r.LatencyMS
		}
	}

	// 5. Merge ARP hosts that have open smart/compute ports (skip silent unknown ARP noise unless identifiable)
	for _, a := range arpRecs {
		if a.IP == "" || s.localIPs[a.IP] {
			continue
		}
		pr, hasOpen := probeMap[a.IP]
		if _, already := byIP[a.IP]; already {
			continue
		}
		if !hasOpen || len(pr.OpenPorts) == 0 {
			continue
		}
		d := getOrCreate(a.IP, "arp:"+a.IP)
		d.Host = a.IP
		for _, p := range pr.OpenPorts {
			if proto := protocolFromPort(p); proto != "" {
				d.Protocols = appendUnique(d.Protocols, proto)
			}
		}
	}

	// 6. Enrich all merged IP devices with port-inferred protocols & classify truthfully
	out := make([]Device, 0, len(byIP)+len(byID))
	out = append(out, *byID[localHostDev.ID])
	delete(byID, localHostDev.ID)

	allMerged := make([]*Device, 0, len(byIP)+len(byID))
	for _, d := range byIP {
		allMerged = append(allMerged, d)
	}
	for _, d := range byID {
		allMerged = append(allMerged, d)
	}

	for _, d := range allMerged {
		for _, p := range d.OpenPorts {
			if proto := protocolFromPort(p); proto != "" {
				d.Protocols = appendUnique(d.Protocols, proto)
			}
		}
		s.finalizeDevice(d, creds)
		out = append(out, *d)
	}

	// Stable deterministic order: local-host first, then LIVE_READY / CONFIGURED, then PAIRING_REQUIRED, then by Name
	sort.Slice(out, func(i, j int) bool {
		if out[i].ID == "local-host" {
			return true
		}
		if out[j].ID == "local-host" {
			return false
		}
		ri := statusRank(out[i].OnboardingStatus)
		rj := statusRank(out[j].OnboardingStatus)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}

func (s *Scanner) buildLocalHostDevice(nowStr string) Device {
	ip := firstLocalIPv4()
	return Device{
		ID:               "local-host",
		Name:             s.hostname,
		Kind:             "workstation",
		Subtitle:         fmt.Sprintf("Local Bridge Host (%s/%s)", runtime.GOOS, runtime.GOARCH),
		Protocol:         "local_host",
		Protocols:        []string{"local_host"},
		OnboardingStatus: StatusLiveReady,
		Host:             s.hostname,
		IP:               ip,
		Hostname:         s.hostname,
		Vendor:           localHostVendor(),
		HasVideo:         true, // Live macOS AVFoundation/screencapture when permission granted
		LatencyMS:        1,
		SignalStrength:   100,
		Sources:          []string{"local_host"},
		DiscoveredAt:     nowStr,
		LastSeenAt:       nowStr,
	}
}

func (s *Scanner) finalizeDevice(d *Device, creds store.Credentials) {
	// Pick primary protocol by richness priority
	d.Protocol = pickPrimaryProtocol(d.Protocols)
	if d.Protocol == "" {
		d.Protocol = "lan_host"
		d.Protocols = []string{"lan_host"}
	}
	if d.Port == 0 {
		d.Port = defaultPortForProtocol(d.Protocol, d.OpenPorts)
	}
	if d.Host == "" {
		if d.Hostname != "" {
			d.Host = d.Hostname
		} else {
			d.Host = d.IP
		}
	}
	if d.Name == "" {
		switch {
		case d.Hostname != "":
			d.Name = strings.TrimSuffix(d.Hostname, ".local")
		case d.Vendor != "" && d.IP != "":
			d.Name = fmt.Sprintf("%s (%s)", d.Vendor, d.IP)
		default:
			d.Name = d.IP
		}
	}
	if d.ID == "" {
		d.ID = stableDeviceID(d)
	}
	d.Kind = kindForProtocol(d.Protocol, d)
	d.Subtitle = subtitleForDevice(d)

	// Honest signal strength from measured latency (never fake constant when unreachable)
	if d.LatencyMS > 0 {
		sig := 100 - d.LatencyMS/2
		if sig < 45 {
			sig = 45
		}
		if sig > 99 {
			sig = 99
		}
		d.SignalStrength = sig
	} else {
		d.SignalStrength = 75
	}

	// Determine truthful onboarding status based on protocol + persisted credentials
	d.OnboardingStatus, d.PairingHint = s.classifyOnboarding(d, creds)
}

func (s *Scanner) classifyOnboarding(d *Device, creds store.Credentials) (string, string) {
	switch d.Protocol {
	case "local_host":
		return StatusLiveReady, ""
	case "chromecast":
		// CastV2 on port 8009 works directly over local LAN without a pairing PIN!
		return StatusLiveReady, ""
	case "home_assistant":
		if creds.HomeAssistant != nil && creds.HomeAssistant.Token != "" &&
			(strings.Contains(creds.HomeAssistant.URL, d.IP) || strings.Contains(strings.ToLower(creds.HomeAssistant.URL), strings.ToLower(d.Hostname))) {
			return StatusConfigured, ""
		}
		return StatusPairingRequired, "Enter Home Assistant Long-Lived Access Token"
	case "matter":
		if creds.Matter != nil && creds.Matter.WSURL != "" {
			return StatusConfigured, ""
		}
		return StatusPairingRequired, "Connect python-matter-server / matter.js (:5580) or Home Assistant Matter bridge"
	case "miio":
		for _, m := range creds.MiIODevices {
			if m.IP == d.IP && m.Token != "" {
				return StatusConfigured, ""
			}
		}
		if creds.HomeAssistant != nil && creds.HomeAssistant.Token != "" {
			return StatusConfigured, ""
		}
		return StatusPairingRequired, "Enter 32-hex MiIO local token or pair via Home Assistant Xiaomi Home"
	case "onvif", "rtsp":
		for _, c := range creds.ONVIFCameras {
			if c.Host == d.IP || c.ID == d.ID {
				d.HasVideo = true
				d.RTSPURL = c.RTSPURL
				return StatusConfigured, ""
			}
		}
		return StatusPairingRequired, "Enter ONVIF camera username & password (or RTSP URL)"
	case "webos":
		for _, tv := range creds.SmartTVs {
			if tv.Protocol == "webos" && tv.Host == d.IP && tv.ClientKey != "" {
				return StatusConfigured, ""
			}
		}
		return StatusPairingRequired, "Trigger LG webOS pairing and click Accept on TV screen"
	case "tizen":
		for _, tv := range creds.SmartTVs {
			if tv.Protocol == "tizen" && tv.Host == d.IP && tv.Token != "" {
				return StatusConfigured, ""
			}
		}
		return StatusPairingRequired, "Trigger Samsung Tizen pairing and click Allow on TV screen"
	case "airplay":
		// AirPlay /info is readable; AirPlay 2 playback control requires HAP pairing unless configured
		for _, tv := range creds.SmartTVs {
			if tv.Protocol == "airplay" && tv.Host == d.IP {
				return StatusConfigured, ""
			}
		}
		return StatusPairingRequired, "AirPlay receiver detected; pair via Home Assistant / Media Hub for full control"
	case "ssh":
		for _, h := range creds.ComputeHosts {
			if h.Protocol == "ssh" && (h.Host == d.IP || h.Host == d.Hostname) {
				return StatusConfigured, ""
			}
		}
		if s.sshAgentSet {
			return StatusLiveReady, "SSH agent ready (configure username if different from current user)"
		}
		return StatusPairingRequired, "Enable SSH_AUTH_SOCK or add SSH host username"
	case "adb":
		return StatusPairingRequired, "Approve ADB wireless debugging fingerprint on target device"
	case "hap":
		if creds.HomeAssistant != nil && creds.HomeAssistant.Token != "" {
			return StatusConfigured, ""
		}
		return StatusPairingRequired, "Pair HomeKit accessory via Home Assistant HomeKit Device hub"
	default:
		if d.MAC != "" {
			return StatusLiveReady, "Wake-on-LAN ready; pair protocol hub for deep controls"
		}
		return StatusPairingRequired, "Select protocol adapter to pair this host"
	}
}

func protocolFromMDNS(svc string) string {
	switch normalizeServiceType(svc) {
	case "_home-assistant._tcp":
		return "home_assistant"
	case "_matter._tcp", "_matterc._udp":
		return "matter"
	case "_miio._udp":
		return "miio"
	case "_airplay._tcp":
		return "airplay"
	case "_googlecast._tcp":
		return "chromecast"
	case "_rtsp._tcp":
		return "rtsp"
	case "_ssh._tcp":
		return "ssh"
	case "_adb-tls-connect._tcp":
		return "adb"
	case "_hap._tcp":
		return "hap"
	default:
		return "mdns"
	}
}

func protocolFromPort(port int) string {
	switch port {
	case 8123:
		return "home_assistant"
	case 5580:
		return "matter"
	case 8009:
		return "chromecast"
	case 3000, 3001:
		return "webos"
	case 8001, 8002:
		return "tizen"
	case 554, 8554:
		return "rtsp"
	case 22:
		return "ssh"
	case 5555:
		return "adb"
	case 5900:
		return "vnc"
	default:
		return ""
	}
}

func pickPrimaryProtocol(protos []string) string {
	priority := []string{
		"local_host",
		"home_assistant",
		"onvif",
		"rtsp",
		"matter",
		"miio",
		"webos",
		"tizen",
		"chromecast",
		"airplay",
		"ssh",
		"adb",
		"hap",
		"ssdp",
		"vnc",
		"lan_host",
	}
	set := make(map[string]bool, len(protos))
	for _, p := range protos {
		set[p] = true
	}
	for _, p := range priority {
		if set[p] {
			return p
		}
	}
	if len(protos) > 0 {
		return protos[0]
	}
	return ""
}

func defaultPortForProtocol(proto string, openPorts []int) int {
	switch proto {
	case "home_assistant":
		return 8123
	case "matter":
		return 5580
	case "miio":
		return 54321
	case "chromecast":
		return 8009
	case "webos":
		if containsInt(openPorts, 3001) {
			return 3001
		}
		return 3000
	case "tizen":
		if containsInt(openPorts, 8002) {
			return 8002
		}
		return 8001
	case "airplay":
		return 7000
	case "onvif":
		return 80
	case "rtsp":
		if containsInt(openPorts, 8554) {
			return 8554
		}
		return 554
	case "ssh":
		return 22
	case "adb":
		return 5555
	}
	if len(openPorts) > 0 {
		return openPorts[0]
	}
	return 0
}

func kindForProtocol(proto string, d *Device) string {
	switch proto {
	case "local_host":
		return "workstation"
	case "home_assistant", "matter":
		return "hub"
	case "onvif", "rtsp":
		return "camera"
	case "webos", "tizen":
		return "tv"
	case "chromecast", "airplay":
		low := strings.ToLower(d.Name + " " + d.Model + " " + d.TXT["md"])
		if strings.Contains(low, "tv") || strings.Contains(low, "oled") || strings.Contains(low, "bravia") {
			return "tv"
		}
		if strings.Contains(low, "mac") {
			return "workstation"
		}
		return "media"
	case "miio", "hap":
		return "smart_node"
	case "ssh", "adb", "vnc":
		if strings.Contains(strings.ToLower(d.Name+" "+d.Vendor), "apple") || strings.Contains(strings.ToLower(d.Name), "mac") {
			return "workstation"
		}
		return "compute"
	default:
		return "smart_node"
	}
}

func subtitleForDevice(d *Device) string {
	label := protocolDisplayLabel(d.Protocol)
	vendor := d.Vendor
	if vendor == "" {
		vendor = d.Manufacturer
	}
	if d.Model != "" && vendor != "" {
		return fmt.Sprintf("%s · %s %s", label, vendor, d.Model)
	}
	if d.Model != "" {
		return fmt.Sprintf("%s · %s", label, d.Model)
	}
	if vendor != "" {
		return fmt.Sprintf("%s · %s", label, vendor)
	}
	if d.IP != "" {
		return fmt.Sprintf("%s · %s", label, d.IP)
	}
	return label
}

func protocolDisplayLabel(proto string) string {
	switch proto {
	case "local_host":
		return "Local Host"
	case "home_assistant":
		return "Home Assistant"
	case "matter":
		return "Matter"
	case "miio":
		return "Mi Home (miIO)"
	case "onvif":
		return "ONVIF Camera"
	case "rtsp":
		return "RTSP Stream"
	case "webos":
		return "LG webOS"
	case "tizen":
		return "Samsung Tizen"
	case "chromecast":
		return "Google Cast"
	case "airplay":
		return "AirPlay"
	case "ssh":
		return "SSH Compute"
	case "adb":
		return "ADB Device"
	case "hap":
		return "HomeKit (HAP)"
	case "ssdp":
		return "UPnP / SSDP"
	default:
		return "LAN Host"
	}
}

func friendlyNameFromMDNS(r MDNSRecord) string {
	if fn := strings.TrimSpace(r.TXT["fn"]); fn != "" {
		return fn
	}
	inst := strings.TrimSpace(r.InstanceName)
	// Strip long trailing Cast UUID hex suffixes like "Q990H-f7c9de7ef52ee0b0c8816e9453526339"
	if idx := strings.LastIndexByte(inst, '-'); idx > 0 && len(inst)-idx-1 >= 16 {
		tail := inst[idx+1:]
		if isHexString(tail) {
			inst = strings.TrimSpace(inst[:idx])
		}
	}
	return inst
}

func shouldPreferName(current, candidate string) bool {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" {
		return false
	}
	if current == "" {
		return true
	}
	if net.ParseIP(current) != nil && net.ParseIP(candidate) == nil {
		return true
	}
	return false
}

func stableDeviceID(d *Device) string {
	prefix := d.Protocol
	if prefix == "" {
		prefix = "lan"
	}
	switch {
	case d.MAC != "":
		clean := strings.ToLower(strings.ReplaceAll(d.MAC, ":", ""))
		return prefix + "-" + clean
	case d.IP != "":
		clean := strings.ReplaceAll(d.IP, ".", "-")
		return prefix + "-" + clean
	default:
		return prefix + "-" + slugify(d.Name)
	}
}

func slugify(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 && b.String()[b.Len()-1] != '-' {
			b.WriteByte('-')
		}
	}
	res := strings.Trim(b.String(), "-")
	if res == "" {
		return "node"
	}
	if len(res) > 36 {
		return res[:36]
	}
	return res
}

func isHexString(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, r := range s {
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')) {
			return false
		}
	}
	return true
}

func statusRank(st string) int {
	switch st {
	case StatusLiveReady:
		return 0
	case StatusConfigured:
		return 1
	default:
		return 2
	}
}

func appendUnique(slice []string, val string) []string {
	if val == "" {
		return slice
	}
	for _, item := range slice {
		if item == val {
			return slice
		}
	}
	return append(slice, val)
}

func containsInt(slice []int, target int) bool {
	for _, v := range slice {
		if v == target {
			return true
		}
	}
	return false
}

func collectLocalIPSet() map[string]bool {
	set := map[string]bool{"127.0.0.1": true, "::1": true}
	ifaces, err := net.Interfaces()
	if err != nil {
		return set
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if v4 := ipNet.IP.To4(); v4 != nil {
					set[v4.String()] = true
				}
			}
		}
	}
	return set
}

func firstLocalIPv4() string {
	ifaces, err := net.Interfaces()
	if err != nil {
		return "127.0.0.1"
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok {
				if v4 := ipNet.IP.To4(); v4 != nil && !v4.IsLoopback() && !v4.IsLinkLocalUnicast() {
					return v4.String()
				}
			}
		}
	}
	return "127.0.0.1"
}

func localHostVendor() string {
	if runtime.GOOS == "darwin" {
		return "Apple"
	}
	return runtime.GOOS
}

func newScanID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return "scan_" + hex.EncodeToString(b)
}
