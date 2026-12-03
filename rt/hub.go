package rt

// Topics, the stream registry, stream limits and shutdown (Requirement 21,
// design §4.13): SUBSCRIBE, UNSUBSCRIBE, PUBLISH, acquireStreamSlot,
// registerConn and App.closeStreams.
//
// Owned by task 9.2 (docs/phase9-11-tracks.md, track B). The hook bodies
// below are working no-ops so that the other tracks run before 9.2 lands.

// Subscribe implements SUBSCRIBE(topic) (Requirement 21.1). On an SSE route
// that has not started streaming, it starts the stream.
func Subscribe(c *Ctx, topic string) Value {
	c.requireHandler("SUBSCRIBE")
	panic(notBuilt("SUBSCRIBE", "9.2")) // TODO(task 9.2)
}

// Unsubscribe implements UNSUBSCRIBE(topic) (Requirement 21.1).
func Unsubscribe(c *Ctx, topic string) Value {
	c.requireHandler("UNSUBSCRIBE")
	panic(notBuilt("UNSUBSCRIBE", "9.2")) // TODO(task 9.2)
}

// Publish implements PUBLISH(topic, value [, event]) and returns how many
// subscribers it reached (Requirement 21.1). It works anywhere, including
// top-level code, EVERY and SPAWN, so it does not call requireHandler.
func Publish(c *Ctx, topic string, v Value, rest ...Value) int64 {
	panic(notBuilt("PUBLISH", "9.2")) // TODO(task 9.2)
}

// acquireStreamSlot takes one of the process's stream slots (Requirement
// 21.2): RIP_MAX_STREAMS (default 1000), or playgroundStreamLimit() when that
// is above 0. ok is false when none is free; beginStream then responds 503.
func acquireStreamSlot() (release func(), ok bool) {
	return func() {}, true // TODO(task 9.2)
}

// registerConn records an open stream so closeStreams can reach it, and
// returns the function that forgets it again (beginStream runs it when the
// stream ends). It should also unsubscribe the stream from every topic.
func registerConn(c *Ctx, s *stream) (unregister func()) {
	return func() {} // TODO(task 9.2)
}

// closeStreams calls s.shutdown() on every open stream. App.serveOn calls it
// as soon as shutdown starts, before srv.Shutdown (Requirement 21.5).
func (a *App) closeStreams() {
	// TODO(task 9.2)
}
