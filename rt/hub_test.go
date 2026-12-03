package rt

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSub is a test double for the SSE and WebSocket subscribers.
type fakeSub struct {
	mu       sync.Mutex
	got      []string
	events   []string
	capacity int // 0 = unlimited
	closed   atomic.Int32
	code     atomic.Int32
	reason   atomic.Value
}

func (f *fakeSub) deliver(topic string, v Value, event string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.capacity > 0 && len(f.got) >= f.capacity {
		return false
	}
	f.got = append(f.got, topic+"="+ToString(v))
	f.events = append(f.events, event)
	return true
}

func (f *fakeSub) close(code int, reason string) {
	f.closed.Add(1)
	f.code.Store(int32(code))
	f.reason.Store(reason)
}

func (f *fakeSub) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

// withSub starts an SSE-kind stream whose Sub is f, so SUBSCRIBE finds it.
func startFake(c *Ctx, f *fakeSub) *stream {
	s := c.beginStream("TEST", streamSSE, 200, nil)
	s.Sub = f
	return s
}

func serveHub(t *testing.T, h Handler) (*App, *httptest.ResponseRecorder) {
	t.Helper()
	a := NewApp("main.bas")
	a.Route("GET", "/s", h)
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/s", nil))
	return a, w
}

func TestHubPublishReachesSubscribers(t *testing.T) {
	a, b := &fakeSub{}, &fakeSub{}
	var wg sync.WaitGroup
	ready, release := make(chan struct{}, 2), make(chan struct{})
	for _, f := range []*fakeSub{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveHub(t, func(c *Ctx, req Value) Value {
				startFake(c, f)
				Subscribe(c, "news")
				ready <- struct{}{}
				<-release
				return nil
			})
		}()
	}
	<-ready
	<-ready
	n := Publish(NewCtx(nil), "news", "hi")
	if n != 2 {
		t.Errorf("PUBLISH reached %d, want 2", n)
	}
	if n := Publish(NewCtx(nil), "other", "x"); n != 0 {
		t.Errorf("PUBLISH to an empty topic = %d, want 0", n)
	}
	if n := Publish(nil, "news", "again", "tick"); n != 2 {
		t.Errorf("PUBLISH with a nil Ctx = %d, want 2", n)
	}
	close(release)
	wg.Wait()
	if a.got[0] != "news=hi" || a.events[0] != "message" || a.events[1] != "tick" {
		t.Errorf("got %v events %v", a.got, a.events)
	}
	// Both streams ended, so they are unsubscribed.
	if n := Publish(nil, "news", "late"); n != 0 {
		t.Errorf("PUBLISH after the streams ended = %d, want 0", n)
	}
}

func TestHubUnsubscribeAndDoubleSubscribe(t *testing.T) {
	f := &fakeSub{}
	serveHub(t, func(c *Ctx, req Value) Value {
		startFake(c, f)
		Subscribe(c, "t")
		Subscribe(c, "t") // idempotent
		if n := Publish(c, "t", 1); n != 1 {
			t.Errorf("reached %d, want 1", n)
		}
		Unsubscribe(c, "t")
		Unsubscribe(c, "never") // not an error
		if n := Publish(c, "t", 2); n != 0 {
			t.Errorf("reached %d after UNSUBSCRIBE, want 0", n)
		}
		return nil
	})
	if f.count() != 1 {
		t.Errorf("got %v", f.got)
	}
}

func TestHubSubscribeNeedsHandlerAndSubscriber(t *testing.T) {
	expectKind := func(name string, fn func()) {
		defer func() {
			e, ok := recover().(*Error)
			if !ok || e.Kind != KindHTTP {
				t.Errorf("%s: want ?HTTP ERROR, got %v", name, e)
			}
		}()
		fn()
	}
	expectKind("subscribe top-level", func() { Subscribe(NewCtx(nil), "t") })
	expectKind("unsubscribe top-level", func() { Unsubscribe(NewCtx(nil), "t") })
	serveHub(t, func(c *Ctx, req Value) Value {
		c.beginStream("TEST", streamChunked, 200, nil) // no Sub
		expectKind("subscribe on chunked", func() { Subscribe(c, "t") })
		return nil
	})
}

func TestHubSlowSubscriberEvicted(t *testing.T) {
	slow := &fakeSub{capacity: 2}
	fast := &fakeSub{}
	logs := captureLog(t)
	var wg sync.WaitGroup
	ready, release := make(chan struct{}, 2), make(chan struct{})
	for _, f := range []*fakeSub{slow, fast} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveHub(t, func(c *Ctx, req Value) Value {
				startFake(c, f)
				Subscribe(c, "t")
				ready <- struct{}{}
				<-release
				return nil
			})
		}()
	}
	<-ready
	<-ready
	var last int64
	for i := 0; i < 5; i++ {
		last = Publish(nil, "t", i)
	}
	if last != 1 || fast.count() != 5 || slow.count() != 2 {
		t.Errorf("last=%d fast=%d slow=%d", last, fast.count(), slow.count())
	}
	// PUBLISH closes a slow subscriber in a goroutine, so give it a moment.
	for deadline := time.Now().Add(time.Second); slow.closed.Load() == 0 && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if slow.closed.Load() != 1 || slow.code.Load() != 1008 {
		t.Errorf("slow closed %d times with code %d, want once with 1008", slow.closed.Load(), slow.code.Load())
	}
	if fast.closed.Load() != 0 {
		t.Error("the fast subscriber was closed")
	}
	if !strings.Contains(logs.String(), `"level":"WARN"`) {
		t.Errorf("no WARN line: %s", logs)
	}
	close(release)
	wg.Wait()
}

func TestHubStreamLimit(t *testing.T) {
	t.Setenv("RIP_MAX_STREAMS", "2")
	r1, ok1 := acquireStreamSlot()
	r2, ok2 := acquireStreamSlot()
	_, ok3 := acquireStreamSlot()
	if !ok1 || !ok2 || ok3 {
		t.Fatalf("got %v %v %v, want true true false", ok1, ok2, ok3)
	}
	r1()
	r1() // releasing twice frees one slot only
	r3, ok := acquireStreamSlot()
	if !ok {
		t.Fatal("no slot after a release")
	}
	if _, ok := acquireStreamSlot(); ok {
		t.Fatal("double release freed two slots")
	}
	r2()
	r3()
}

func TestHubStreamLimitDefaultAndBadValue(t *testing.T) {
	for _, v := range []string{"", "abc", "0", "-3"} {
		t.Setenv("RIP_MAX_STREAMS", v)
		if got := maxStreams(); got != 1000 {
			t.Errorf("RIP_MAX_STREAMS=%q gives %d, want 1000", v, got)
		}
	}
	t.Setenv("RIP_MAX_STREAMS", " 7 ")
	if got := maxStreams(); got != 7 {
		t.Errorf("got %d, want 7", got)
	}
}

func TestHubOverLimitGets503(t *testing.T) {
	t.Setenv("RIP_MAX_STREAMS", "1")
	hold, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		serveHub(t, func(c *Ctx, req Value) Value {
			c.beginStream("TEST", streamChunked, 200, nil)
			hold <- struct{}{}
			<-hold
			return nil
		})
	}()
	<-hold
	_, w := serveHub(t, func(c *Ctx, req Value) Value {
		c.beginStream("TEST", streamChunked, 200, nil)
		return nil
	})
	if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "TOO MANY OPEN STREAMS") {
		t.Errorf("got %d %q", w.Code, w.Body.String())
	}
	hold <- struct{}{}
	<-done
	// The slot is free again.
	_, w = serveHub(t, func(c *Ctx, req Value) Value {
		c.beginStream("TEST", streamChunked, 200, nil)
		return nil
	})
	if w.Code != 200 {
		t.Errorf("after release got %d", w.Code)
	}
}

func TestHubCloseStreamsShutsDownEveryStream(t *testing.T) {
	a := NewApp("main.bas")
	f := &fakeSub{}
	started, finished := make(chan struct{}), make(chan struct{})
	a.Route("GET", "/s", func(c *Ctx, req Value) Value {
		s := startFake(c, f)
		close(started)
		<-s.Context().Done() // stands in for SSEHOLD
		return nil
	})
	go func() {
		defer close(finished)
		a.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/s", nil))
	}()
	<-started
	other := NewApp("other.bas") // another app's streams are not touched
	other.closeStreams()
	if f.closed.Load() != 0 {
		t.Fatal("closeStreams on another app closed this stream")
	}
	a.closeStreams()
	<-finished
	if f.closed.Load() != 1 || f.code.Load() != 1001 {
		t.Errorf("closed %d times, code %d, want once with 1001", f.closed.Load(), f.code.Load())
	}
	a.closeStreams() // nothing left, and no panic
}

// 1,000 subscribers and concurrent publishers; run with -race.
func TestHubRaceThousandSubscribers(t *testing.T) {
	const subs, pubs, perPub = 1000, 8, 50
	var wg sync.WaitGroup
	ready := make(chan struct{}, subs)
	release := make(chan struct{})
	fakes := make([]*fakeSub, subs)
	for i := range fakes {
		fakes[i] = &fakeSub{}
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveHub(t, func(c *Ctx, req Value) Value {
				startFake(c, fakes[i])
				Subscribe(c, "all")
				Subscribe(c, fmt.Sprintf("t%d", i%10))
				ready <- struct{}{}
				<-release
				if i%3 == 0 {
					Unsubscribe(c, "all")
				}
				return nil
			})
		}()
	}
	for i := 0; i < subs; i++ {
		<-ready
	}
	var pw sync.WaitGroup
	for p := 0; p < pubs; p++ {
		pw.Add(1)
		go func() {
			defer pw.Done()
			for j := 0; j < perPub; j++ {
				if n := Publish(nil, "all", j); n != subs {
					t.Errorf("reached %d, want %d", n, subs)
					return
				}
				Publish(nil, fmt.Sprintf("t%d", j%10), j)
			}
		}()
	}
	pw.Wait()
	close(release)
	wg.Wait()
	for i, f := range fakes {
		if f.count() < pubs*perPub {
			t.Fatalf("subscriber %d got %d messages", i, f.count())
		}
	}
	if n := Publish(nil, "all", 0); n != 0 {
		t.Errorf("subscribers remain after every stream ended: %d", n)
	}
}
