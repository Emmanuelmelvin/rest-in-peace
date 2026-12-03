package rt

// Streamed responses (Requirement 19.1–19.4, design §4.13): STREAMSTART,
// STREAMWRITE and STREAMLINE.
//
// Owned by task 10.1 (docs/phase9-11-tracks.md, track G). Start with
// c.beginStream("STREAMWRITE", streamChunked, status, headers); beginStream
// already rejects mixing with SSE. An error after the start aborts the
// response (finishStream).

// StreamStart implements STREAMSTART([status [, headers]]) (Requirement 19.1).
func StreamStart(c *Ctx, rest ...Value) Value {
	c.requireHandler("STREAMSTART")
	panic(notBuilt("STREAMSTART", "10.1")) // TODO(task 10.1)
}

// StreamWrite implements STREAMWRITE(value) (Requirement 19.2).
func StreamWrite(c *Ctx, v Value) Value {
	c.requireHandler("STREAMWRITE")
	panic(notBuilt("STREAMWRITE", "10.1")) // TODO(task 10.1)
}

// StreamLine implements STREAMLINE(value): one line of NDJSON (Requirement 19.3).
func StreamLine(c *Ctx, v Value) Value {
	c.requireHandler("STREAMLINE")
	panic(notBuilt("STREAMLINE", "10.1")) // TODO(task 10.1)
}
