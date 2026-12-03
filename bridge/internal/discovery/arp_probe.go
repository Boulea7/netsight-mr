package discovery

import (
	"bufio"
	"context"
	"net"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ARPEntry represents one neighbor discovered in the host OS ARP table.
type ARPEntry struct {
	IP        string
	MAC       string
	Interface string
	Vendor    string
}

// ReadARPTable reads the host OS neighbor cache without root privileges
// (`arp -an` on BSD/macOS, `/proc/net/arp` on Linux).
func ReadARPTable(ctx context.Context) []ARPEntry {
	if runtime.GOOS == "linux" {
		if raw, err := os.ReadFile("/proc/net/arp"); err == nil {
			return ParseLinuxProcARP(string(raw))
		}
	}
	subCtx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	out, err := exec.CommandContext(subCtx, "arp", "-an").Output()
	if err != nil {
		return nil
	}
	return ParseBSDARPOutput(string(out))
}

// ParseBSDARPOutput parses macOS / BSD `arp -an` output lines like:
// `? (198.51.100.10) at 0:1a:2b:3c:4d:5e on en0 ifscope [ethernet]`
func ParseBSDARPOutput(text string) []ARPEntry {
	seen := make(map[string]bool)
	var out []ARPEntry
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		lParen := strings.IndexByte(line, '(')
		rParen := strings.IndexByte(line, ')')
		if lParen < 0 || rParen <= lParen+1 {
			continue
		}
		ipStr := strings.TrimSpace(line[lParen+1 : rParen])
		ip := net.ParseIP(ipStr)
		if ip == nil {
			continue
		}
		v4 := ip.To4()
		if v4 == nil || v4.IsLoopback() || v4.IsMulticast() || v4.IsLinkLocalUnicast() || v4[3] == 255 {
			continue
		}
		rest := line[rParen+1:]
		fields := strings.Fields(rest)
		// Expected: at <mac> on <iface> ...
		var mac, iface string
		for i := 0; i < len(fields)-1; i++ {
			if fields[i] == "at" {
				mac = NormalizeMAC(fields[i+1])
			} else if fields[i] == "on" {
				iface = fields[i+1]
			}
		}
		if mac == "" {
			continue
		}
		if seen[v4.String()] {
			continue
		}
		seen[v4.String()] = true
		out = append(out, ARPEntry{
			IP:        v4.String(),
			MAC:       mac,
			Interface: iface,
			Vendor:    LookupVendor(mac),
		})
	}
	return out
}

// ParseLinuxProcARP parses `/proc/net/arp` table rows.
func ParseLinuxProcARP(text string) []ARPEntry {
	seen := make(map[string]bool)
	var out []ARPEntry
	sc := bufio.NewScanner(strings.NewReader(text))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 6 {
			continue
		}
		ip := net.ParseIP(fields[0])
		if ip == nil {
			continue
		}
		v4 := ip.To4()
		if v4 == nil || v4.IsLoopback() || v4.IsMulticast() || v4.IsLinkLocalUnicast() || v4[3] == 255 {
			continue
		}
		mac := NormalizeMAC(fields[3])
		if mac == "" || seen[v4.String()] {
			continue
		}
		seen[v4.String()] = true
		out = append(out, ARPEntry{
			IP:        v4.String(),
			MAC:       mac,
			Interface: fields[5],
			Vendor:    LookupVendor(mac),
		})
	}
	return out
}

// PortProbeResult summarizes open TCP ports and minimum observed RTT for one IP.
type PortProbeResult struct {
	IP        string
	OpenPorts []int
	LatencyMS int
}

// QuickProbeHosts performs a fast, bounded concurrent TCP connect probe across target IPs and ports.
func QuickProbeHosts(ctx context.Context, ips []string, ports []int, perDialTimeout time.Duration) map[string]PortProbeResult {
	if len(ips) == 0 {
		return map[string]PortProbeResult{}
	}
	if len(ports) == 0 {
		ports = DefaultProbePorts
	}
	if perDialTimeout <= 0 {
		perDialTimeout = 280 * time.Millisecond
	}

	// Cap host count so huge corporate/shared Wi-Fi ARP tables never stall discovery.
	if len(ips) > 48 {
		ips = ips[:48]
	}

	type job struct {
		ip   string
		port int
	}
	jobs := make(chan job, 128)
	var (
		mu      sync.Mutex
		results = make(map[string]*PortProbeResult)
		wg      sync.WaitGroup
	)

	workers := 48
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if ctx.Err() != nil {
					return
				}
				start := time.Now()
				d := net.Dialer{Timeout: perDialTimeout}
				conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(j.ip, strconv.Itoa(j.port)))
				if err != nil {
					continue
				}
				_ = conn.Close()
				rtt := int(time.Since(start).Milliseconds())
				if rtt < 1 {
					rtt = 1
				}
				mu.Lock()
				res, ok := results[j.ip]
				if !ok {
					res = &PortProbeResult{IP: j.ip, LatencyMS: rtt}
					results[j.ip] = res
				}
				res.OpenPorts = append(res.OpenPorts, j.port)
				if rtt < res.LatencyMS {
					res.LatencyMS = rtt
				}
				mu.Unlock()
			}
		}()
	}

	go func() {
		defer close(jobs)
		for _, ip := range ips {
			for _, port := range ports {
				select {
				case <-ctx.Done():
					return
				case jobs <- job{ip: ip, port: port}:
				}
			}
		}
	}()

	wg.Wait()

	out := make(map[string]PortProbeResult, len(results))
	for ip, res := range results {
		sort.Ints(res.OpenPorts)
		out[ip] = *res
	}
	return out
}
