package rt

// WebSockets (Requirement 20, design §4.13): WSACCEPT, WSRECEIVE, WSSEND,
// WSCLOSE, WSID, the per-connection writer, the ping loop and the WebSocket
// subscriber for topics.
//
// Owned by task 11.1 (docs/phase9-11-tracks.md, track K). Check the upgrade
// and the origin (wsAcceptOptions in ws_policy.go) before
// c.beginStream("WSACCEPT", streamWS, 101, nil), so a rejection can still
// RESPOND; then websocket.Accept(c.w, c.r, opts), keep the connection in
// s.State, set s.Sub, and close with 1000 from s.OnEnd.

// WSAccept implements WSACCEPT([options]) and returns the connection id
// (Requirement 20.1).
func WSAccept(c *Ctx, opts ...Value) string {
	c.requireHandler("WSACCEPT")
	panic(notBuilt("WSACCEPT", "11.1")) // TODO(task 11.1)
}

// WSReceive implements WSRECEIVE(): the next text message, or NIL once the
// connection has closed (Requirement 20.2).
func WSReceive(c *Ctx) Value {
	c.requireHandler("WSRECEIVE")
	panic(notBuilt("WSRECEIVE", "11.1")) // TODO(task 11.1)
}

// WSSend implements WSSEND(value [, connId]) (Requirement 20.3). With a
// connId it works anywhere, so only the form without one needs a handler.
func WSSend(c *Ctx, v Value, rest ...Value) bool {
	panic(notBuilt("WSSEND", "11.1")) // TODO(task 11.1)
}

// WSClose implements WSCLOSE([code [, reason]]) (Requirement 20.4).
func WSClose(c *Ctx, rest ...Value) Value {
	c.requireHandler("WSCLOSE")
	panic(notBuilt("WSCLOSE", "11.1")) // TODO(task 11.1)
}

// WSID implements WSID(): the current connection's id (Requirement 20.4).
func WSID(c *Ctx) string {
	c.requireHandler("WSID")
	panic(notBuilt("WSID", "11.1")) // TODO(task 11.1)
}

// wsCloseError closes the connection with 1011 and no details when the
// handler fails after WSACCEPT (Requirement 20.7). finishStream calls it.
func wsCloseError(c *Ctx, s *stream) {
	// TODO(task 11.1)
}
