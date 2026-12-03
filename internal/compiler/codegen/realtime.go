package codegen

import (
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/diag"
	"github.com/Emmanuelmelvin/rest-in-peace/internal/compiler/token"
)

// Streaming & realtime built-ins (Requirements 18–21, design §4.13), added
// by task 9.0. They are built-in functions only: no keywords, no grammar.
// They join the built-in table here, as REQUEST does in testing.go, so
// expr.go keeps its table; each rt function is filled in by its own track
// (docs/phase9-11-tracks.md).
var realtimeBuiltins = map[string]builtin{
	// SSE (rt/sse.go, task 9.1) and CONNECTED (rt/realtime.go).
	"SSESTART":  {fn: "rt.SSEStart", min: 0, max: 1, t: tAny, ctx: true},
	"SSESEND":   {fn: "rt.SSESend", min: 1, max: 3, t: tAny, ctx: true, args: []typ{tAny, tStr, tStr}},
	"SSEHOLD":   {fn: "rt.SSEHold", min: 0, max: 0, t: tAny, ctx: true},
	"CONNECTED": {fn: "rt.Connected", min: 0, max: 0, t: tBool, ctx: true},
	// Topics (rt/hub.go, task 9.2).
	"SUBSCRIBE":   {fn: "rt.Subscribe", min: 1, max: 1, t: tAny, ctx: true, args: []typ{tStr}},
	"UNSUBSCRIBE": {fn: "rt.Unsubscribe", min: 1, max: 1, t: tAny, ctx: true, args: []typ{tStr}},
	"PUBLISH":     {fn: "rt.Publish", min: 2, max: 3, t: tInt, ctx: true, args: []typ{tStr, tAny, tStr}},
	// rip test stream helpers (rt/expect_stream.go, task 9.3).
	"SSEEVENTS":     {fn: "rt.SSEEvents", min: 1, max: 1, t: tAny, args: []typ{tStr}},
	"STREAMREQUEST": {fn: "rt.DoStreamRequest", min: 3, max: 5, t: tAny, ctx: true, args: []typ{tStr, tStr}},
	// Streamed responses (rt/stream.go, task 10.1).
	"STREAMSTART": {fn: "rt.StreamStart", min: 0, max: 2, t: tAny, ctx: true},
	"STREAMWRITE": {fn: "rt.StreamWrite", min: 1, max: 1, t: tAny, ctx: true},
	"STREAMLINE":  {fn: "rt.StreamLine", min: 1, max: 1, t: tAny, ctx: true},
	// Outbound streams (rt/fetchstream.go, task 10.2).
	"FETCHOPEN":  {fn: "rt.FetchOpen", min: 1, max: 2, t: tAny, ctx: true, args: []typ{tStr}},
	"FETCHNEXT":  {fn: "rt.FetchNext", min: 1, max: 1, t: tAny, ctx: true, args: []typ{tStr}},
	"FETCHCLOSE": {fn: "rt.FetchClose", min: 1, max: 1, t: tAny, ctx: true, args: []typ{tStr}},
	// WebSockets (rt/ws.go, task 11.1).
	"WSACCEPT":  {fn: "rt.WSAccept", min: 0, max: 1, t: tStr, ctx: true},
	"WSRECEIVE": {fn: "rt.WSReceive", min: 0, max: 0, t: tAny, ctx: true},
	"WSSEND":    {fn: "rt.WSSend", min: 1, max: 2, t: tBool, ctx: true, args: []typ{tAny, tStr}},
	"WSCLOSE":   {fn: "rt.WSClose", min: 0, max: 2, t: tAny, ctx: true, args: []typ{tInt, tStr}},
	"WSID":      {fn: "rt.WSID", min: 0, max: 0, t: tStr, ctx: true},
	// rip test WebSocket client (rt/expect_ws.go, task 11.2).
	"WSCONNECT":       {fn: "rt.WSConnect", min: 1, max: 2, t: tStr, ctx: true, args: []typ{tStr}},
	"WSCLIENTSEND":    {fn: "rt.WSClientSend", min: 2, max: 2, t: tAny, ctx: true, args: []typ{tStr}},
	"WSCLIENTRECEIVE": {fn: "rt.WSClientReceive", min: 1, max: 2, t: tAny, ctx: true, args: []typ{tStr}},
	"WSCLIENTCLOSE":   {fn: "rt.WSClientClose", min: 1, max: 1, t: tAny, ctx: true, args: []typ{tStr}},
}

func init() {
	for name, b := range realtimeBuiltins {
		builtins[name] = b
	}
}

// classicRealtime reports, as a compile error, a realtime built-in used in
// classic mode (Requirement 21.4): classic handlers run one at a time, so a
// long-lived stream would block the whole program. call in expr.go asks it
// before compiling a built-in call.
func (g *gen) classicRealtime(at token.Pos, name string) bool {
	if g.file.Mode != token.Classic {
		return false
	}
	if _, ok := realtimeBuiltins[name]; !ok {
		return false
	}
	g.errorf(at, diag.Syntax, "%s only works in structured mode; remove the line numbers to use it", name)
	return true
}
