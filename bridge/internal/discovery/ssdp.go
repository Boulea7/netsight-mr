package discovery

import (
	"bufio"
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const ssdpMulticastAddr = "239.255.255.250:1900"

// SSDPRecord represents one discovered UPnP / SSDP device enriched with its LOCATION XML metadata.
type SSDPRecord struct {
	IP           string
	Port         int
	Location     string
	ST           string
	USN          string
	Server       string
	FriendlyName string
	Manufacturer string
	ModelName    string
	DeviceType   string
	UDN          string
	LatencyMS    int
}

// DiscoverSSDP sends SSDP M-SEARCH multicast probes to 239.255.255.250:1900 and fetches
// each responder's LOCATION XML description for friendlyName / manufacturer / modelName.
func DiscoverSSDP(ctx context.Context, timeout time.Duration) []SSDPRecord {
	if timeout <= 0 {
		timeout = 2200 * time.Millisecond
	}
	subCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dst, err := net.ResolveUDPAddr("udp4", ssdpMulticastAddr)
	if err != nil {
		return nil
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil
	}
	defer conn.Close()

	targets := []string{
		"ssdp:all",
		"upnp:rootdevice",
		"urn:schemas-upnp-org:device:MediaRenderer:1",
	}
	sentAt := time.Now()
	for _, st := range targets {
		req := fmt.Sprintf("M-SEARCH * HTTP/1.1\r\nHOST: %s\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: %s\r\nUSER-AGENT: NetSight-Bridge/0.2 UPnP/1.1\r\n\r\n", ssdpMulticastAddr, st)
		_, _ = conn.WriteToUDP([]byte(req), dst)
	}

	byLocation := make(map[string]SSDPRecord)
	buf := make([]byte, 4096)
	listenDeadline := time.Now().Add(minDuration(1400*time.Millisecond, timeout/2+200*time.Millisecond))
	for time.Now().Before(listenDeadline) {
		select {
		case <-subCtx.Done():
			break
		default:
		}
		_ = conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
		n, src, rerr := conn.ReadFromUDP(buf)
		if rerr != nil {
			if ne, ok := rerr.(net.Error); ok && ne.Timeout() {
				continue
			}
			break
		}
		rec, ok := ParseSSDPResponse(string(buf[:n]))
		if !ok {
			continue
		}
		if src != nil && src.IP != nil {
			if v4 := src.IP.To4(); v4 != nil {
				rec.IP = v4.String()
			}
		}
		rec.LatencyMS = int(time.Since(sentAt).Milliseconds())
		if rec.LatencyMS < 1 {
			rec.LatencyMS = 1
		}
		key := rec.Location
		if key == "" {
			key = rec.IP + "|" + rec.USN
		}
		if _, exists := byLocation[key]; !exists {
			byLocation[key] = rec
		}
	}

	// Fetch LOCATION XML descriptions in parallel with strict size and timeout bounds
	client := &http.Client{Timeout: 1200 * time.Millisecond}
	var (
		mu  sync.Mutex
		out []SSDPRecord
		wg  sync.WaitGroup
		sem = make(chan struct{}, 8)
	)
	for _, item := range byLocation {
		rec := item
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if rec.Location != "" {
				if u, uerr := url.Parse(rec.Location); uerr == nil {
					if rec.IP == "" {
						rec.IP = u.Hostname()
					}
					if p, perr := strconv.Atoi(u.Port()); perr == nil {
						rec.Port = p
					}
					if isSafeLANHTTPURL(u) {
						if meta, ferr := fetchUPnPDescription(subCtx, client, rec.Location); ferr == nil {
							rec.FriendlyName = meta.FriendlyName
							rec.Manufacturer = meta.Manufacturer
							rec.ModelName = meta.ModelName
							rec.DeviceType = meta.DeviceType
							rec.UDN = meta.UDN
						}
					}
				}
			}
			mu.Lock()
			out = append(out, rec)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return out
}

// ParseSSDPResponse parses an HTTP-like SSDP M-SEARCH response packet.
func ParseSSDPResponse(raw string) (SSDPRecord, bool) {
	sc := bufio.NewScanner(strings.NewReader(raw))
	if !sc.Scan() {
		return SSDPRecord{}, false
	}
	firstLine := strings.TrimSpace(sc.Text())
	if !strings.HasPrefix(strings.ToUpper(firstLine), "HTTP/1.") && !strings.HasPrefix(strings.ToUpper(firstLine), "NOTIFY ") {
		return SSDPRecord{}, false
	}
	var rec SSDPRecord
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 0 {
			continue
		}
		k := strings.ToUpper(strings.TrimSpace(line[:colon]))
		v := strings.TrimSpace(line[colon+1:])
		switch k {
		case "LOCATION":
			rec.Location = v
		case "ST", "NT":
			rec.ST = v
		case "USN":
			rec.USN = v
		case "SERVER":
			rec.Server = v
		}
	}
	if rec.Location == "" && rec.USN == "" {
		return SSDPRecord{}, false
	}
	return rec, true
}

type upnpRootXML struct {
	Device upnpDeviceXML `xml:"device"`
}

type upnpDeviceXML struct {
	DeviceType   string `xml:"deviceType"`
	FriendlyName string `xml:"friendlyName"`
	Manufacturer string `xml:"manufacturer"`
	ModelName    string `xml:"modelName"`
	UDN          string `xml:"UDN"`
}

// ParseUPnPDescriptionXML decodes a UPnP device XML document for friendlyName, manufacturer, and modelName.
func ParseUPnPDescriptionXML(data []byte) (upnpDeviceXML, error) {
	var root upnpRootXML
	if err := xml.Unmarshal(data, &root); err != nil {
		return upnpDeviceXML{}, err
	}
	root.Device.FriendlyName = strings.TrimSpace(root.Device.FriendlyName)
	root.Device.Manufacturer = strings.TrimSpace(root.Device.Manufacturer)
	root.Device.ModelName = strings.TrimSpace(root.Device.ModelName)
	root.Device.DeviceType = strings.TrimSpace(root.Device.DeviceType)
	root.Device.UDN = strings.TrimSpace(root.Device.UDN)
	return root.Device, nil
}

func fetchUPnPDescription(ctx context.Context, client *http.Client, rawURL string) (upnpDeviceXML, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return upnpDeviceXML{}, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return upnpDeviceXML{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return upnpDeviceXML{}, fmt.Errorf("upnp xml HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 128<<10))
	if err != nil {
		return upnpDeviceXML{}, err
	}
	return ParseUPnPDescriptionXML(body)
}

func isSafeLANHTTPURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return false
	}
	host := u.Hostname()
	if host == "" {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
	}
	return strings.HasSuffix(strings.ToLower(host), ".local")
}

func minDuration(a, b time.Duration) time.Duration {
	if a < b {
		return a
	}
	return b
}
