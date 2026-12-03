package wsclient

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	wsGUID          = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	wsMaxFrameBytes = 4 << 20 // 4 MiB cap for HA/Matter state payloads

	OpContinuation = 0x0
	OpText         = 0x1
	OpBinary       = 0x2
	OpClose        = 0x8
	OpPing         = 0x9
	OpPong         = 0xA
)

// DialOptions configures outbound RFC 6455 WebSocket connections.
type DialOptions struct {
	Headers            http.Header
	TLSConfig          *tls.Config
	InsecureSkipVerify bool
	Timeout            time.Duration
}

// Conn represents a single RFC 6455 WebSocket connection (server or client side).
type Conn struct {
	conn     net.Conn
	br       *bufio.Reader
	bw       *bufio.Writer
	isClient bool
	writeMu  sync.Mutex
	closed   bool
}

// Upgrade performs an RFC 6455 WebSocket server handshake over an http.ResponseWriter.
func Upgrade(w http.ResponseWriter, r *http.Request) (*Conn, error) {
	if r.Method != http.MethodGet {
		http.Error(w, "websocket requires GET", http.StatusMethodNotAllowed)
		return nil, errors.New("websocket requires GET")
	}
	if !headerContainsToken(r.Header.Get("Connection"), "upgrade") ||
		!strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") {
		http.Error(w, "missing websocket upgrade headers", http.StatusBadRequest)
		return nil, errors.New("missing websocket upgrade headers")
	}
	if strings.TrimSpace(r.Header.Get("Sec-WebSocket-Version")) != "13" {
		w.Header().Set("Sec-WebSocket-Version", "13")
		http.Error(w, "unsupported websocket version", http.StatusUpgradeRequired)
		return nil, errors.New("unsupported websocket version")
	}
	key := strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key"))
	if key == "" {
		http.Error(w, "missing Sec-WebSocket-Key", http.StatusBadRequest)
		return nil, errors.New("missing Sec-WebSocket-Key")
	}

	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "server does not support hijacking", http.StatusInternalServerError)
		return nil, errors.New("response writer does not support hijacking")
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return nil, fmt.Errorf("hijack connection: %w", err)
	}

	accept := computeWSAccept(key)
	resp := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := rw.WriteString(resp); err != nil {
		_ = conn.Close()
		return nil, err
	}
	if err := rw.Flush(); err != nil {
		_ = conn.Close()
		return nil, err
	}

	return &Conn{
		conn:     conn,
		br:       rw.Reader,
		bw:       rw.Writer,
		isClient: false,
	}, nil
}

// Dial opens a pure-Go RFC 6455 WebSocket client connection supporting both ws:// and wss://.
func Dial(ctx context.Context, rawURL string, opts *DialOptions) (*Conn, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "ws" && scheme != "wss" {
		return nil, fmt.Errorf("unsupported websocket scheme %q", u.Scheme)
	}

	timeout := 6 * time.Second
	if opts != nil && opts.Timeout > 0 {
		timeout = opts.Timeout
	}

	host := u.Host
	if _, _, splitErr := net.SplitHostPort(host); splitErr != nil {
		if scheme == "wss" {
			host = net.JoinHostPort(u.Hostname(), "443")
		} else {
			host = net.JoinHostPort(u.Hostname(), "80")
		}
	}

	dialer := &net.Dialer{Timeout: timeout}
	rawConn, err := dialer.DialContext(ctx, "tcp", host)
	if err != nil {
		return nil, err
	}

	var conn net.Conn = rawConn
	if scheme == "wss" {
		var tlsCfg *tls.Config
		if opts != nil && opts.TLSConfig != nil {
			tlsCfg = opts.TLSConfig.Clone()
		} else {
			tlsCfg = &tls.Config{MinVersion: tls.VersionTLS12}
		}
		if opts != nil && opts.InsecureSkipVerify {
			tlsCfg.InsecureSkipVerify = true // Local LAN devices (webOS/Tizen/self-signed HA)
		}
		if tlsCfg.ServerName == "" {
			tlsCfg.ServerName = u.Hostname()
		}
		tlsConn := tls.Client(rawConn, tlsCfg)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			_ = rawConn.Close()
			return nil, fmt.Errorf("wss handshake: %w", err)
		}
		conn = tlsConn
	}

	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(timeout))
	}

	keyBytes := make([]byte, 16)
	_, _ = rand.Read(keyBytes)
	wsKey := base64.StdEncoding.EncodeToString(keyBytes)

	path := u.RequestURI()
	if path == "" {
		path = "/"
	}
	var req strings.Builder
	req.WriteString("GET " + path + " HTTP/1.1\r\n")
	req.WriteString("Host: " + u.Host + "\r\n")
	req.WriteString("Upgrade: websocket\r\n")
	req.WriteString("Connection: Upgrade\r\n")
	req.WriteString("Sec-WebSocket-Version: 13\r\n")
	req.WriteString("Sec-WebSocket-Key: " + wsKey + "\r\n")
	if opts != nil {
		for k, vals := range opts.Headers {
			for _, v := range vals {
				req.WriteString(k + ": " + v + "\r\n")
			}
		}
	}
	req.WriteString("\r\n")

	if _, err := io.WriteString(conn, req.String()); err != nil {
		_ = conn.Close()
		return nil, err
	}

	br := bufio.NewReaderSize(conn, 32*1024)
	bw := bufio.NewWriterSize(conn, 32*1024)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols {
		_ = conn.Close()
		return nil, fmt.Errorf("websocket upgrade failed: HTTP %d", resp.StatusCode)
	}
	wantAccept := computeWSAccept(wsKey)
	if strings.TrimSpace(resp.Header.Get("Sec-WebSocket-Accept")) != wantAccept {
		_ = conn.Close()
		return nil, errors.New("invalid Sec-WebSocket-Accept header")
	}

	// Clear handshake deadline; caller controls read/write deadlines thereafter.
	_ = conn.SetDeadline(time.Time{})

	return &Conn{
		conn:     conn,
		br:       br,
		bw:       bw,
		isClient: true,
	}, nil
}

// SetReadDeadline sets the read deadline on the underlying socket.
func (c *Conn) SetReadDeadline(t time.Time) error {
	return c.conn.SetReadDeadline(t)
}

// ReadMessage reads the next complete text or binary WebSocket message, handling control frames automatically.
func (c *Conn) ReadMessage() (opcode byte, payload []byte, err error) {
	var msgOp byte
	var assembled []byte

	for {
		fin, op, data, err := c.readFrame()
		if err != nil {
			return 0, nil, err
		}
		switch op {
		case OpPing:
			_ = c.writeFrame(OpPong, data)
			continue
		case OpPong:
			continue
		case OpClose:
			_ = c.writeFrame(OpClose, nil)
			return OpClose, data, io.EOF
		case OpText, OpBinary:
			msgOp = op
			assembled = append(assembled[:0], data...)
			if fin {
				return msgOp, assembled, nil
			}
		case OpContinuation:
			if msgOp == 0 {
				return 0, nil, errors.New("unexpected continuation frame")
			}
			if len(assembled)+len(data) > wsMaxFrameBytes {
				return 0, nil, errors.New("websocket message exceeds max size")
			}
			assembled = append(assembled, data...)
			if fin {
				return msgOp, assembled, nil
			}
		default:
			return 0, nil, fmt.Errorf("unsupported websocket opcode %d", op)
		}
	}
}

// ReadJSON reads the next WebSocket text message and decodes it into dst.
func (c *Conn) ReadJSON(dst any) error {
	_, raw, err := c.ReadMessage()
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, dst)
}

// WriteText sends an RFC 6455 text frame.
func (c *Conn) WriteText(data []byte) error {
	return c.writeFrame(OpText, data)
}

// WriteJSON marshals v as JSON and sends it as a WebSocket text frame.
func (c *Conn) WriteJSON(v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return c.WriteText(raw)
}

// WritePing sends a WebSocket ping frame.
func (c *Conn) WritePing() error {
	return c.writeFrame(OpPing, nil)
}

// Close sends a close frame and closes the underlying connection.
func (c *Conn) Close() error {
	c.writeMu.Lock()
	if c.closed {
		c.writeMu.Unlock()
		return nil
	}
	c.closed = true
	_ = c.writeFrameLocked(OpClose, nil)
	err := c.conn.Close()
	c.writeMu.Unlock()
	return err
}

func (c *Conn) readFrame() (fin bool, opcode byte, payload []byte, err error) {
	var hdr [2]byte
	if _, err := io.ReadFull(c.br, hdr[:]); err != nil {
		return false, 0, nil, err
	}
	fin = hdr[0]&0x80 != 0
	opcode = hdr[0] & 0x0F
	masked := hdr[1]&0x80 != 0
	length := uint64(hdr[1] & 0x7F)

	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(c.br, ext[:]); err != nil {
			return false, 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if length > wsMaxFrameBytes {
		return false, 0, nil, fmt.Errorf("frame payload too large (%d bytes)", length)
	}

	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(c.br, maskKey[:]); err != nil {
			return false, 0, nil, err
		}
	}

	payload = make([]byte, length)
	if length > 0 {
		if _, err := io.ReadFull(c.br, payload); err != nil {
			return false, 0, nil, err
		}
		if masked {
			for i := range payload {
				payload[i] ^= maskKey[i%4]
			}
		}
	}
	return fin, opcode, payload, nil
}

func (c *Conn) writeFrame(opcode byte, payload []byte) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed {
		return io.ErrClosedPipe
	}
	return c.writeFrameLocked(opcode, payload)
}

func (c *Conn) writeFrameLocked(opcode byte, payload []byte) error {
	_ = c.conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	var hdr [14]byte
	n := 2
	hdr[0] = 0x80 | (opcode & 0x0F)

	maskBit := byte(0)
	if c.isClient {
		maskBit = 0x80
	}

	plen := len(payload)
	switch {
	case plen < 126:
		hdr[1] = maskBit | byte(plen)
	case plen <= 65535:
		hdr[1] = maskBit | 126
		binary.BigEndian.PutUint16(hdr[2:4], uint16(plen))
		n = 4
	default:
		hdr[1] = maskBit | 127
		binary.BigEndian.PutUint64(hdr[2:10], uint64(plen))
		n = 10
	}

	var maskKey [4]byte
	if c.isClient {
		_, _ = rand.Read(maskKey[:])
		copy(hdr[n:n+4], maskKey[:])
		n += 4
	}

	if _, err := c.bw.Write(hdr[:n]); err != nil {
		return err
	}
	if plen > 0 {
		if c.isClient {
			masked := make([]byte, plen)
			for i := range payload {
				masked[i] = payload[i] ^ maskKey[i%4]
			}
			if _, err := c.bw.Write(masked); err != nil {
				return err
			}
		} else {
			if _, err := c.bw.Write(payload); err != nil {
				return err
			}
		}
	}
	return c.bw.Flush()
}

func computeWSAccept(key string) string {
	h := sha1.Sum([]byte(key + wsGUID))
	return base64.StdEncoding.EncodeToString(h[:])
}

func headerContainsToken(headerVal, token string) bool {
	for _, part := range strings.Split(headerVal, ",") {
		if strings.EqualFold(strings.TrimSpace(part), token) {
			return true
		}
	}
	return false
}
