package rt

import (
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
)

// WebSocket policy (Requirements 20.1, 20.5, 20.6, design §4.13): which
// origins and subprotocols WSACCEPT allows, the message size cap and the
// keepalive timings. ws.go asks these functions and holds no policy itself.
//
// Owned by task 11.3 (docs/phase9-11-tracks.md, track M).

// WSMaxMessageEnv names the environment variable that changes the WebSocket
// message cap, in bytes (Requirement 20.5).
const WSMaxMessageEnv = "RIP_WS_MAX_MESSAGE_BYTES"

// DefaultWSMaxMessage is the WebSocket message cap when the variable is unset.
const DefaultWSMaxMessage = 64 << 10

// Keepalive timings (Requirement 20.6). They are variables only so that tests
// in this package can shorten them; nothing in a program changes them.
var (
	wsPingInterval = 30 * time.Second
	wsPongTimeout  = 30 * time.Second
)

// wsAcceptOptions turns WSACCEPT's options MAP ({"origins": [...],
// "protocols": [...]}, or nil) into accept options for r. An error means
// the origin is not allowed; WSAccept then responds 403
// {"error": "ORIGIN NOT ALLOWED"}.
//
// Rules (Requirement 20.1):
//   - A request without an Origin header is not from a browser and is allowed.
//   - An Origin on the same host as the request (case-insensitive, port
//     included) is allowed.
//   - Any other Origin must match a pattern in "origins". A pattern with a
//     scheme ("https://*.example.com") is matched against scheme://host. A
//     pattern without one ("*.example.com") is matched against the host only.
//     "*" does not cross a "/", and matching ignores case.
//   - Anything that is not a list of strings in "origins" allows nothing, so
//     a typo never opens the socket to every site. Non-string items are skipped.
//   - A malformed, empty or "null" Origin is denied.
//
// The origin check is done here, so the library's own check is switched off
// once this one has passed. Subprotocols come from "protocols"; non-string
// items are skipped. Options that are not a MAP are treated as no options.
func wsAcceptOptions(r *http.Request, opts Value) (*websocket.AcceptOptions, error) {
	var origins, protocols Value
	if m, ok := opts.(*Map); ok && m != nil {
		origins, _ = m.Get("origins")
		protocols, _ = m.Get("protocols")
	}
	if !wsOriginAllowed(r, stringItems(origins)) {
		return nil, errOriginNotAllowed
	}
	return &websocket.AcceptOptions{
		Subprotocols:       stringItems(protocols),
		InsecureSkipVerify: true, // origin already checked above
	}, nil
}

// errOriginNotAllowed is returned by wsAcceptOptions; WSAccept turns any error
// from it into the 403 response.
var errOriginNotAllowed = &wsPolicyError{"ORIGIN NOT ALLOWED"}

type wsPolicyError struct{ msg string }

func (e *wsPolicyError) Error() string { return e.msg }

// stringItems returns the string items of v when it is an ARRAY, else nil.
func stringItems(v Value) []string {
	a, ok := v.(*Array)
	if !ok || a == nil {
		return nil
	}
	var out []string
	for _, it := range a.Items {
		if s, ok := it.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func wsOriginAllowed(r *http.Request, patterns []string) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || u.Scheme == "" {
		return false
	}
	if strings.EqualFold(u.Host, r.Host) {
		return true
	}
	host := strings.ToLower(u.Host)
	full := strings.ToLower(u.Scheme) + "://" + host
	for _, p := range patterns {
		p = strings.ToLower(strings.TrimSpace(p))
		target := host
		if strings.Contains(p, "://") {
			target = full
		}
		if ok, err := path.Match(p, target); err == nil && ok {
			return true
		}
	}
	return false
}

// wsMaxMessageBytes is the message cap: RIP_WS_MAX_MESSAGE_BYTES, default 64 KB.
// A value that is not a positive integer is ignored.
func wsMaxMessageBytes() int64 {
	if v, ok := os.LookupEnv(WSMaxMessageEnv); ok {
		if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
			return n
		}
	}
	return DefaultWSMaxMessage
}

// wsKeepalive is how often to ping and how long to wait for the pong.
func wsKeepalive() (interval, timeout time.Duration) {
	return wsPingInterval, wsPongTimeout
}
