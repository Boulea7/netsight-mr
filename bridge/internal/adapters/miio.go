package adapters

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Boulea7/netsight-mr/bridge/internal/store"
)

const (
	miioDefaultPort = 54321
	miioMagic       = uint16(0x2131)
	miioHeaderLen   = 32
)

// MiIOHelloPacket is the canonical 32-byte miIO discovery/handshake datagram.
var MiIOHelloPacket = []byte{
	0x21, 0x31, 0x00, 0x20,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
	0xff, 0xff, 0xff, 0xff,
}

// MiIOAdapter implements the real Xiaomi / 米家 local miIO UDP 54321 protocol
// (32-byte header, MD5 key/IV derivation, AES-128-CBC PKCS#7, MD5 checksum, MIoT-Spec-V2 RPC)
// plus automatic delegation to Home Assistant `ha_xiaomi_home` entities.
type MiIOAdapter struct {
	store      *store.Store
	haFallback *HomeAssistantAdapter
	rpcID      atomic.Int64

	mu    sync.RWMutex
	stamps map[string]miioClock // ip -> device ID + clock offset
}

type miioClock struct {
	did     uint32
	stamp   uint32
	savedAt time.Time
}

// NewMiIOAdapter constructs a real Mi Home miIO adapter.
func NewMiIOAdapter(st *store.Store, ha *HomeAssistantAdapter) *MiIOAdapter {
	return &MiIOAdapter{
		store:      st,
		haFallback: ha,
		stamps:     make(map[string]miioClock),
	}
}

func (a *MiIOAdapter) Name() string        { return "miio" }
func (a *MiIOAdapter) Protocols() []string { return []string{"miio", "xiaomi"} }

func (a *MiIOAdapter) Status() AdapterStatus {
	cnt := 0
	if a.store != nil {
		cnt = len(a.store.Credentials().MiIODevices)
	}
	return AdapterStatus{
		Name:        a.Name(),
		Configured:  cnt > 0,
		Connected:   cnt > 0,
		DeviceCount: cnt,
	}
}

// DeriveMiIOKeyIV computes AES-128 key = MD5(token) and IV = MD5(key || token) per miIO spec.
func DeriveMiIOKeyIV(token []byte) (key, iv []byte, err error) {
	if len(token) != 16 {
		return nil, nil, fmt.Errorf("miio token must be 16 bytes (32 hex chars), got %d bytes", len(token))
	}
	kSum := md5.Sum(token)
	key = kSum[:]
	ivInput := make([]byte, 0, 32)
	ivInput = append(ivInput, key...)
	ivInput = append(ivInput, token...)
	ivSum := md5.Sum(ivInput)
	iv = ivSum[:]
	return key, iv, nil
}

// EncodeMiIOPacket builds a complete miIO binary packet with 32-byte header,
// AES-128-CBC encrypted JSON payload, and MD5(header[0:16] || token || ciphertext) checksum.
func EncodeMiIOPacket(did, stamp uint32, token, plaintext []byte) ([]byte, error) {
	key, iv, err := DeriveMiIOKeyIV(token)
	if err != nil {
		return nil, err
	}
	padded := pkcs7Pad(plaintext, aes.BlockSize)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	ciphertext := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ciphertext, padded)

	totalLen := miioHeaderLen + len(ciphertext)
	if totalLen > 0xFFFF {
		return nil, errors.New("miio payload too large")
	}

	pkt := make([]byte, totalLen)
	binary.BigEndian.PutUint16(pkt[0:2], miioMagic)
	binary.BigEndian.PutUint16(pkt[2:4], uint16(totalLen))
	binary.BigEndian.PutUint32(pkt[4:8], 0)
	binary.BigEndian.PutUint32(pkt[8:12], did)
	binary.BigEndian.PutUint32(pkt[12:16], stamp)
	copy(pkt[32:], ciphertext)

	// Checksum = MD5(header[0:16] || token || ciphertext)
	h := md5.New()
	h.Write(pkt[0:16])
	h.Write(token)
	h.Write(ciphertext)
	copy(pkt[16:32], h.Sum(nil))
	return pkt, nil
}

// DecodeMiIOPacket verifies magic, length, and MD5 checksum, then decrypts the AES-128-CBC payload.
func DecodeMiIOPacket(pkt, token []byte) (did, stamp uint32, plaintext []byte, err error) {
	if len(pkt) < miioHeaderLen {
		return 0, 0, nil, fmt.Errorf("miio packet too short (%d bytes)", len(pkt))
	}
	magic := binary.BigEndian.Uint16(pkt[0:2])
	if magic != miioMagic {
		return 0, 0, nil, fmt.Errorf("invalid miio magic 0x%04x", magic)
	}
	declaredLen := int(binary.BigEndian.Uint16(pkt[2:4]))
	if declaredLen < miioHeaderLen || declaredLen > len(pkt) {
		return 0, 0, nil, fmt.Errorf("invalid miio length %d (packet %d)", declaredLen, len(pkt))
	}
	did = binary.BigEndian.Uint32(pkt[8:12])
	stamp = binary.BigEndian.Uint32(pkt[12:16])
	ciphertext := pkt[miioHeaderLen:declaredLen]
	if len(ciphertext) == 0 {
		// Hello response has no payload
		return did, stamp, nil, nil
	}
	if len(token) != 16 {
		return did, stamp, nil, errors.New("16-byte miio token required to decrypt payload")
	}

	h := md5.New()
	h.Write(pkt[0:16])
	h.Write(token)
	h.Write(ciphertext)
	expectedChecksum := h.Sum(nil)
	if !bytes.Equal(pkt[16:32], expectedChecksum) {
		return did, stamp, nil, errors.New("miio MD5 checksum mismatch (wrong token?)")
	}

	key, iv, err := DeriveMiIOKeyIV(token)
	if err != nil {
		return did, stamp, nil, err
	}
	if len(ciphertext)%aes.BlockSize != 0 {
		return did, stamp, nil, errors.New("miio ciphertext not aligned to AES block size")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return did, stamp, nil, err
	}
	plainPadded := make([]byte, len(ciphertext))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plainPadded, ciphertext)
	plain, err := pkcs7Unpad(plainPadded, aes.BlockSize)
	if err != nil {
		return did, stamp, nil, fmt.Errorf("miio PKCS7 unpad: %w", err)
	}
	// Xiaomi firmware often appends trailing NUL bytes
	plain = bytes.TrimRight(plain, "\x00")
	return did, stamp, plain, nil
}

// ProbeAndInfo runs the real UDP 54321 Hello handshake followed by an encrypted `miIO.info` RPC.
func (a *MiIOAdapter) ProbeAndInfo(ctx context.Context, ip string, port int, tokenHex string) (did uint32, model string, rawResp map[string]any, err error) {
	if port <= 0 {
		port = miioDefaultPort
	}
	tokenBytes, err := hex.DecodeString(strings.TrimSpace(tokenHex))
	if err != nil || len(tokenBytes) != 16 {
		return 0, "", nil, errors.New("miio token must be 32 hexadecimal characters")
	}
	resp, gotDID, err := a.callRPC(ctx, ip, port, tokenBytes, "miIO.info", []any{})
	if err != nil {
		return 0, "", nil, err
	}
	if resMap, ok := resp["result"].(map[string]any); ok {
		model, _ = resMap["model"].(string)
	}
	return gotDID, model, resp, nil
}

// Execute runs real MIoT-Spec-V2 RPC calls (`miIO.info`, `get_properties`, `set_properties`, `action`)
// over local UDP 54321, or delegates to `ha_xiaomi_home` when targeting a Home Assistant Xiaomi entity.
func (a *MiIOAdapter) Execute(ctx context.Context, target DeviceTarget, action string, params map[string]any) (*ActionResult, error) {
	if a.haFallback != nil && strings.Contains(target.EntityID, ".") {
		return a.haFallback.Execute(ctx, target, action, params)
	}

	cred, ok := a.lookupCred(target)
	if !ok {
		return nil, fmt.Errorf("miIO device %q is not paired (configure 32-hex local token or Home Assistant Xiaomi Home)", target.Name)
	}
	tokenBytes, err := hex.DecodeString(strings.TrimSpace(cred.Token))
	if err != nil || len(tokenBytes) != 16 {
		return nil, errors.New("stored miio token is invalid")
	}
	port := target.Port
	if port <= 0 {
		port = miioDefaultPort
	}

	var method string
	var rpcParams any
	switch action {
	case "info", "miio-info":
		method = "miIO.info"
		rpcParams = []any{}
	case "get_properties", "miio-get-prop":
		method = "get_properties"
		siid := intParam(params, "siid", 2)
		piid := intParam(params, "piid", 1)
		rpcParams = []map[string]any{{"did": fmt.Sprintf("%d", cred.DID), "siid": siid, "piid": piid}}
	case "set_properties", "miio-set-prop":
		method = "set_properties"
		siid := intParam(params, "siid", 2)
		piid := intParam(params, "piid", 1)
		val, hasVal := params["value"]
		if !hasVal {
			val = true
		}
		rpcParams = []map[string]any{{"did": fmt.Sprintf("%d", cred.DID), "siid": siid, "piid": piid, "value": val}}
	case "action":
		method = "action"
		siid := intParam(params, "siid", 2)
		aiid := intParam(params, "aiid", 1)
		inArgs, _ := params["in"].([]any)
		if inArgs == nil {
			inArgs = []any{}
		}
		rpcParams = map[string]any{"did": fmt.Sprintf("%d", cred.DID), "siid": siid, "aiid": aiid, "in": inArgs}
	default:
		method = action
		rpcParams = params
	}

	resp, _, err := a.callRPC(ctx, cred.IP, port, tokenBytes, method, rpcParams)
	if err != nil {
		return nil, err
	}
	pretty, _ := json.Marshal(resp["result"])
	return &ActionResult{
		Output: fmt.Sprintf("miIO %s -> %s", method, string(pretty)),
		State:  map[string]any{"last_method": method, "result": resp["result"]},
	}, nil
}

func (a *MiIOAdapter) callRPC(ctx context.Context, ip string, port int, token []byte, method string, params any) (map[string]any, uint32, error) {
	addr := net.JoinHostPort(ip, fmt.Sprintf("%d", port))
	d := net.Dialer{Timeout: 3 * time.Second}
	conn, err := d.DialContext(ctx, "udp4", addr)
	if err != nil {
		return nil, 0, fmt.Errorf("miio dial %s: %w", addr, err)
	}
	defer conn.Close()

	// Step 1: Hello handshake to get device ID and device clock stamp
	_ = conn.SetDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Write(MiIOHelloPacket); err != nil {
		return nil, 0, fmt.Errorf("miio hello write: %w", err)
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, 0, fmt.Errorf("miio hello read from %s: %w", addr, err)
	}
	did, stamp, _, err := DecodeMiIOPacket(buf[:n], nil)
	if err != nil {
		return nil, 0, fmt.Errorf("miio hello decode: %w", err)
	}
	a.mu.Lock()
	a.stamps[ip] = miioClock{did: did, stamp: stamp, savedAt: time.Now()}
	a.mu.Unlock()

	// Step 2: Encrypted JSON-RPC call
	reqObj := map[string]any{
		"id":     a.rpcID.Add(1),
		"method": method,
		"params": params,
	}
	reqBytes, err := json.Marshal(reqObj)
	if err != nil {
		return nil, did, err
	}
	pkt, err := EncodeMiIOPacket(did, stamp+1, token, reqBytes)
	if err != nil {
		return nil, did, err
	}
	_ = conn.SetDeadline(time.Now().Add(4 * time.Second))
	if _, err := conn.Write(pkt); err != nil {
		return nil, did, fmt.Errorf("miio rpc write: %w", err)
	}
	rn, err := conn.Read(buf)
	if err != nil {
		return nil, did, fmt.Errorf("miio rpc read: %w", err)
	}
	_, _, plain, err := DecodeMiIOPacket(buf[:rn], token)
	if err != nil {
		return nil, did, err
	}
	var out map[string]any
	if err := json.Unmarshal(plain, &out); err != nil {
		return nil, did, fmt.Errorf("miio decode json %q: %w", string(plain), err)
	}
	if errObj, hasErr := out["error"]; hasErr && errObj != nil {
		return nil, did, fmt.Errorf("miio device error: %v", errObj)
	}
	return out, did, nil
}

func (a *MiIOAdapter) lookupCred(target DeviceTarget) (store.MiIODeviceCreds, bool) {
	if a.store == nil {
		return store.MiIODeviceCreds{}, false
	}
	for _, d := range a.store.Credentials().MiIODevices {
		if d.ID == target.ID || (target.IP != "" && d.IP == target.IP) {
			return d, true
		}
	}
	return store.MiIODeviceCreds{}, false
}

func pkcs7Pad(data []byte, blockSize int) []byte {
	pad := blockSize - (len(data) % blockSize)
	out := make([]byte, len(data)+pad)
	copy(out, data)
	for i := len(data); i < len(out); i++ {
		out[i] = byte(pad)
	}
	return out
}

func pkcs7Unpad(data []byte, blockSize int) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, errors.New("invalid padded length")
	}
	pad := int(data[len(data)-1])
	if pad <= 0 || pad > blockSize || pad > len(data) {
		return nil, errors.New("invalid padding byte")
	}
	for i := len(data) - pad; i < len(data); i++ {
		if int(data[i]) != pad {
			return nil, errors.New("corrupted padding bytes")
		}
	}
	return data[:len(data)-pad], nil
}
