package main

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) (*httptest.Server, *Hub) {
	t.Helper()
	b := testBuilder()
	b.eng.reachedAt = noon
	b.eng.endpoints = []engEndpoint{endpoint("Hoover", "WAN 1 (ATT Fiber)", "++++"), endpoint("K:", "SMB Shares", "++++")}
	hub := newHub()
	hub.publish(b.build(noon))
	srv := httptest.NewServer((&Server{hub: hub, builder: b, s1: b.s1}).handler())
	t.Cleanup(srv.Close)
	return srv, hub
}

func TestRoutes(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	for _, tc := range []struct {
		path   string
		status int
		kind   string
	}{
		{"/health", 200, "text/plain"},
		{"/api/state", 200, "application/json"},
		{"/api/security", 200, "application/json"},
		{"/api/security/machines", 200, "application/json"},
		{"/api/security/machine?name=nobody", 200, "application/json"},
		{"/api/security/exposed?app=nothing", 200, "application/json"},
		{"/api/desk", 200, "application/json"},
		{"/api/report?days=7", 200, "application/json"},
		{"/api/sites/nowhere", 404, "application/json"},
		{"/api/nothing", 404, "application/json"},
		{"/", 200, "text/html"},
		{"/security/computers", 200, "text/html"},
		{"/assets/gone.js", 404, "text/plain"},
	} {
		resp, err := http.Get(srv.URL + tc.path)
		if err != nil {
			t.Fatal(err)
		}
		if tc.kind == "application/json" {
			var any json.RawMessage
			if err := json.NewDecoder(resp.Body).Decode(&any); err != nil {
				t.Errorf("%s is not JSON: %v", tc.path, err)
			} else if string(any) == "null" {
				t.Errorf("%s answered null, the page expects a value", tc.path)
			}
		}
		resp.Body.Close()
		if resp.StatusCode != tc.status || !strings.HasPrefix(resp.Header.Get("Content-Type"), tc.kind) {
			t.Errorf("%s: got %d %s", tc.path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
}

// The pages loop over every list they are given, so a list with nothing in it
// has to arrive as [], also before SentinelOne and Jira have answered.
func TestNoListArrivesAsNull(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	var nulls func(at string, v any) []string
	nulls = func(at string, v any) []string {
		var out []string
		switch v := v.(type) {
		case nil:
			out = append(out, at)
		case map[string]any:
			for k, x := range v {
				out = append(out, nulls(at+"."+k, x)...)
			}
		case []any:
			for _, x := range v {
				out = append(out, nulls(at+"[]", x)...)
			}
		}
		return out
	}
	// These are single values that are honestly missing, not lists.
	fine := map[string]bool{"/api/security.vulns": true, "/api/report?days=7.desk": true}
	for _, path := range []string{"/api/state", "/api/security", "/api/desk", "/api/report?days=7"} {
		resp, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		var body any
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		for _, at := range nulls(path, body) {
			if !fine[at] {
				t.Errorf("%s is null", at)
			}
		}
	}
}

// Nothing here can be changed from a browser.
func TestEverythingIsReadOnly(t *testing.T) {
	t.Parallel()
	srv, _ := testServer(t)
	for _, path := range []string{"/api/state", "/api/security", "/api/desk"} {
		resp, err := http.Post(srv.URL+path, "application/json", strings.NewReader("{}"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode < 400 {
			t.Errorf("POST %s answered %d", path, resp.StatusCode)
		}
	}
}

func TestLiveSendsTheStateAndThenChanges(t *testing.T) {
	t.Parallel()
	srv, hub := testServer(t)
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get(srv.URL + "/api/live")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("got %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	lines := bufio.NewReaderSize(resp.Body, 1<<20)
	next := func() State {
		for {
			line, err := lines.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if data, ok := strings.CutPrefix(line, "data: "); ok {
				var s State
				if err := json.Unmarshal([]byte(data), &s); err != nil {
					t.Fatal(err)
				}
				return s
			}
		}
	}
	if s := next(); len(s.Sites) != 1 || s.Sites[0].Name != "Hoover" {
		t.Fatalf("first state is %+v", s)
	}
	hub.publish(State{Sites: []Site{{Name: "Cullman"}}})
	if s := next(); s.Sites[0].Name != "Cullman" {
		t.Fatalf("second state is %+v", s)
	}
}

// A screen that stops reading must not hold up the others.
func TestASlowScreenDoesNotBlock(t *testing.T) {
	t.Parallel()
	hub := newHub()
	slow, _ := hub.join()
	done := make(chan struct{})
	go func() {
		for i := range 50 {
			hub.publish(State{Sites: []Site{{Name: strings.Repeat("x", i)}}})
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("publishing waited for a slow screen")
	}
	var s State
	if err := json.Unmarshal(<-slow, &s); err != nil || len(s.Sites[0].Name) != 49 {
		t.Fatalf("the slow screen got an old state: %v", err)
	}
}
