package rt

// WebSocket client for rip test (Requirement 21.7, design §4.13):
// WSCONNECT, WSCLIENTSEND, WSCLIENTRECEIVE and WSCLIENTCLOSE.
//
// Owned by task 11.2 (docs/phase9-11-tracks.md, track L). Start an
// httptest.Server over c.App().Handler() on first use and close it when
// the tests end. These raise ?HTTP ERROR outside rip test (testRun()).

// WSConnect implements WSCONNECT(path [, headers]) and returns a client id.
func WSConnect(c *Ctx, path string, rest ...Value) string {
	panic(notBuilt("WSCONNECT", "11.2")) // TODO(task 11.2)
}

// WSClientSend implements WSCLIENTSEND(client, value).
func WSClientSend(c *Ctx, client string, v Value) Value {
	panic(notBuilt("WSCLIENTSEND", "11.2")) // TODO(task 11.2)
}

// WSClientReceive implements WSCLIENTRECEIVE(client [, ms]): the next
// message, or NIL on close or timeout (default 2000 ms).
func WSClientReceive(c *Ctx, client string, rest ...Value) Value {
	panic(notBuilt("WSCLIENTRECEIVE", "11.2")) // TODO(task 11.2)
}

// WSClientClose implements WSCLIENTCLOSE(client).
func WSClientClose(c *Ctx, client string) Value {
	panic(notBuilt("WSCLIENTCLOSE", "11.2")) // TODO(task 11.2)
}
