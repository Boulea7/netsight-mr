package pairing

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

var (
	// ErrInvalidCode is returned when a pairing code does not match.
	ErrInvalidCode = errors.New("invalid pairing code")
	// ErrCodeExpired is returned when the ephemeral pairing code has expired.
	ErrCodeExpired = errors.New("pairing code expired")
	// ErrRateLimited is returned after too many failed pairing attempts.
	ErrRateLimited = errors.New("too many failed pairing attempts")
)

const HostReadScope = "host:read"

// DefaultTicketTTL is the lifetime of a one-time media/WS query ticket. Tickets
// exist only to let endpoints that cannot set Authorization headers (browser
// <img>/<video> and raw WebSocket URLs) authenticate without putting a
// long-lived Bearer token in the URL (T13/M10).
const DefaultTicketTTL = 60 * time.Second

// DefaultScopes lists the scopes granted to paired NetSight MR clients.
var DefaultScopes = []string{
	"telemetry:read",
	"stream:read",
	"actions:execute",
	"config:write",
}

// Session represents an authenticated client session bound to a scoped Bearer token.
type Session struct {
	ID         string    `json:"session_id"`
	Token      string    `json:"token"`
	ClientName string    `json:"client_name"`
	Platform   string    `json:"platform"`
	Scopes     []string  `json:"scopes"`
	CreatedAt  time.Time `json:"created_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

// ConfirmChallenge is a single-use secondary confirmation token for Tier-3 actions.
type ConfirmChallenge struct {
	Token     string    `json:"confirm_token"`
	SessionID string    `json:"-"`
	DeviceID  string    `json:"device_id"`
	ActionID  string    `json:"action_id"`
	ExpiresAt time.Time `json:"expires_at"`
	HoldMS    int       `json:"hold_ms"`
}

// Ticket is a short-lived, single-use credential for media/WebSocket URLs that
// cannot carry an Authorization header. It is never persisted and is consumed on
// the first successful authentication (T13).
type Ticket struct {
	Token        string    `json:"ticket"`
	SessionToken string    `json:"-"`
	SessionID    string    `json:"session_id"`
	ExpiresAt    time.Time `json:"expires_at"`
}

// Options configures the Pairing Manager.
type Options struct {
	FixedCode            string
	CodeTTL              time.Duration
	SessionTTL           time.Duration
	ConfirmTTL           time.Duration
	TicketTTL            time.Duration
	MaxFailedTries       int
	GlobalMaxFailedTries int
	FailWindow           time.Duration
	Now                  func() time.Time
	Store                *store.Store
}

// DefaultGlobalMaxFailedTries is the backstop cap on failed pairing attempts
// across ALL source IPs within one FailWindow. Per-source buckets use
// MaxFailedTries; the global cap only prevents bucket/memory abuse (T17/M5).
const DefaultGlobalMaxFailedTries = 60

// Manager issues ephemeral 6-digit pairing codes, loopback auto-pair sessions,
// persistent scoped Bearer tokens, Tier-3 confirm tokens (1500ms hold), and
// short-lived one-time media/WS tickets.
type Manager struct {
	mu             sync.Mutex
	now            func() time.Time
	store          *store.Store
	code           string
	fixedCode      bool
	codeExpiresAt  time.Time
	codeTTL        time.Duration
	sessionTTL     time.Duration
	confirmTTL     time.Duration
	ticketTTL      time.Duration
	maxFailedTries int
	globalMaxFail  int
	failWindow     time.Duration
	// failBuckets holds per-source-IP failure timestamps; globalFailures is the
	// cross-source backstop window.
	failBuckets    map[string][]time.Time
	globalFailures []time.Time
	sessions       map[string]*Session
	confirms       map[string]*ConfirmChallenge
	tickets        map[string]*Ticket
}

// NewManager creates a Pairing Manager and restores any unexpired persisted sessions.
func NewManager(opts Options) (*Manager, error) {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	if opts.CodeTTL <= 0 {
		opts.CodeTTL = 10 * time.Minute
	}
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 7 * 24 * time.Hour
	}
	if opts.ConfirmTTL <= 0 {
		opts.ConfirmTTL = 30 * time.Second
	}
	if opts.TicketTTL <= 0 {
		opts.TicketTTL = DefaultTicketTTL
	}
	if opts.MaxFailedTries <= 0 {
		opts.MaxFailedTries = 12
	}
	if opts.GlobalMaxFailedTries <= 0 {
		opts.GlobalMaxFailedTries = DefaultGlobalMaxFailedTries
	}
	if opts.FailWindow <= 0 {
		opts.FailWindow = time.Minute
	}

	m := &Manager{
		now:            nowFn,
		store:          opts.Store,
		codeTTL:        opts.CodeTTL,
		sessionTTL:     opts.SessionTTL,
		confirmTTL:     opts.ConfirmTTL,
		ticketTTL:      opts.TicketTTL,
		maxFailedTries: opts.MaxFailedTries,
		globalMaxFail:  opts.GlobalMaxFailedTries,
		failWindow:     opts.FailWindow,
		failBuckets:    make(map[string][]time.Time),
		sessions:       make(map[string]*Session),
		confirms:       make(map[string]*ConfirmChallenge),
		tickets:        make(map[string]*Ticket),
	}

	if opts.FixedCode != "" {
		if !isSixDigits(opts.FixedCode) {
			return nil, fmt.Errorf("pairing code must be exactly 6 digits")
		}
		m.code = opts.FixedCode
		m.fixedCode = true
		// An explicit operator-supplied fixed code does not age out with the
		// ephemeral TTL (T17; previously it was blocked after CodeTTL).
		m.codeExpiresAt = time.Time{}
	} else {
		code, err := generateSixDigitCode()
		if err != nil {
			return nil, err
		}
		m.code = code
		m.codeExpiresAt = nowFn().Add(m.codeTTL)
	}

	if opts.Store != nil {
		for _, ps := range opts.Store.Sessions() {
			if ps.ExpiresAt.After(nowFn()) {
				cp := &Session{
					ID:         ps.ID,
					Token:      ps.Token,
					ClientName: ps.ClientName,
					Platform:   ps.Platform,
					Scopes:     append([]string(nil), ps.Scopes...),
					CreatedAt:  ps.CreatedAt,
					ExpiresAt:  ps.ExpiresAt,
				}
				m.sessions[cp.Token] = cp
			}
		}
	}

	return m, nil
}

// CurrentCode returns the active 6-digit pairing code and its expiration timestamp.
// A fixed operator code returns a zero expiration (it does not age out).
func (m *Manager) CurrentCode() (string, time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.code, m.codeExpiresAt
}

// FixedCode reports whether the active code is an explicit --pair-code value.
func (m *Manager) FixedCode() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.fixedCode
}

// RotateCode generates a fresh ephemeral 6-digit code and resets its TTL.
func (m *Manager) RotateCode() (string, time.Time, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.rotateCodeLocked(m.now())
}

// MaybeRotateCode rotates the ephemeral code when it is within lead of expiry.
// Fixed codes are never rotated. It returns the current (possibly new) code,
// its expiry, and whether a rotation happened (T17).
func (m *Manager) MaybeRotateCode(lead time.Duration) (string, time.Time, bool) {
	if lead <= 0 {
		lead = defaultRotationLead
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if m.fixedCode || m.codeExpiresAt.IsZero() || now.Add(lead).Before(m.codeExpiresAt) {
		return m.code, m.codeExpiresAt, false
	}
	code, exp, err := m.rotateCodeLocked(now)
	if err != nil {
		return m.code, m.codeExpiresAt, false
	}
	return code, exp, true
}

// RunCodeRotation ticks until ctx is cancelled and rotates the ephemeral code
// shortly before expiry. onRotated receives the new code (callers must mask it
// in logs).
func (m *Manager) RunCodeRotation(ctx context.Context, interval, lead time.Duration, onRotated func(code string, expiresAt time.Time)) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if lead <= 0 {
		lead = defaultRotationLead
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			code, exp, rotated := m.MaybeRotateCode(lead)
			if rotated && onRotated != nil {
				onRotated(code, exp)
			}
		}
	}
}

func (m *Manager) rotateCodeLocked(now time.Time) (string, time.Time, error) {
	code, err := generateSixDigitCode()
	if err != nil {
		return "", time.Time{}, err
	}
	m.code = code
	m.fixedCode = false
	m.codeExpiresAt = now.Add(m.codeTTL)
	return m.code, m.codeExpiresAt, nil
}

// Claim verifies a 6-digit pairing code and returns a newly minted scoped Bearer session.
func (m *Manager) Claim(code, clientName, platform string) (*Session, error) {
	return m.ClaimForPanel(code, clientName, platform, false, "")
}

// ClaimForPanel can restrict the new session to the paired host's system readings.
// source is the direct peer IP used for per-source failure rate limiting; pass ""
// for callers without a network peer (unit tests / in-process).
func (m *Manager) ClaimForPanel(code, clientName, platform string, hostOnly bool, source string) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	key := rateSourceKey(source)
	m.pruneFailuresLocked(now)
	if len(m.globalFailures) >= m.globalMaxFail {
		return nil, ErrRateLimited
	}
	if len(m.failBuckets[key]) >= m.maxFailedTries {
		return nil, ErrRateLimited
	}
	// Explicit fixed codes do not expire; ephemeral codes obey their TTL.
	if !m.fixedCode && now.After(m.codeExpiresAt) {
		return nil, ErrCodeExpired
	}

	trimmed := strings.TrimSpace(code)
	if len(trimmed) != len(m.code) || subtle.ConstantTimeCompare([]byte(trimmed), []byte(m.code)) != 1 {
		m.recordFailureLocked(now, key)
		return nil, ErrInvalidCode
	}
	return m.mintSessionLocked(now, clientName, platform, hostOnly)
}

// defaultRotationLead is how early before expiry the automatic code rotation fires.
const defaultRotationLead = 60 * time.Second

// rateSourceKey normalizes a peer address into a bucket key. Direct RemoteAddr
// hosts are already IPs; empty/unknown peers share the "" bucket.
func rateSourceKey(source string) string {
	s := strings.TrimSpace(source)
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	return s
}

func (m *Manager) recordFailureLocked(now time.Time, key string) {
	m.globalFailures = append(m.globalFailures, now)
	m.failBuckets[key] = append(m.failBuckets[key], now)
}

// pruneFailuresLocked drops timestamps outside the fail window from the global
// slice and every per-source bucket, removing empty buckets.
func (m *Manager) pruneFailuresLocked(now time.Time) {
	cutoff := now.Add(-m.failWindow)
	keptGlobal := m.globalFailures[:0]
	for _, ts := range m.globalFailures {
		if ts.After(cutoff) {
			keptGlobal = append(keptGlobal, ts)
		}
	}
	m.globalFailures = keptGlobal
	for key, attempts := range m.failBuckets {
		kept := attempts[:0]
		for _, ts := range attempts {
			if ts.After(cutoff) {
				kept = append(kept, ts)
			}
		}
		if len(kept) == 0 {
			delete(m.failBuckets, key)
		} else {
			m.failBuckets[key] = kept
		}
	}
}

// AutoClaimLoopback issues a scoped Bearer session strictly for loopback-verified callers
// (e.g. PICO Space Pro over `adb reverse tcp:9477 tcp:9477` or local Web UI on 127.0.0.1).
func (m *Manager) AutoClaimLoopback(clientName, platform string, hostOnly bool) (*Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mintSessionLocked(m.now(), clientName, platform, hostOnly)
}

func (m *Manager) mintSessionLocked(now time.Time, clientName, platform string, hostOnly bool) (*Session, error) {
	if strings.TrimSpace(clientName) == "" {
		clientName = "netsight-client"
	}
	if strings.TrimSpace(platform) == "" {
		platform = "unknown"
	}
	// Re-pairing from the same device identity replaces its previous session so a
	// stale long-lived token cannot linger after the user pairs again (B3/T01).
	m.revokeIdentitySessionsLocked(clientName, platform)

	tok, err := randomToken("nsb_", 32)
	if err != nil {
		return nil, err
	}
	sessID, err := randomToken("sess_", 12)
	if err != nil {
		return nil, err
	}
	scopes := append([]string(nil), DefaultScopes...)
	if hostOnly {
		scopes = []string{HostReadScope}
	}

	sess := &Session{
		ID:         sessID,
		Token:      tok,
		ClientName: clientName,
		Platform:   platform,
		Scopes:     scopes,
		CreatedAt:  now,
		ExpiresAt:  now.Add(m.sessionTTL),
	}
	m.sessions[tok] = sess
	if m.store != nil {
		_ = m.store.SaveSession(store.PersistedSession{
			ID:         sess.ID,
			Token:      sess.Token,
			ClientName: sess.ClientName,
			Platform:   sess.Platform,
			Scopes:     append([]string(nil), sess.Scopes...),
			CreatedAt:  sess.CreatedAt,
			ExpiresAt:  sess.ExpiresAt,
		})
	}
	return sess, nil
}

// ValidateToken verifies a Bearer token and returns its active Session.
func (m *Manager) ValidateToken(token string) (*Session, bool) {
	if token == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	sess, ok := m.sessions[token]
	if !ok {
		return nil, false
	}
	if m.now().After(sess.ExpiresAt) {
		m.revokeTokenLocked(token)
		return nil, false
	}
	return sess, true
}

// HasScope reports whether the session grants the named scope.
func (s *Session) HasScope(scope string) bool {
	if s == nil {
		return false
	}
	for _, sc := range s.Scopes {
		if sc == scope {
			return true
		}
	}
	return false
}

// RevokeToken invalidates an active session token.
func (m *Manager) RevokeToken(token string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.revokeTokenLocked(token)
}

// revokeTokenLocked deletes one token from memory and the persisted session store.
// Caller must hold m.mu.
func (m *Manager) revokeTokenLocked(token string) {
	delete(m.sessions, token)
	if m.store != nil {
		_ = m.store.DeleteSession(token)
	}
}

// revokeIdentitySessionsLocked invalidates every active session bound to the same
// normalized client identity (client_name + platform). Re-pairing from one device
// replaces the previous session instead of accumulating valid long-lived tokens.
// Caller must hold m.mu.
func (m *Manager) revokeIdentitySessionsLocked(clientName, platform string) {
	for tok, sess := range m.sessions {
		if sess.ClientName == clientName && sess.Platform == platform {
			m.revokeTokenLocked(tok)
		}
	}
}

// IssueConfirmToken creates a single-use short-lived Tier-3 confirmation token (1500ms hold).
func (m *Manager) IssueConfirmToken(sessionID, deviceID, actionID string) (*ConfirmChallenge, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	m.pruneConfirmsLocked(now)

	tok, err := randomToken("cfm_", 18)
	if err != nil {
		return nil, err
	}
	ch := &ConfirmChallenge{
		Token:     tok,
		SessionID: sessionID,
		DeviceID:  deviceID,
		ActionID:  actionID,
		ExpiresAt: now.Add(m.confirmTTL),
		HoldMS:    1500,
	}
	m.confirms[tok] = ch
	return ch, nil
}

// ValidateConfirmToken checks whether a confirmation token is valid without consuming it.
func (m *Manager) ValidateConfirmToken(token, sessionID, deviceID, actionID string) bool {
	if token == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.matchConfirmLocked(token, sessionID, deviceID, actionID)
}

// ConsumeConfirmToken verifies and permanently consumes a single-use Tier-3 confirmation token.
func (m *Manager) ConsumeConfirmToken(token, sessionID, deviceID, actionID string) bool {
	if token == "" {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.matchConfirmLocked(token, sessionID, deviceID, actionID) {
		return false
	}
	delete(m.confirms, token)
	return true
}

// IssueTicket mints a short-lived single-use ticket bound to the given session.
// Tickets are intended for WS/MJPEG/snapshot URLs that cannot send an
// Authorization header; the long-lived Bearer token itself never goes in a URL.
func (m *Manager) IssueTicket(sess *Session) (*Ticket, error) {
	if sess == nil {
		return nil, errors.New("cannot issue ticket for nil session")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pruneTicketsLocked(m.now())
	tok, err := randomToken("tkt_", 24)
	if err != nil {
		return nil, err
	}
	t := &Ticket{
		Token:        tok,
		SessionToken: sess.Token,
		SessionID:    sess.ID,
		ExpiresAt:    m.now().Add(m.ticketTTL),
	}
	m.tickets[tok] = t
	return t, nil
}

// ConsumeTicket validates and permanently consumes a one-time ticket, returning
// the bound active session. Expired, unknown, reused, or session-revoked tickets
// return false.
func (m *Manager) ConsumeTicket(ticket string) (*Session, bool) {
	if strings.TrimSpace(ticket) == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tickets[ticket]
	if !ok {
		return nil, false
	}
	delete(m.tickets, ticket) // single-use: consume regardless of expiry outcome
	now := m.now()
	if now.After(t.ExpiresAt) {
		return nil, false
	}
	sess, ok := m.sessions[t.SessionToken]
	if !ok || now.After(sess.ExpiresAt) {
		return nil, false
	}
	return sess, true
}

func (m *Manager) pruneTicketsLocked(now time.Time) {
	for tok, t := range m.tickets {
		if now.After(t.ExpiresAt) {
			delete(m.tickets, tok)
		}
	}
}

// IsLoopbackRequest reports whether an HTTP request originates directly from local loopback (127.0.0.1 / ::1).
func IsLoopbackRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	host := r.RemoteAddr
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.TrimSpace(host))
	return ip != nil && ip.IsLoopback()
}

func (m *Manager) matchConfirmLocked(token, sessionID, deviceID, actionID string) bool {
	ch, ok := m.confirms[token]
	if !ok {
		return false
	}
	if m.now().After(ch.ExpiresAt) {
		delete(m.confirms, token)
		return false
	}
	return ch.SessionID == sessionID && ch.DeviceID == deviceID && ch.ActionID == actionID
}

func (m *Manager) pruneConfirmsLocked(now time.Time) {
	for tok, ch := range m.confirms {
		if now.After(ch.ExpiresAt) {
			delete(m.confirms, tok)
		}
	}
}

// ExtractToken retrieves a Bearer session token from the Authorization header only.
// Long-lived tokens are never accepted from the query string (T13): business
// APIs reject ?token=, and media/WS endpoints use short-lived one-time tickets
// via ExtractTicket instead.
func ExtractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

// ExtractTicket retrieves the short-lived one-time media/WS ticket from the
// ?ticket= query parameter.
func ExtractTicket(r *http.Request) string {
	return strings.TrimSpace(r.URL.Query().Get("ticket"))
}

func generateSixDigitCode() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", fmt.Errorf("generate pairing code: %w", err)
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func randomToken(prefix string, numBytes int) (string, error) {
	buf := make([]byte, numBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func isSixDigits(s string) bool {
	if len(s) != 6 {
		return false
	}
	for i := 0; i < 6; i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
