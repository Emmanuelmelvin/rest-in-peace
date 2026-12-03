package rt

// Stream helpers for rip test (Requirement 21.7, design §4.13): SSEEVENTS
// and STREAMREQUEST.
//
// Owned by task 9.3 (docs/phase9-11-tracks.md, track C). SSEEVENTS uses
// readSSE from sseparse.go. STREAMREQUEST works like App.Request in
// expect.go (read it, don't edit it), with a context it cancels after ms.

// SSEEvents implements SSEEVENTS(text): an ARRAY of {"event", "data", "id"}.
func SSEEvents(text string) Value {
	panic(notBuilt("SSEEVENTS", "9.3")) // TODO(task 9.3)
}

// DoStreamRequest implements STREAMREQUEST(method, path, ms [, body
// [, headers]]) and returns {status, headers, body} like REQUEST.
func DoStreamRequest(c *Ctx, method, path string, ms Value, rest ...Value) Value {
	panic(notBuilt("STREAMREQUEST", "9.3")) // TODO(task 9.3)
}
