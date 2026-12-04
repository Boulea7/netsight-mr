package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// HomeAssistantCreds holds user-paired Home Assistant connection details.
type HomeAssistantCreds struct {
	URL       string `json:"url"`
	Token     string `json:"token"`
	UpdatedAt string `json:"updated_at"`
}

// MatterCreds holds user-paired python-matter-server / matter.js WS endpoint details.
type MatterCreds struct {
	WSURL     string `json:"ws_url"`
	UpdatedAt string `json:"updated_at"`
}

// MiIODeviceCreds holds a paired local Xiaomi miIO device token (32-hex).
type MiIODeviceCreds struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	IP        string `json:"ip"`
	Token     string `json:"token"`
	DID       uint32 `json:"did,omitempty"`
	Model     string `json:"model,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// ONVIFCameraCreds holds paired ONVIF / RTSP camera credentials.
type ONVIFCameraCreds struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Host         string `json:"host"`
	Port         int    `json:"port"`
	XAddr        string `json:"xaddr,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	RTSPURL      string `json:"rtsp_url,omitempty"`
	SnapshotURL  string `json:"snapshot_url,omitempty"`
	ProfileToken string `json:"profile_token,omitempty"`
	HasPTZ       bool   `json:"has_ptz,omitempty"`
	PTZXAddr     string `json:"ptz_xaddr,omitempty"`
	UpdatedAt    string `json:"updated_at"`
}

// SmartTVCreds holds paired LG webOS, Samsung Tizen, Chromecast, or AirPlay target credentials.
type SmartTVCreds struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"` // webos | tizen | chromecast | airplay
	Host      string `json:"host"`
	Port      int    `json:"port"`
	ClientKey string `json:"client_key,omitempty"`
	Token     string `json:"token,omitempty"`
	MAC       string `json:"mac,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// ComputeHostCreds holds paired SSH, ADB, or Wake-on-LAN host configuration.
type ComputeHostCreds struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"` // ssh | adb | wol
	Host      string `json:"host"`
	Port      int    `json:"port"`
	User      string `json:"user,omitempty"`
	MAC       string `json:"mac,omitempty"`
	UpdatedAt string `json:"updated_at"`
}

// Credentials stores all user-paired hub and device secrets in chmod 0600 storage.
type Credentials struct {
	HomeAssistant *HomeAssistantCreds `json:"home_assistant,omitempty"`
	Matter        *MatterCreds        `json:"matter,omitempty"`
	MiIODevices   []MiIODeviceCreds   `json:"miio_devices,omitempty"`
	ONVIFCameras  []ONVIFCameraCreds  `json:"onvif_cameras,omitempty"`
	SmartTVs      []SmartTVCreds      `json:"smart_tvs,omitempty"`
	ComputeHosts  []ComputeHostCreds  `json:"compute_hosts,omitempty"`
}

// SpatialAnchor persists a Stage-3 physical world anchor bound to a device.
type SpatialAnchor struct {
	DeviceID        string  `json:"device_id"`
	WorldAnchorUUID string  `json:"world_anchor_uuid"`
	Label           string  `json:"label"`
	Kind            string  `json:"kind"`
	WorldX          float64 `json:"world_x"`
	WorldY          float64 `json:"world_y"`
	WorldZ          float64 `json:"world_z"`
	QX              float64 `json:"qx"`
	QY              float64 `json:"qy"`
	QZ              float64 `json:"qz"`
	QW              float64 `json:"qw"`
	ViewportX       float64 `json:"viewport_x"`
	ViewportY       float64 `json:"viewport_y"`
	RoomID          string  `json:"room_id,omitempty"`
	UpdatedAt       string  `json:"updated_at"`
}

// PersistedSession stores a paired bridge client session across restarts.
type PersistedSession struct {
	ID         string    `json:"session_id"`
	Token      string    `json:"token"`
	ClientName string    `json:"client_name"`
	Platform   string    `json:"platform"`
	Scopes     []string  `json:"scopes"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// Store persists credentials, discovered devices, spatial anchors, and sessions
// under ~/.config/netsight-bridge/ with strict 0700 directory and 0600 file permissions.
type Store struct {
	mu  sync.RWMutex
	dir string

	creds    Credentials
	anchors  map[string]SpatialAnchor
	sessions map[string]PersistedSession
}

// DefaultDir returns ~/.config/netsight-bridge (or NETSIGHT_STATE_DIR when set).
func DefaultDir() string {
	if env := strings.TrimSpace(os.Getenv("NETSIGHT_STATE_DIR")); env != "" {
		return env
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(os.TempDir(), "netsight-bridge")
	}
	return filepath.Join(home, ".config", "netsight-bridge")
}

// Open initializes the state directory (0700) and loads existing persisted state.
func Open(dir string) (*Store, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create state dir %q: %w", dir, err)
	}
	// Platform-specific protection: 0700 mode bits on POSIX, a protected
	// current-user-only DACL on Windows (T18/M10).
	if err := protectStateDir(dir); err != nil {
		return nil, err
	}
	// Tighten files written by older builds or inherited from a profile
	// directory before loading them.
	if err := protectExistingStateFiles(dir); err != nil {
		return nil, err
	}

	s := &Store{
		dir:      dir,
		anchors:  make(map[string]SpatialAnchor),
		sessions: make(map[string]PersistedSession),
	}
	if err := s.loadAll(); err != nil {
		return nil, err
	}
	return s, nil
}

// Dir returns the storage directory path.
func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) loadAll() error {
	if err := readJSONFile(filepath.Join(s.dir, "credentials.json"), &s.creds); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load credentials: %w", err)
	}
	var anchorList []SpatialAnchor
	if err := readJSONFile(filepath.Join(s.dir, "anchors.json"), &anchorList); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load anchors: %w", err)
	}
	for _, a := range anchorList {
		if a.DeviceID != "" {
			s.anchors[a.DeviceID] = a
		}
	}
	var sessList []PersistedSession
	if err := readJSONFile(filepath.Join(s.dir, "sessions.json"), &sessList); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("load sessions: %w", err)
	}
	now := time.Now()
	for _, sess := range sessList {
		if sess.Token != "" && sess.ExpiresAt.After(now) {
			s.sessions[sess.Token] = sess
		}
	}
	return nil
}

// Credentials returns a deep copy of all persisted credentials.
func (s *Store) Credentials() Credentials {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := Credentials{
		MiIODevices:  append([]MiIODeviceCreds(nil), s.creds.MiIODevices...),
		ONVIFCameras: append([]ONVIFCameraCreds(nil), s.creds.ONVIFCameras...),
		SmartTVs:     append([]SmartTVCreds(nil), s.creds.SmartTVs...),
		ComputeHosts: append([]ComputeHostCreds(nil), s.creds.ComputeHosts...),
	}
	if s.creds.HomeAssistant != nil {
		cp := *s.creds.HomeAssistant
		out.HomeAssistant = &cp
	}
	if s.creds.Matter != nil {
		cp := *s.creds.Matter
		out.Matter = &cp
	}
	return out
}

// SetHomeAssistant persists Home Assistant hub credentials.
func (s *Store) SetHomeAssistant(url, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds.HomeAssistant = &HomeAssistantCreds{
		URL:       strings.TrimRight(strings.TrimSpace(url), "/"),
		Token:     strings.TrimSpace(token),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return s.saveCredsLocked()
}

// ClearHomeAssistant removes Home Assistant credentials.
func (s *Store) ClearHomeAssistant() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds.HomeAssistant = nil
	return s.saveCredsLocked()
}

// SetMatter persists Matter server WebSocket URL.
func (s *Store) SetMatter(wsURL string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds.Matter = &MatterCreds{
		WSURL:     strings.TrimSpace(wsURL),
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	return s.saveCredsLocked()
}

// ClearMatter removes Matter server configuration.
func (s *Store) ClearMatter() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.creds.Matter = nil
	return s.saveCredsLocked()
}

// UpsertMiIO adds or updates a paired MiIO device.
func (s *Store) UpsertMiIO(dev MiIODeviceCreds) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	dev.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	replaced := false
	for i := range s.creds.MiIODevices {
		if s.creds.MiIODevices[i].ID == dev.ID || (dev.IP != "" && s.creds.MiIODevices[i].IP == dev.IP) {
			s.creds.MiIODevices[i] = dev
			replaced = true
			break
		}
	}
	if !replaced {
		s.creds.MiIODevices = append(s.creds.MiIODevices, dev)
	}
	return s.saveCredsLocked()
}

// DeleteMiIO deletes a MiIO device by ID.
func (s *Store) DeleteMiIO(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.creds.MiIODevices[:0]
	for _, d := range s.creds.MiIODevices {
		if d.ID != id {
			out = append(out, d)
		}
	}
	s.creds.MiIODevices = out
	return s.saveCredsLocked()
}

// UpsertONVIF adds or updates an ONVIF/RTSP camera.
func (s *Store) UpsertONVIF(cam ONVIFCameraCreds) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cam.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	replaced := false
	for i := range s.creds.ONVIFCameras {
		if s.creds.ONVIFCameras[i].ID == cam.ID {
			s.creds.ONVIFCameras[i] = cam
			replaced = true
			break
		}
	}
	if !replaced {
		s.creds.ONVIFCameras = append(s.creds.ONVIFCameras, cam)
	}
	return s.saveCredsLocked()
}

// DeleteONVIF deletes an ONVIF/RTSP camera by ID.
func (s *Store) DeleteONVIF(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.creds.ONVIFCameras[:0]
	for _, c := range s.creds.ONVIFCameras {
		if c.ID != id {
			out = append(out, c)
		}
	}
	s.creds.ONVIFCameras = out
	return s.saveCredsLocked()
}

// UpsertSmartTV adds or updates a paired Smart TV.
func (s *Store) UpsertSmartTV(tv SmartTVCreds) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tv.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	replaced := false
	for i := range s.creds.SmartTVs {
		if s.creds.SmartTVs[i].ID == tv.ID || (tv.Host != "" && s.creds.SmartTVs[i].Host == tv.Host && s.creds.SmartTVs[i].Protocol == tv.Protocol) {
			s.creds.SmartTVs[i] = tv
			replaced = true
			break
		}
	}
	if !replaced {
		s.creds.SmartTVs = append(s.creds.SmartTVs, tv)
	}
	return s.saveCredsLocked()
}

// DeleteSmartTV deletes a paired Smart TV by ID.
func (s *Store) DeleteSmartTV(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.creds.SmartTVs[:0]
	for _, t := range s.creds.SmartTVs {
		if t.ID != id {
			out = append(out, t)
		}
	}
	s.creds.SmartTVs = out
	return s.saveCredsLocked()
}

// UpsertComputeHost adds or updates a paired SSH/ADB/WOL compute host.
func (s *Store) UpsertComputeHost(h ComputeHostCreds) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	h.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	replaced := false
	for i := range s.creds.ComputeHosts {
		if s.creds.ComputeHosts[i].ID == h.ID {
			s.creds.ComputeHosts[i] = h
			replaced = true
			break
		}
	}
	if !replaced {
		s.creds.ComputeHosts = append(s.creds.ComputeHosts, h)
	}
	return s.saveCredsLocked()
}

// DeleteComputeHost deletes a compute host by ID.
func (s *Store) DeleteComputeHost(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.creds.ComputeHosts[:0]
	for _, h := range s.creds.ComputeHosts {
		if h.ID != id {
			out = append(out, h)
		}
	}
	s.creds.ComputeHosts = out
	return s.saveCredsLocked()
}

func (s *Store) saveCredsLocked() error {
	return writeJSONFileAtomic(filepath.Join(s.dir, "credentials.json"), s.creds, 0o600)
}

// SaveDiscovered persists the latest discovered devices snapshot (chmod 0600).
func (s *Store) SaveDiscovered(v any) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return writeJSONFileAtomic(filepath.Join(s.dir, "discovered.json"), v, 0o600)
}

// LoadDiscovered loads previously discovered devices into dst.
func (s *Store) LoadDiscovered(dst any) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return readJSONFile(filepath.Join(s.dir, "discovered.json"), dst)
}

// Anchors returns all persisted spatial anchors.
func (s *Store) Anchors() []SpatialAnchor {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]SpatialAnchor, 0, len(s.anchors))
	for _, a := range s.anchors {
		out = append(out, a)
	}
	return out
}

// Anchor returns the anchor for deviceID if bound.
func (s *Store) Anchor(deviceID string) (SpatialAnchor, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.anchors[deviceID]
	return a, ok
}

// UpsertAnchor saves a spatial anchor binding for a device.
func (s *Store) UpsertAnchor(a SpatialAnchor) (SpatialAnchor, error) {
	if strings.TrimSpace(a.DeviceID) == "" {
		return SpatialAnchor{}, errors.New("device_id is required")
	}
	if a.QW == 0 && a.QX == 0 && a.QY == 0 && a.QZ == 0 {
		a.QW = 1
	}
	a.UpdatedAt = time.Now().UTC().Format(time.RFC3339)

	s.mu.Lock()
	defer s.mu.Unlock()
	s.anchors[a.DeviceID] = a
	list := make([]SpatialAnchor, 0, len(s.anchors))
	for _, item := range s.anchors {
		list = append(list, item)
	}
	if err := writeJSONFileAtomic(filepath.Join(s.dir, "anchors.json"), list, 0o600); err != nil {
		return SpatialAnchor{}, err
	}
	return a, nil
}

// DeleteAnchor removes the spatial anchor bound to deviceID.
func (s *Store) DeleteAnchor(deviceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.anchors, deviceID)
	list := make([]SpatialAnchor, 0, len(s.anchors))
	for _, item := range s.anchors {
		list = append(list, item)
	}
	return writeJSONFileAtomic(filepath.Join(s.dir, "anchors.json"), list, 0o600)
}

// Sessions returns all unexpired persisted pairing sessions.
func (s *Store) Sessions() []PersistedSession {
	s.mu.RLock()
	defer s.mu.RUnlock()
	now := time.Now()
	out := make([]PersistedSession, 0, len(s.sessions))
	for _, sess := range s.sessions {
		if sess.ExpiresAt.After(now) {
			out = append(out, sess)
		}
	}
	return out
}

// SaveSession persists a pairing session token (chmod 0600).
func (s *Store) SaveSession(sess PersistedSession) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[sess.Token] = sess
	return s.saveSessionsLocked()
}

// DeleteSession revokes a persisted pairing session.
func (s *Store) DeleteSession(token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
	return s.saveSessionsLocked()
}

func (s *Store) saveSessionsLocked() error {
	now := time.Now()
	list := make([]PersistedSession, 0, len(s.sessions))
	for tok, sess := range s.sessions {
		if sess.ExpiresAt.After(now) {
			list = append(list, sess)
		} else {
			delete(s.sessions, tok)
		}
	}
	return writeJSONFileAtomic(filepath.Join(s.dir, "sessions.json"), list, 0o600)
}

func readJSONFile(path string, dst any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func writeJSONFileAtomic(path string, v any, mode os.FileMode) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	// POSIX: enforce the 0600 mode. Windows: apply the user-only DACL
	// (os.Chmod alone only toggles the read-only bit there; T18).
	return protectStateFile(path, mode)
}

// protectExistingStateFiles re-applies the platform owner-only protection to
// every regular file directly inside the state directory. This covers state
// files created by older bridge versions and files whose permissions were
// inherited from a user profile or a synced folder.
func protectExistingStateFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read state dir %q: %w", dir, err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if err := protectStateFile(filepath.Join(dir, entry.Name()), 0o600); err != nil {
			return fmt.Errorf("protect state file %q: %w", entry.Name(), err)
		}
	}
	return nil
}
