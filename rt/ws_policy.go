package rt

import (
	"net/http"
	"time"

	"github.com/coder/websocket"
)

// WebSocket policy (Requirements 20.1, 20.5, 20.6, design §4.13): which
// origins and subprotocols WSACCEPT allows, the message size cap and the
// keepalive timings. ws.go asks these functions and holds no policy itself.
//
// Owned by task 11.3 (docs/phase9-11-tracks.md, track M). The bodies below
// return the spec's defaults so that ws.go works before 11.3 lands.

// wsAcceptOptions turns WSACCEPT's options MAP ({"origins": [...],
// "protocols": [...]}, or nil) into accept options for r. An error means
// the origin is not allowed; WSAccept then responds 403
// {"error": "ORIGIN NOT ALLOWED"}.
func wsAcceptOptions(r *http.Request, opts Value) (*websocket.AcceptOptions, error) {
	// TODO(task 11.3): parse opts and match origins; the library's default
	// (nil OriginPatterns) already allows only same-host browser origins.
	return &websocket.AcceptOptions{}, nil
}

// wsMaxMessageBytes is the message cap: RIP_WS_MAX_MESSAGE_BYTES, default 64 KB.
func wsMaxMessageBytes() int64 {
	return 64 << 10 // TODO(task 11.3): read RIP_WS_MAX_MESSAGE_BYTES
}

// wsKeepalive is how often to ping and how long to wait for the pong.
func wsKeepalive() (interval, timeout time.Duration) {
	return 30 * time.Second, 30 * time.Second
}
