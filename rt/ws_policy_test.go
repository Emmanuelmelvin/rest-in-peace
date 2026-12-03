package rt

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// Tests for task 11.3 (Requirements 20.1, 20.5, 20.6). Names start with
// TestWSPolicy so `go test ./rt -run TestWSPolicy` runs only these.

func wsReq(host, origin string) *http.Request {
	r := httptest.NewRequest("GET", "http://"+host+"/ws", nil)
	r.Host = host
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	return r
}

func wsOpts(kv ...Value) *Map { return MapOf(kv...) }

func TestWSPolicyOrigins(t *testing.T) {
	tests := []struct {
		name    string
		host    string
		origin  string
		origins []string // nil means no "origins" option
		allowed bool
	}{
		{"no origin header (non-browser)", "api.test", "", nil, true},
		{"same host", "api.test", "https://api.test", nil, true},
		{"same host, different case", "api.test", "https://API.test", nil, true},
		{"same host with port", "localhost:8080", "http://localhost:8080", nil, true},
		{"cross origin by default", "api.test", "https://evil.test", nil, false},
		{"different port is cross origin", "localhost:8080", "http://localhost:9090", nil, false},
		{"exact origin allowed", "api.test", "https://app.example.com", []string{"https://app.example.com"}, true},
		{"wildcard subdomain allowed", "api.test", "https://app.example.com", []string{"https://*.example.com"}, true},
		{"scheme mismatch denied", "api.test", "http://app.example.com", []string{"https://*.example.com"}, false},
		{"apex not matched by subdomain wildcard", "api.test", "https://example.com", []string{"https://*.example.com"}, false},
		{"suffix trick denied", "api.test", "https://app.example.com.evil.test", []string{"https://*.example.com"}, false},
		{"host-only pattern", "api.test", "https://app.example.com", []string{"*.example.com"}, true},
		{"host-only pattern ignores scheme", "api.test", "http://app.example.com", []string{"*.example.com"}, true},
		{"second pattern matches", "api.test", "https://b.test", []string{"https://a.test", "https://b.test"}, true},
		{"empty origins list denies cross origin", "api.test", "https://b.test", []string{}, false},
		{"empty origins list still allows same host", "api.test", "https://api.test", []string{}, true},
		{"null origin denied", "api.test", "null", nil, false},
		{"unparsable origin denied", "api.test", "ht!tp://%zz", nil, false},
		{"origin without host denied", "api.test", "https://", nil, false},
		{"bad pattern denies", "api.test", "https://b.test", []string{"https://[b.test"}, false},
		{"case-insensitive pattern", "api.test", "https://APP.Example.com", []string{"https://*.example.com"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var opts Value
			if tc.origins != nil {
				items := make([]Value, len(tc.origins))
				for i, o := range tc.origins {
					items[i] = o
				}
				opts = wsOpts("origins", ArrayOf(items...))
			}
			got, err := wsAcceptOptions(wsReq(tc.host, tc.origin), opts)
			if tc.allowed {
				if err != nil || got == nil {
					t.Fatalf("want allowed, got opts=%v err=%v", got, err)
				}
				return
			}
			if err == nil {
				t.Fatalf("want origin denied, got opts=%+v", got)
			}
		})
	}
}

func TestWSPolicyMalformedOriginsFailClosed(t *testing.T) {
	for _, bad := range []Value{"https://a.test", int64(1), true, nil, wsOpts()} {
		_, err := wsAcceptOptions(wsReq("api.test", "https://a.test"), wsOpts("origins", bad))
		if err == nil {
			t.Errorf("origins=%#v: cross origin should be denied", bad)
		}
	}
	// Non-string items are skipped, string items still count.
	_, err := wsAcceptOptions(wsReq("api.test", "https://a.test"),
		wsOpts("origins", ArrayOf(int64(7), "https://a.test")))
	if err != nil {
		t.Errorf("valid item next to a bad one should still match: %v", err)
	}
}

func TestWSPolicyNonMapOptionsUseDefaults(t *testing.T) {
	for _, o := range []Value{nil, "x", int64(3), NewMap(), ArrayOf()} {
		if _, err := wsAcceptOptions(wsReq("api.test", "https://api.test"), o); err != nil {
			t.Errorf("opts=%#v: same host should be allowed: %v", o, err)
		}
		if _, err := wsAcceptOptions(wsReq("api.test", "https://evil.test"), o); err == nil {
			t.Errorf("opts=%#v: cross origin should be denied", o)
		}
	}
}

func TestWSPolicyProtocols(t *testing.T) {
	got, err := wsAcceptOptions(wsReq("api.test", ""),
		wsOpts("protocols", ArrayOf("chat.v2", int64(1), "chat.v1")))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"chat.v2", "chat.v1"}
	if len(got.Subprotocols) != len(want) {
		t.Fatalf("Subprotocols = %v, want %v", got.Subprotocols, want)
	}
	for i := range want {
		if got.Subprotocols[i] != want[i] {
			t.Fatalf("Subprotocols = %v, want %v", got.Subprotocols, want)
		}
	}

	got, err = wsAcceptOptions(wsReq("api.test", ""), nil)
	if err != nil || len(got.Subprotocols) != 0 {
		t.Fatalf("no options: Subprotocols = %v err=%v", got.Subprotocols, err)
	}
}

func TestWSPolicyOriginCheckIsOurs(t *testing.T) {
	// A cross-origin request that "origins" allows must not be rejected again
	// by the library, so the library's own check is switched off once ours ran.
	got, err := wsAcceptOptions(wsReq("api.test", "https://app.example.com"),
		wsOpts("origins", ArrayOf("https://app.example.com")))
	if err != nil {
		t.Fatal(err)
	}
	if !got.InsecureSkipVerify {
		t.Error("allowed cross-origin request would still fail the library's origin check")
	}
}

func TestWSPolicyMaxMessageBytes(t *testing.T) {
	tests := []struct {
		env  string
		set  bool
		want int64
	}{
		{"", false, 64 << 10},
		{"1024", true, 1024},
		{" 2048 ", true, 2048},
		{"0", true, 64 << 10},
		{"-5", true, 64 << 10},
		{"abc", true, 64 << 10},
		{"", true, 64 << 10},
		{"1048576", true, 1 << 20},
	}
	for _, tc := range tests {
		if tc.set {
			t.Setenv("RIP_WS_MAX_MESSAGE_BYTES", tc.env)
		} else {
			t.Setenv("RIP_WS_MAX_MESSAGE_BYTES", "")
		}
		if got := wsMaxMessageBytes(); got != tc.want {
			t.Errorf("env=%q set=%v: got %d, want %d", tc.env, tc.set, got, tc.want)
		}
	}
}

func TestWSPolicyKeepaliveDefaults(t *testing.T) {
	interval, timeout := wsKeepalive()
	if interval != 30*time.Second || timeout != 30*time.Second {
		t.Fatalf("wsKeepalive() = %v, %v; want 30s, 30s", interval, timeout)
	}
}

func TestWSPolicyKeepaliveOverride(t *testing.T) {
	oldI, oldT := wsPingInterval, wsPongTimeout
	t.Cleanup(func() { wsPingInterval, wsPongTimeout = oldI, oldT })
	wsPingInterval, wsPongTimeout = 50*time.Millisecond, 20*time.Millisecond
	interval, timeout := wsKeepalive()
	if interval != 50*time.Millisecond || timeout != 20*time.Millisecond {
		t.Fatalf("wsKeepalive() = %v, %v", interval, timeout)
	}
}
