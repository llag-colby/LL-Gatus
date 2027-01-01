package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/TwiN/gatus/v5/storage/store"
	"github.com/TwiN/gatus/v5/storage/store/common/paging"
	"github.com/TwiN/logr"
	"github.com/gofiber/fiber/v2"
)

const (
	// How often the broadcaster reads the latest statuses and (if changed)
	// pushes them to every connected client. Checks run on their own interval;
	// this only bounds how quickly a change reaches the screens.
	sseBroadcastInterval = 3 * time.Second
	// Number of results per endpoint/suite to include (matches the frontend).
	sseResultsPerPage = 50
	// Heartbeat keeps the connection alive and lets us detect disconnects.
	sseHeartbeatInterval = 20 * time.Second
	// How long one event may take to reach a client before it is given up on.
	sseWriteTimeout = 15 * time.Second
)

// liveSnapshot is the payload pushed to every client. Same shape the REST
// endpoints return, combined so all screens update atomically and in sync.
type liveSnapshot struct {
	Endpoints interface{} `json:"endpoints"`
	Suites    interface{} `json:"suites"`
}

// sseHub is a single broadcaster shared by all connected clients, so every
// screen receives the exact same snapshot at the same moment.
type sseHub struct {
	mu      sync.Mutex
	clients map[chan []byte]struct{}
	latest  []byte
}

func newSSEHub() *sseHub {
	h := &sseHub{clients: make(map[chan []byte]struct{})}
	go h.run()
	return h
}

func buildSnapshot() ([]byte, error) {
	endpoints, err := store.Get().GetAllEndpointStatuses(paging.NewEndpointStatusParams().WithResults(1, sseResultsPerPage))
	if err != nil {
		return nil, err
	}
	suites, err := store.Get().GetAllSuiteStatuses(paging.NewSuiteStatusParams().WithPagination(1, sseResultsPerPage))
	if err != nil {
		return nil, err
	}
	return json.Marshal(liveSnapshot{Endpoints: endpoints, Suites: suites})
}

func (h *sseHub) run() {
	if data, err := buildSnapshot(); err == nil {
		h.mu.Lock()
		h.latest = data
		h.mu.Unlock()
	}
	ticker := time.NewTicker(sseBroadcastInterval)
	defer ticker.Stop()
	for range ticker.C {
		data, err := buildSnapshot()
		if err != nil {
			logr.Errorf("[api.sseHub] Failed to build snapshot: %s", err.Error())
			continue
		}
		h.mu.Lock()
		changed := !bytes.Equal(data, h.latest)
		h.latest = data
		if changed {
			for ch := range h.clients {
				// Non-blocking send: never let one slow client stall the hub.
				select {
				case ch <- data:
				default:
				}
			}
		}
		h.mu.Unlock()
	}
}

func (h *sseHub) register(ch chan []byte) []byte {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.clients[ch] = struct{}{}
	return h.latest
}

func (h *sseHub) unregister(ch chan []byte) {
	h.mu.Lock()
	delete(h.clients, ch)
	h.mu.Unlock()
}

// liveHub is the one broadcaster of the process. The router is rebuilt on every
// config reload, and a hub per router left its loop running each time.
var liveHub = sync.OnceValue(newSSEHub)

// Handler streams live status snapshots to the client over SSE.
func (h *sseHub) Handler(c *fiber.Ctx) error {
	ch := make(chan []byte, 8)
	// The current snapshot goes first, so a new screen is instantly in sync.
	latest := h.register(ch)
	return streamEvents(c, latest, ch, func() { h.unregister(ch) })
}

// streamEvents sends first, if there is one, and then everything that arrives on
// ch, until the browser leaves or the server stops. leave runs when it is over.
func streamEvents(c *fiber.Ctx, first []byte, ch <-chan []byte, leave func()) error {
	c.Set("Content-Type", "text/event-stream")
	c.Set("Cache-Control", "no-cache")
	c.Set("Connection", "keep-alive")
	c.Set("X-Accel-Buffering", "no")
	// Taken now: c is reused for other requests once this handler returns.
	conn, stopping := c.Context().Conn(), c.Context().Done()
	c.Context().SetBodyStreamWriter(func(w *bufio.Writer) {
		defer leave()
		write := func(format string, args ...any) bool {
			// The server's write timeout covers a whole response, and this one
			// has no end: without a fresh deadline per event, every stream was
			// cut off at the first event after 15 seconds.
			_ = conn.SetWriteDeadline(time.Now().Add(sseWriteTimeout))
			if _, err := fmt.Fprintf(w, format, args...); err != nil {
				return false
			}
			return w.Flush() == nil
		}
		if first != nil && !write("data: %s\n\n", first) {
			return
		}
		heartbeat := time.NewTicker(sseHeartbeatInterval)
		defer heartbeat.Stop()
		for {
			select {
			case msg, ok := <-ch:
				if !ok || !write("data: %s\n\n", msg) {
					return
				}
			case <-heartbeat.C:
				if !write(": ping\n\n") {
					return
				}
			case <-stopping:
				// A shutdown waits for every open response. Ending this one is
				// what lets a config reload finish; the browser reconnects.
				return
			}
		}
	})
	return nil
}
