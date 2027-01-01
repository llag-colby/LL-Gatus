package api

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/TwiN/gatus/v5/config"
	"github.com/TwiN/gatus/v5/config/ui"
	"github.com/TwiN/gatus/v5/storage"
	"github.com/gofiber/fiber/v2"
)

// listen serves app on a real port: a stream and a shutdown both need one.
func listen(t *testing.T, app *fiber.App) string {
	t.Helper()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = app.Listener(ln) }()
	t.Cleanup(func() { _ = app.ShutdownWithTimeout(time.Second) })
	return "http://" + ln.Addr().String()
}

func open(t *testing.T, url string) *http.Response {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

// A browser gives up on an event stream for good unless it is a 200 with the
// right content type. /api/v1/live was a 404 with a perfectly good body.
func TestLiveStreamsAreAcceptedByBrowsers(t *testing.T) {
	cfg := &config.Config{
		Storage: &storage.Config{MaximumNumberOfResults: 10, MaximumNumberOfEvents: 10},
		UI:      &ui.Config{Title: "Title"},
	}
	base := listen(t, New(cfg).Router())
	for _, path := range []string{"/api/v1/live", "/api/v1/s1/live", "/api/v1/jira/live"} {
		response := open(t, base+path)
		if response.StatusCode != http.StatusOK {
			t.Errorf("%s: status %d", path, response.StatusCode)
		}
		if got := response.Header.Get("Content-Type"); got != "text/event-stream" {
			t.Errorf("%s: content type %q", path, got)
		}
	}
}

func TestStreamOutlivesTheWriteTimeoutAndEndsOnShutdown(t *testing.T) {
	app := fiber.New(fiber.Config{DisableStartupMessage: true, WriteTimeout: 200 * time.Millisecond})
	ch, left := make(chan []byte), make(chan struct{})
	app.Get("/", func(c *fiber.Ctx) error {
		return streamEvents(c, []byte("first"), ch, func() { close(left) })
	})
	lines := bufio.NewScanner(open(t, listen(t, app)).Body)
	next := func(want string) {
		t.Helper()
		for lines.Scan() {
			if strings.TrimSpace(lines.Text()) != "" {
				break
			}
		}
		if got := lines.Text(); got != want {
			t.Fatalf("got %q, want %q (%v)", got, want, lines.Err())
		}
	}
	next("data: first")
	for range 2 {
		time.Sleep(300 * time.Millisecond) // longer than the server allows a response
		ch <- []byte("later")
		next("data: later")
	}

	// A config reload shuts the server down and waits. It used to wait on every
	// open stream, for as long as somebody had the dashboard open.
	done := make(chan error, 1)
	go func() { done <- app.Shutdown() }()
	select {
	case err := <-done:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown is waiting for an open stream")
	}
	if lines.Scan(); lines.Err() != nil && lines.Err() != io.EOF {
		t.Errorf("the stream broke off instead of ending: %v", lines.Err())
	}
	select {
	case <-left:
	case <-time.After(time.Second):
		t.Error("the subscription was not given back")
	}
}
