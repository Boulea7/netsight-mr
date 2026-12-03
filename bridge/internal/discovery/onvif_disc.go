package discovery

import (
	"context"
	"crypto/rand"
	"encoding/xml"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const onvifMulticastAddr = "239.255.255.250:3702"

// ONVIFProbeMatch describes an ONVIF camera discovered via WS-Discovery multicast.
type ONVIFProbeMatch struct {
	EndpointRef string
	XAddr       string
	IP          string
	Port        int
	Name        string
	Hardware    string
	Location    string
	Scopes      []string
	LatencyMS   int
}

// BuildONVIFProbeSOAP creates a WS-Discovery Probe SOAP 1.2 envelope for dn:NetworkVideoTransmitter.
func BuildONVIFProbeSOAP(msgUUID string) []byte {
	if msgUUID == "" {
		msgUUID = randomUUID()
	}
	envelope := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<e:Envelope xmlns:e="http://www.w3.org/2003/05/soap-envelope"
            xmlns:w="http://schemas.xmlsoap.org/ws/2004/08/addressing"
            xmlns:d="http://schemas.xmlsoap.org/ws/2005/04/discovery"
            xmlns:dn="http://www.onvif.org/ver10/network/wsdl">
  <e:Header>
    <w:MessageID>uuid:%s</w:MessageID>
    <w:To e:mustUnderstand="true">urn:schemas-xmlsoap-org:ws:2005:04:discovery</w:To>
    <w:Action a:mustUnderstand="true" xmlns:a="http://schemas.xmlsoap.org/ws/2004/08/addressing">http://schemas.xmlsoap.org/ws/2005/04/discovery/Probe</w:Action>
  </e:Header>
  <e:Body>
    <d:Probe>
      <d:Types>dn:NetworkVideoTransmitter</d:Types>
    </d:Probe>
  </e:Body>
</e:Envelope>`, msgUUID)
	return []byte(envelope)
}

// DiscoverONVIF broadcasts a WS-Discovery Probe to 239.255.255.250:3702 and parses camera ProbeMatches.
func DiscoverONVIF(ctx context.Context, timeout time.Duration) []ONVIFProbeMatch {
	if timeout <= 0 {
		timeout = 1800 * time.Millisecond
	}
	subCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	dst, err := net.ResolveUDPAddr("udp4", onvifMulticastAddr)
	if err != nil {
		return nil
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil
	}
	defer conn.Close()

	probe := BuildONVIFProbeSOAP(randomUUID())
	sentAt := time.Now()
	_, _ = conn.WriteToUDP(probe, dst)

	byXAddr := make(map[string]ONVIFProbeMatch)
	buf := make([]byte, 8192)
	for {
		select {
		case <-subCtx.Done():
			return mapValuesONVIF(byXAddr)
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
		matches := ParseONVIFProbeMatches(buf[:n])
		rtt := int(time.Since(sentAt).Milliseconds())
		if rtt < 1 {
			rtt = 1
		}
		for _, m := range matches {
			if m.IP == "" && src != nil && src.IP != nil {
				if v4 := src.IP.To4(); v4 != nil {
					m.IP = v4.String()
				}
			}
			m.LatencyMS = rtt
			key := m.XAddr
			if key == "" {
				key = m.IP + "|" + m.EndpointRef
			}
			byXAddr[key] = m
		}
	}
	return mapValuesONVIF(byXAddr)
}

type wsDiscoveryEnvelope struct {
	Body struct {
		ProbeMatches struct {
			Matches []struct {
				EndpointReference struct {
					Address string `xml:"Address"`
				} `xml:"EndpointReference"`
				Scopes string `xml:"Scopes"`
				XAddrs string `xml:"XAddrs"`
			} `xml:"ProbeMatch"`
		} `xml:"ProbeMatches"`
	} `xml:"Body"`
}

// ParseONVIFProbeMatches parses a SOAP WS-Discovery ProbeMatches response XML payload.
func ParseONVIFProbeMatches(raw []byte) []ONVIFProbeMatch {
	var env wsDiscoveryEnvelope
	if err := xml.Unmarshal(raw, &env); err != nil {
		return nil
	}
	var out []ONVIFProbeMatch
	for _, pm := range env.Body.ProbeMatches.Matches {
		xaddrs := strings.Fields(strings.TrimSpace(pm.XAddrs))
		chosenXAddr := ""
		var ip string
		var port int
		for _, xa := range xaddrs {
			if u, err := url.Parse(xa); err == nil && u.Hostname() != "" {
				// Prefer IPv4 XAddr when multiple are listed
				if parsedIP := net.ParseIP(u.Hostname()); parsedIP != nil && parsedIP.To4() != nil {
					chosenXAddr = xa
					ip = parsedIP.To4().String()
					port = extractURLPort(u)
					break
				}
				if chosenXAddr == "" {
					chosenXAddr = xa
					ip = u.Hostname()
					port = extractURLPort(u)
				}
			}
		}
		if chosenXAddr == "" && strings.TrimSpace(pm.EndpointReference.Address) == "" {
			continue
		}
		scopes := strings.Fields(strings.TrimSpace(pm.Scopes))
		m := ONVIFProbeMatch{
			EndpointRef: strings.TrimSpace(pm.EndpointReference.Address),
			XAddr:       chosenXAddr,
			IP:          ip,
			Port:        port,
			Scopes:      scopes,
		}
		for _, sc := range scopes {
			lower := strings.ToLower(sc)
			switch {
			case strings.HasPrefix(lower, "onvif://www.onvif.org/name/"):
				m.Name = decodeScopeValue(sc[len("onvif://www.onvif.org/name/"):])
			case strings.HasPrefix(lower, "onvif://www.onvif.org/hardware/"):
				m.Hardware = decodeScopeValue(sc[len("onvif://www.onvif.org/hardware/"):])
			case strings.HasPrefix(lower, "onvif://www.onvif.org/location/"):
				m.Location = decodeScopeValue(sc[len("onvif://www.onvif.org/location/"):])
			}
		}
		out = append(out, m)
	}
	return out
}

func decodeScopeValue(v string) string {
	decoded, err := url.PathUnescape(v)
	if err != nil {
		return v
	}
	return strings.TrimSpace(decoded)
}

func extractURLPort(u *url.URL) int {
	if p, err := strconv.Atoi(u.Port()); err == nil && p > 0 {
		return p
	}
	if strings.EqualFold(u.Scheme, "https") {
		return 443
	}
	return 80
}

func mapValuesONVIF(m map[string]ONVIFProbeMatch) []ONVIFProbeMatch {
	out := make([]ONVIFProbeMatch, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}

func randomUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
