package rt

// Server-Sent Events (Requirement 18, design §4.13): SSESTART, SSESEND,
// SSEHOLD, the 15 s ": ping" heartbeat, the SSE subscriber for topics, and
// the error event sent when a handler fails after the stream started.
//
// Owned by task 9.1 (docs/phase9-11-tracks.md, track A). Start the stream
// with c.beginStream("SSESEND", streamSSE, 200, headers) and write with
// s.Write, which serializes and flushes. Set s.Sub to the SSE subscriber so
// SUBSCRIBE and shutdown reach it.

// SSEStart implements SSESTART([options]) (Requirement 18.2).
func SSEStart(c *Ctx, opts ...Value) Value {
	c.requireHandler("SSESTART")
	panic(notBuilt("SSESTART", "9.1")) // TODO(task 9.1)
}

// SSESend implements SSESEND(data [, event [, id]]) (Requirement 18.1).
// event and id arrive as Go strings when given.
func SSESend(c *Ctx, data Value, rest ...Value) Value {
	c.requireHandler("SSESEND")
	panic(notBuilt("SSESEND", "9.1")) // TODO(task 9.1)
}

// SSEHold implements SSEHOLD() (Requirement 18.3).
func SSEHold(c *Ctx) Value {
	c.requireHandler("SSEHOLD")
	panic(notBuilt("SSEHOLD", "9.1")) // TODO(task 9.1)
}

// sseWriteError sends event: error with {"error": "INTERNAL ERROR",
// "requestId": requestID} when a handler fails after its SSE stream started
// (Requirement 21.3). finishStream calls it; the stream ends right after.
func sseWriteError(c *Ctx, s *stream, requestID string) {
	// TODO(task 9.1)
}
