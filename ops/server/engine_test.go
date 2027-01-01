package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The current dashboard answers /api/v1/live with a 404 status and a good
// event stream. Reading it must not depend on that being fixed.
func TestFollowAcceptsAStreamWithA404Status(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("sent a %s, only GET is allowed", r.Method)
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, ": hello\n\ndata: {\"n\":1}\n\ndata: {\"n\":2}\n\n")
	}))
	defer srv.Close()
	e := newEngine(srv.URL, time.UTC)
	var got []string
	_ = e.followOnce(context.Background(), "/api/v1/live", func(b []byte) { got = append(got, string(b)) })
	if strings.Join(got, " ") != `{"n":1} {"n":2}` {
		t.Fatalf("got %q", got)
	}
}

func TestFollowRefusesSomethingThatIsNotAStream(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "<html>")
	}))
	defer srv.Close()
	e := newEngine(srv.URL, time.UTC)
	if err := e.followOnce(context.Background(), "/x", func([]byte) { t.Error("handled a page as data") }); err == nil {
		t.Fatal("expected an error")
	}
}

func TestGetRemembersWhenTheEngineIsGone(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"a":1}`) }))
	e := newEngine(srv.URL, time.UTC)
	var out struct{ A int }
	if err := e.get(context.Background(), "/x", &out); err != nil || out.A != 1 {
		t.Fatalf("got %+v, %v", out, err)
	}
	if e.reachedAt.IsZero() || e.lastError != "" {
		t.Fatal("a good answer was not recorded")
	}
	srv.Close()
	if err := e.get(context.Background(), "/x", &out); err == nil {
		t.Fatal("expected an error")
	}
	if e.lastError == "" {
		t.Fatal("the failure was not recorded")
	}
}

func TestBucketDays(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		t.Fatal(err)
	}
	// 04:00 UTC is still the evening before in Birmingham.
	late := time.Date(2026, 12, 11, 4, 0, 0, 0, time.UTC).UnixMilli()
	noon := time.Date(2026, 12, 11, 18, 0, 0, 0, time.UTC).UnixMilli()
	up, half := 1.0, 0.5
	days := bucketDays([]int64{late, noon, noon + 3_600_000, noon + 7_200_000}, []*float64{&half, &up, &half, nil}, []int{10, 30, 10, 0}, loc)
	if len(days) != 2 || days[0].Date != "2026-12-10" || days[1].Date != "2026-12-11" {
		t.Fatalf("got %+v", days)
	}
	if days[0].Up != 0.5 || days[1].Up != 0.875 || days[1].Checks != 40 {
		t.Fatalf("wrong weighting: %+v", days)
	}
}

func TestThin(t *testing.T) {
	t.Parallel()
	var points []Point
	for i := range 1000 {
		v := float64(i % 7)
		points = append(points, Point{T: int64(i), V: &v})
	}
	out := thin(points, 200)
	if len(out) > 200 || len(out) < 50 {
		t.Fatalf("kept %d points", len(out))
	}
	if len(thin(points[:50], 200)) != 50 {
		t.Fatal("a short series should be left alone")
	}
}

func TestPhonesDoNotCarryEmailOrDirectNumber(t *testing.T) {
	t.Parallel()
	var inv phoneInventory
	if err := json.Unmarshal([]byte(`{"phones":[{"ext":"1","name":"A","email":"a@b.c","did":"555"}]}`), &inv); err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(inv)
	if strings.Contains(string(out), "a@b.c") || strings.Contains(string(out), "555") {
		t.Fatalf("private fields came through: %s", out)
	}
}
