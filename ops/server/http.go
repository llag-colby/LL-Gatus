package main

import (
	"compress/gzip"
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

//go:embed all:dist
var distFS embed.FS

// Hub holds the newest state and every open screen.
type Hub struct {
	mu      sync.RWMutex
	state   State
	payload []byte
	screens map[chan []byte]struct{}
}

func newHub() *Hub { return &Hub{screens: map[chan []byte]struct{}{}} }

func (h *Hub) publish(s State) {
	body, err := json.Marshal(s)
	if err != nil {
		log.Printf("state could not be encoded: %v", err)
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.state, h.payload = s, body
	for ch := range h.screens {
		// Keep only the newest: a slow screen skips ahead, and never holds up
		// the others.
		select {
		case <-ch:
		default:
		}
		ch <- body
	}
}

func (h *Hub) current() State {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.state
}

func (h *Hub) join() (chan []byte, []byte) {
	ch := make(chan []byte, 1)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.screens[ch] = struct{}{}
	return ch, h.payload
}

func (h *Hub) leave(ch chan []byte) {
	h.mu.Lock()
	delete(h.screens, ch)
	h.mu.Unlock()
}

// Server is the HTTP side. Every route is a read.
type Server struct {
	hub     *Hub
	builder *Builder
	s1      *S1Reader
}

func (s *Server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	mux.HandleFunc("GET /api/live", s.live)
	mux.HandleFunc("GET /api/state", func(w http.ResponseWriter, r *http.Request) {
		reply(w, r, s.hub.current())
	})
	mux.HandleFunc("GET /api/sites/{slug}", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		page, ok := s.builder.sitePage(ctx, r.PathValue("slug"), s.hub.current())
		if !ok {
			problem(w, http.StatusNotFound, "There is no site with that name.")
			return
		}
		reply(w, r, page)
	})
	mux.HandleFunc("GET /api/security", func(w http.ResponseWriter, r *http.Request) {
		reply(w, r, s.builder.securityPage(time.Now()))
	})
	mux.HandleFunc("GET /api/security/machines", func(w http.ResponseWriter, r *http.Request) {
		reply(w, r, s.builder.machineList())
	})
	mux.HandleFunc("GET /api/security/machine", func(w http.ResponseWriter, r *http.Request) {
		reply(w, r, s.s1.machineVulns(r.URL.Query().Get("name")))
	})
	mux.HandleFunc("GET /api/security/exposed", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		reply(w, r, s.s1.exposed(q.Get("app"), q.Get("cve")))
	})
	mux.HandleFunc("GET /api/desk", func(w http.ResponseWriter, r *http.Request) {
		reply(w, r, s.builder.deskPage(time.Now()))
	})
	mux.HandleFunc("GET /api/report", func(w http.ResponseWriter, r *http.Request) {
		window := 30
		if r.URL.Query().Get("days") == "7" {
			window = 7
		}
		reply(w, r, s.builder.report(window, s.hub.current(), time.Now()))
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		problem(w, http.StatusNotFound, "There is nothing at this address.")
	})
	mux.Handle("/", app())
	return mux
}

// live streams the state. A beat every 10 seconds carries the server's clock,
// so a screen can tell "nothing changed" from "the connection died".
func (s *Server) live(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		problem(w, http.StatusInternalServerError, "Live updates are not supported here.")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	ch, first := s.hub.join()
	defer s.hub.leave(ch)
	send := func(event string, body []byte) bool {
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, body); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if first != nil && !send("state", first) {
		return
	}
	beat := time.NewTicker(10 * time.Second)
	defer beat.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case body := <-ch:
			if !send("state", body) {
				return
			}
		case t := <-beat.C:
			if !send("beat", fmt.Appendf(nil, `{"now":%d}`, t.UnixMilli())) {
				return
			}
		}
	}
}

func reply(w http.ResponseWriter, r *http.Request, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.Header().Set("Content-Encoding", "gzip")
		zip := gzip.NewWriter(w)
		defer zip.Close()
		if err := json.NewEncoder(zip).Encode(v); err != nil {
			log.Printf("%s: %v", r.URL.Path, err)
		}
		return
	}
	if err := json.NewEncoder(w).Encode(v); err != nil {
		log.Printf("%s: %v", r.URL.Path, err)
	}
}

func problem(w http.ResponseWriter, status int, text string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": text})
}

// app serves the built frontend. Any address that is not a file is a page of
// the app, so a link to /security opened in a new tab works.
func app() http.Handler {
	files, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	server := http.FileServerFS(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := strings.TrimPrefix(r.URL.Path, "/")
		if path != "" {
			if info, err := fs.Stat(files, path); err == nil && !info.IsDir() {
				if strings.HasPrefix(path, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				server.ServeHTTP(w, r)
				return
			}
			if strings.HasPrefix(path, "assets/") {
				http.NotFound(w, r)
				return
			}
		}
		page, err := fs.ReadFile(files, "index.html")
		if err != nil {
			http.Error(w, "The frontend has not been built.", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		_, _ = w.Write(page)
	})
}
