package server

import (
	"context"
	"net/http"

	"github.com/Boulea7/netsight-mr/bridge/internal/wsclient"
)

// WSConn aliases the shared pure-Go RFC 6455 WebSocket connection.
type WSConn = wsclient.Conn

// UpgradeWS performs an RFC 6455 WebSocket server handshake over an http.ResponseWriter.
func UpgradeWS(w http.ResponseWriter, r *http.Request) (*WSConn, error) {
	return wsclient.Upgrade(w, r)
}

// DialWS opens a pure-Go RFC 6455 WebSocket client connection (ws:// or wss://).
func DialWS(ctx context.Context, rawURL string, headers http.Header) (*WSConn, error) {
	return wsclient.Dial(ctx, rawURL, &wsclient.DialOptions{Headers: headers})
}
