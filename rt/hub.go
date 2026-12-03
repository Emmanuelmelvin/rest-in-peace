package rt

import (
	"os"
	"strconv"
	"strings"
	"sync"
)

// Topics, the stream registry, stream limits and shutdown (Requirement 21,
// design §4.13): SUBSCRIBE, UNSUBSCRIBE, PUBLISH, acquireStreamSlot,
// registerConn and App.closeStreams.
//
// Owned by task 9.2 (docs/phase9-11-tracks.md, track B).

// MaxStreamsEnv sets how many streams one process may have open.
const MaxStreamsEnv = "RIP_MAX_STREAMS"

// DefaultMaxStreams is the limit when RIP_MAX_STREAMS is unset or invalid.
const DefaultMaxStreams = 1000

// hub is the process-wide topic table.
type hub struct {
	mu     sync.RWMutex
	topics map[string]map[subscriber]struct{}
	byConn map[subscriber]map[string]struct{} // reverse index, for unsubscribe-all
}

var topicHub = &hub{
	topics: map[string]map[subscriber]struct{}{},
	byConn: map[subscriber]map[string]struct{}{},
}

func (h *hub) add(topic string, sub subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	set := h.topics[topic]
	if set == nil {
		set = map[subscriber]struct{}{}
		h.topics[topic] = set
	}
	set[sub] = struct{}{}
	mine := h.byConn[sub]
	if mine == nil {
		mine = map[string]struct{}{}
		h.byConn[sub] = mine
	}
	mine[topic] = struct{}{}
}

func (h *hub) remove(topic string, sub subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(topic, sub)
}

func (h *hub) removeLocked(topic string, sub subscriber) {
	if set := h.topics[topic]; set != nil {
		delete(set, sub)
		if len(set) == 0 {
			delete(h.topics, topic)
		}
	}
	if mine := h.byConn[sub]; mine != nil {
		delete(mine, topic)
		if len(mine) == 0 {
			delete(h.byConn, sub)
		}
	}
}

func (h *hub) removeAll(sub subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for topic := range h.byConn[sub] {
		h.removeLocked(topic, sub)
	}
}

// snapshot copies a topic's subscribers so delivery runs outside the lock.
func (h *hub) snapshot(topic string) []subscriber {
	h.mu.RLock()
	defer h.mu.RUnlock()
	set := h.topics[topic]
	if len(set) == 0 {
		return nil
	}
	out := make([]subscriber, 0, len(set))
	for s := range set {
		out = append(out, s)
	}
	return out
}

// connSubscriber returns the current stream's subscriber, starting an SSE
// stream first when subscribe is true and none has started.
func connSubscriber(c *Ctx, name string, start bool) subscriber {
	s := c.currentStream()
	if s == nil && start {
		SSEStart(c)
		s = c.currentStream()
	}
	if s == nil || s.Sub == nil {
		panic(Errorf(KindHTTP, "%s needs an SSE stream or a WebSocket: call SSESTART or WSACCEPT first (a streamed response has no topics)", name))
	}
	return s.Sub
}

// Subscribe implements SUBSCRIBE(topic) (Requirement 21.1). On an SSE route
// that has not started streaming, it starts the stream.
func Subscribe(c *Ctx, topic string) Value {
	c.requireHandler("SUBSCRIBE")
	topicHub.add(topic, connSubscriber(c, "SUBSCRIBE", true))
	return nil
}

// Unsubscribe implements UNSUBSCRIBE(topic) (Requirement 21.1).
func Unsubscribe(c *Ctx, topic string) Value {
	c.requireHandler("UNSUBSCRIBE")
	topicHub.remove(topic, connSubscriber(c, "UNSUBSCRIBE", false))
	return nil
}

// Publish implements PUBLISH(topic, value [, event]) and returns how many
// subscribers it reached. It works anywhere, including top-level code, EVERY
// and SPAWN, so it does not call requireHandler.
//
// Delivery never blocks: each subscriber has its own bounded queue. One whose
// queue is full is removed from every topic and closed with 1008 in its own
// goroutine, so it cannot slow down anyone else (Requirement 21.1).
func Publish(c *Ctx, topic string, v Value, rest ...Value) int64 {
	event := "message"
	if len(rest) > 0 && rest[0] != nil {
		s, ok := rest[0].(string)
		if !ok {
			panic(Errorf(KindTypeMismatch, "PUBLISH: event must be a STRING, got %s", TypeName(rest[0])))
		}
		if strings.ContainsAny(s, "\r\n") {
			panic(Errorf(KindTypeMismatch, "PUBLISH: event cannot contain a line break; it would let a value start a fake event"))
		}
		event = s
	}
	var reached int64
	for _, sub := range topicHub.snapshot(topic) {
		if sub.deliver(topic, v, event) {
			reached++
			continue
		}
		topicHub.removeAll(sub)
		Log(c, "WARN", "SLOW SUBSCRIBER DISCONNECTED: send queue full", MapOf("topic", topic))
		go sub.close(1008, "SEND QUEUE FULL")
	}
	return reached
}

// streamSlots counts open streams across the process.
var streamSlots struct {
	mu   sync.Mutex
	open int
}

// maxStreams is the limit in force: the playground's, or RIP_MAX_STREAMS.
func maxStreams() int {
	if n := playgroundStreamLimit(); n > 0 {
		return n
	}
	if n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(MaxStreamsEnv))); err == nil && n > 0 {
		return n
	}
	return DefaultMaxStreams
}

// acquireStreamSlot takes one of the process's stream slots (Requirement
// 21.2): RIP_MAX_STREAMS (default 1000), or playgroundStreamLimit() when that
// is above 0. ok is false when none is free; beginStream then responds 503.
func acquireStreamSlot() (release func(), ok bool) {
	limit := maxStreams()
	streamSlots.mu.Lock()
	defer streamSlots.mu.Unlock()
	if streamSlots.open >= limit {
		return nil, false
	}
	streamSlots.open++
	var once sync.Once
	return func() {
		once.Do(func() {
			streamSlots.mu.Lock()
			streamSlots.open--
			streamSlots.mu.Unlock()
		})
	}, true
}

// openStreams maps every open stream to the App that serves it.
var openStreams struct {
	mu sync.Mutex
	m  map[*stream]*App
}

// registerConn records an open stream so closeStreams can reach it, and
// returns the function that forgets it again (beginStream runs it when the
// stream ends). It also unsubscribes the stream from every topic.
func registerConn(c *Ctx, s *stream) (unregister func()) {
	openStreams.mu.Lock()
	if openStreams.m == nil {
		openStreams.m = map[*stream]*App{}
	}
	openStreams.m[s] = c.app
	openStreams.mu.Unlock()
	return func() {
		openStreams.mu.Lock()
		delete(openStreams.m, s)
		openStreams.mu.Unlock()
		if s.Sub != nil {
			topicHub.removeAll(s.Sub)
		}
	}
}

// closeStreams calls s.shutdown() on every open stream of this app.
// App.serveOn calls it as soon as shutdown starts, before srv.Shutdown
// (Requirement 21.5).
func (a *App) closeStreams() {
	a.streamsClosed.Store(true)
	openStreams.mu.Lock()
	var mine []*stream
	for s, owner := range openStreams.m {
		if owner == a {
			mine = append(mine, s)
		}
	}
	openStreams.mu.Unlock()
	for _, s := range mine {
		s.shutdown()
	}
}
