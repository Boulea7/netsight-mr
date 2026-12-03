package adapters

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"

	"github.com/Boulea7/netsight-mr/bridge/internal/discovery"
	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

// SSHAdapter executes real remote compute ops over SSH using `golang.org/x/crypto/ssh`
// and the local `SSH_AUTH_SOCK` agent (never embedding passwords or private keys).
type SSHAdapter struct {
	store *store.Store
}

// NewSSHAdapter constructs a real SSH compute adapter.
func NewSSHAdapter(st *store.Store) *SSHAdapter {
	return &SSHAdapter{store: st}
}

func (a *SSHAdapter) Name() string        { return "ssh" }
func (a *SSHAdapter) Protocols() []string { return []string{"ssh"} }

func (a *SSHAdapter) Status() AdapterStatus {
	sock := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
	return AdapterStatus{
		Name:       a.Name(),
		Configured: sock != "",
		Connected:  sock != "",
	}
}

// Execute connects to the target SSH peer via SSH_AUTH_SOCK and runs structured
// sysinfo, docker-ps, or explicitly confirmed controlled commands.
func (a *SSHAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("SSH target host is required")
	}
	port := target.Port
	if port <= 0 {
		port = 22
	}
	sshUser := a.resolveSSHUser(target, params)
	if sshUser == "" {
		return nil, errors.New("SSH username could not be determined")
	}

	var remoteCmd string
	switch action {
	case "sysinfo", "ssh-sysinfo":
		remoteCmd = "hostname && uptime && (free -h 2>/dev/null || vm_stat | head -n 6)"
	case "docker_ps", "ssh-docker":
		remoteCmd = `docker ps --format "table {{.Names}}\t{{.Status}}\t{{.Image}}" 2>&1 || echo "docker not installed or daemon stopped"`
	case "exec", "ssh-exec":
		rawCmd, _ := params["command"].(string)
		rawCmd = strings.TrimSpace(rawCmd)
		if rawCmd == "" {
			return nil, errors.New("ssh exec requires a non-empty params.command")
		}
		if err := validateControlledSSHCommand(rawCmd); err != nil {
			return nil, err
		}
		remoteCmd = rawCmd
	default:
		return nil, fmt.Errorf("unsupported SSH action %q", action)
	}

	out, err := a.runSSHCommand(ctx, host, port, sshUser, remoteCmd)
	if err != nil {
		return nil, err
	}
	if len(out) > 1200 {
		out = out[:1200] + "..."
	}
	return &ActionResult{
		Output: out,
		State:  map[string]any{"ssh_user": sshUser, "last_action": action},
	}, nil
}

func (a *SSHAdapter) runSSHCommand(ctx context.Context, host string, port int, sshUser, remoteCmd string) (string, error) {
	sock := strings.TrimSpace(os.Getenv("SSH_AUTH_SOCK"))
	if sock == "" {
		return "", errors.New("SSH_AUTH_SOCK is not set; start ssh-agent or configure SSH key agent")
	}
	agentConn, err := net.DialTimeout("unix", sock, 2*time.Second)
	if err != nil {
		return "", fmt.Errorf("connect SSH_AUTH_SOCK: %w", err)
	}
	defer agentConn.Close()
	ag := agent.NewClient(agentConn)

	hostKeyCB, err := loadKnownHostsCallback()
	if err != nil {
		return "", err
	}

	cfg := &ssh.ClientConfig{
		User:            sshUser,
		Auth:            []ssh.AuthMethod{ssh.PublicKeysCallback(ag.Signers)},
		HostKeyCallback: hostKeyCB,
		Timeout:         6 * time.Second,
	}

	addr := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	dialer := &net.Dialer{Timeout: 6 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", fmt.Errorf("SSH dial %s: %w", addr, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(rawConn, addr, cfg)
	if err != nil {
		_ = rawConn.Close()
		return "", fmt.Errorf("SSH handshake %s: %w", addr, err)
	}
	client := ssh.NewClient(c, chans, reqs)
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("SSH new session: %w", err)
	}
	defer sess.Close()

	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf

	done := make(chan error, 1)
	go func() {
		done <- sess.Run(remoteCmd)
	}()

	select {
	case <-ctx.Done():
		_ = sess.Signal(ssh.SIGKILL)
		return "", ctx.Err()
	case err := <-done:
		out := strings.TrimSpace(buf.String())
		if err != nil {
			if out != "" {
				return "", fmt.Errorf("SSH command failed: %w (%s)", err, out)
			}
			return "", fmt.Errorf("SSH command failed: %w", err)
		}
		return out, nil
	}
}

func (a *SSHAdapter) resolveSSHUser(target DeviceTarget, params map[string]any) string {
	if u, ok := params["user"].(string); ok && strings.TrimSpace(u) != "" {
		return strings.TrimSpace(u)
	}
	if a.store != nil {
		for _, h := range a.store.Credentials().ComputeHosts {
			if h.Protocol == "ssh" && (h.ID == target.ID || h.Host == target.IP || h.Host == target.Host) && h.User != "" {
				return h.User
			}
		}
	}
	if cur, err := user.Current(); err == nil && cur.Username != "" {
		return cur.Username
	}
	return os.Getenv("USER")
}

func loadKnownHostsCallback() (ssh.HostKeyCallback, error) {
	home, err := os.UserHomeDir()
	if err == nil && home != "" {
		khPath := filepath.Join(home, ".ssh", "known_hosts")
		if _, statErr := os.Stat(khPath); statErr == nil {
			if cb, khErr := knownhosts.New(khPath); khErr == nil {
				return cb, nil
			}
		}
	}
	return nil, errors.New("~/.ssh/known_hosts not found; add host key via ssh-keyscan before connecting")
}

func validateControlledSSHCommand(cmd string) error {
	low := strings.ToLower(cmd)
	forbidden := []string{"rm -rf", "mkfs", "dd if=", ":(){", "shutdown", "reboot", "poweroff", "halt", "> /dev/"}
	for _, bad := range forbidden {
		if strings.Contains(low, bad) {
			return fmt.Errorf("command rejected by SSH safety policy (forbidden sequence %q)", bad)
		}
	}
	return nil
}

// ADBAdapter executes real ADB TCP diagnostics and controls via the local `adb` CLI.
type ADBAdapter struct {
	runner CommandRunner
}

// NewADBAdapter constructs an ADB TCP adapter.
func NewADBAdapter(runner CommandRunner) *ADBAdapter {
	if runner == nil {
		runner = ExecRunner{}
	}
	return &ADBAdapter{runner: runner}
}

func (a *ADBAdapter) Name() string        { return "adb" }
func (a *ADBAdapter) Protocols() []string { return []string{"adb"} }

func (a *ADBAdapter) Status() AdapterStatus {
	_, err := exec.LookPath("adb")
	return AdapterStatus{Name: a.Name(), Configured: err == nil, Connected: err == nil}
}

// Execute connects to host:port over ADB TCP and runs real Android diagnostics/controls.
func (a *ADBAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	if _, err := exec.LookPath("adb"); err != nil {
		return nil, errors.New("adb CLI not found on PATH")
	}
	host := target.IP
	if host == "" {
		host = target.Host
	}
	if host == "" {
		return nil, errors.New("ADB target host is required")
	}
	port := target.Port
	if port <= 0 {
		port = 5555
	}
	serial := net.JoinHostPort(host, fmt.Sprintf("%d", port))
	_, _ = a.runner.Run(ctx, "adb", "connect", serial)

	switch action {
	case "info", "adb-info":
		model, err := a.runner.Run(ctx, "adb", "-s", serial, "shell", "getprop", "ro.product.model")
		if err != nil {
			return nil, fmt.Errorf("adb shell failed (approve wireless debugging prompt on device): %w", err)
		}
		rel, _ := a.runner.Run(ctx, "adb", "-s", serial, "shell", "getprop", "ro.build.version.release")
		batt, _ := a.runner.Run(ctx, "adb", "-s", serial, "shell", "dumpsys", "battery")
		battLevel := ""
		for _, line := range strings.Split(batt, "\n") {
			if strings.Contains(line, "level:") {
				battLevel = strings.TrimSpace(line)
				break
			}
		}
		return &ActionResult{
			Output: fmt.Sprintf("ADB %s Android %s %s", model, rel, battLevel),
			State:  map[string]any{"model": model, "android_release": rel, "battery": battLevel},
		}, nil

	case "keyevent", "adb-wake":
		key, _ := params["keyevent"].(string)
		if key == "" {
			key = "KEYCODE_WAKEUP"
		}
		if _, err := a.runner.Run(ctx, "adb", "-s", serial, "shell", "input", "keyevent", key); err != nil {
			return nil, fmt.Errorf("adb keyevent %s failed: %w", key, err)
		}
		return &ActionResult{Output: fmt.Sprintf("ADB keyevent %s sent to %s", key, serial)}, nil

	case "reboot", "adb-reboot":
		if _, err := a.runner.Run(ctx, "adb", "-s", serial, "reboot"); err != nil {
			return nil, fmt.Errorf("adb reboot failed: %w", err)
		}
		return &ActionResult{Output: fmt.Sprintf("ADB reboot issued to %s", serial)}, nil

	default:
		return nil, fmt.Errorf("unsupported ADB action %q", action)
	}
}

// WOLAdapter transmits real 102-byte UDP Wake-on-LAN magic packets (6x 0xFF + 16x 6-byte MAC).
type WOLAdapter struct {
	broadcastAddr string // optional override for unit tests (defaults to 255.255.255.255:9)
}

// NewWOLAdapter constructs a real Wake-on-LAN adapter.
func NewWOLAdapter() *WOLAdapter {
	return &WOLAdapter{}
}

func (a *WOLAdapter) Name() string        { return "wol" }
func (a *WOLAdapter) Protocols() []string { return []string{"wol", "wake_on_lan"} }

func (a *WOLAdapter) Status() AdapterStatus {
	return AdapterStatus{Name: a.Name(), Configured: true, Connected: true}
}

// BuildMagicPacket constructs the IEEE Wake-on-LAN 102-byte payload for a MAC address.
func BuildMagicPacket(macStr string) ([]byte, error) {
	norm := discovery.NormalizeMAC(macStr)
	if norm == "" {
		return nil, fmt.Errorf("invalid MAC address %q", macStr)
	}
	hexClean := strings.ReplaceAll(norm, ":", "")
	macBytes, err := hex.DecodeString(hexClean)
	if err != nil || len(macBytes) != 6 {
		return nil, fmt.Errorf("decode MAC %q failed", macStr)
	}
	pkt := make([]byte, 102)
	for i := 0; i < 6; i++ {
		pkt[i] = 0xFF
	}
	for i := 0; i < 16; i++ {
		copy(pkt[6+i*6:], macBytes)
	}
	return pkt, nil
}

// Execute sends a real Wake-on-LAN magic packet over UDP port 9.
func (a *WOLAdapter) Execute(_ context.Context, target DeviceTarget, _ string, params map[string]any) (*ActionResult, error) {
	mac := target.MAC
	if m, ok := params["mac"].(string); ok && strings.TrimSpace(m) != "" {
		mac = m
	}
	pkt, err := BuildMagicPacket(mac)
	if err != nil {
		return nil, err
	}

	dest := a.broadcastAddr
	if dest == "" {
		dest = "255.255.255.255:9"
	}
	dstAddr, err := net.ResolveUDPAddr("udp4", dest)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4zero, Port: 0})
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if _, err := conn.WriteToUDP(pkt, dstAddr); err != nil {
		return nil, fmt.Errorf("send WOL magic packet: %w", err)
	}
	// Also transmit to subnet directed broadcast addresses on active non-loopback IPv4 interfaces
	if a.broadcastAddr == "" {
		for _, bcast := range localSubnetBroadcasts() {
			_, _ = conn.WriteToUDP(pkt, &net.UDPAddr{IP: bcast, Port: 9})
		}
	}
	return &ActionResult{
		Output: fmt.Sprintf("Wake-on-LAN magic packet (102 bytes) sent to %s", discovery.NormalizeMAC(mac)),
		State:  map[string]any{"wol_mac": discovery.NormalizeMAC(mac)},
	}, nil
}

func localSubnetBroadcasts() []net.IP {
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var out []net.IP
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 || iface.Flags&net.FlagBroadcast == 0 {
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
			if v4 == nil || len(ipNet.Mask) != 4 {
				continue
			}
			bcast := net.IPv4(
				v4[0]|^ipNet.Mask[0],
				v4[1]|^ipNet.Mask[1],
				v4[2]|^ipNet.Mask[2],
				v4[3]|^ipNet.Mask[3],
			)
			out = append(out, bcast)
		}
	}
	return out
}
