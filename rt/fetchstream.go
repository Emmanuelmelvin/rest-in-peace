package rt

// Outbound streams (Requirement 19.5, design §4.13): FETCHOPEN, FETCHNEXT and
// FETCHCLOSE.
//
// Owned by task 10.2 (docs/phase9-11-tracks.md, track H). Use the same
// transport as FETCH (the fetchDialer hook in fetch.go, which the playground
// points at the SSRF guard; read it, don't edit fetch.go), readSSE from
// sseparse.go for text/event-stream, and close what is still open when the
// request ends.

// FetchOpen implements FETCHOPEN(url [, options]) and returns
// {"status", "headers", "handle"}.
func FetchOpen(c *Ctx, url string, opts ...Value) Value {
	panic(notBuilt("FETCHOPEN", "10.2")) // TODO(task 10.2)
}

// FetchNext implements FETCHNEXT(handle): the next item, or NIL at the end.
func FetchNext(c *Ctx, handle string) Value {
	panic(notBuilt("FETCHNEXT", "10.2")) // TODO(task 10.2)
}

// FetchClose implements FETCHCLOSE(handle).
func FetchClose(c *Ctx, handle string) Value {
	panic(notBuilt("FETCHCLOSE", "10.2")) // TODO(task 10.2)
}
