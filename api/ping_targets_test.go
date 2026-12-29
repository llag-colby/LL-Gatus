package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TwiN/gatus/v5/config"
	"github.com/TwiN/gatus/v5/config/endpoint"
	"github.com/TwiN/gatus/v5/targets"
	"github.com/gofiber/fiber/v2"
)

func pingTestApp(t *testing.T) *fiber.App {
	t.Helper()
	t.Setenv("GATUS_EDIT_TOKEN", "test-token")
	targets.UseRuntimeFile(filepath.Join(t.TempDir(), "rt.json"))
	t.Cleanup(func() { targets.UseRuntimeFile(filepath.Join(t.TempDir(), "unused.json")) })
	cfg := &config.Config{Endpoints: []*endpoint.Endpoint{
		{Name: "Hoover", Group: "WAN 1", URL: "icmp://1.1.1.1", Conditions: []endpoint.Condition{"[CONNECTED] == true"}},
	}}
	app := fiber.New()
	app.Post("/v1/endpoints/targets", AddPingTarget(cfg))
	app.Post("/v1/endpoints/targets/remove", RemovePingTarget(cfg))
	app.Post("/v1/endpoints/targets/restore", RestorePingTarget)
	return app
}

func pingCall(t *testing.T, app *fiber.App, path, token, body string) (int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(b)
}

func TestAddPingTarget(t *testing.T) {
	app := pingTestApp(t)
	const path = "/v1/endpoints/targets"

	if code, _ := pingCall(t, app, path, "", `{"name":"Hoover","group":"WAN 2","host":"2.2.2.2"}`); code != 401 {
		t.Fatalf("no token: want 401, got %d", code)
	}
	if code, _ := pingCall(t, app, path, "wrong", `{"name":"Hoover","group":"WAN 2","host":"2.2.2.2"}`); code != 401 {
		t.Fatalf("bad token: want 401, got %d", code)
	}
	for _, bad := range []string{
		`{"name":"","group":"WAN 2","host":"2.2.2.2"}`,
		`{"name":"Hoover","group":"","host":"2.2.2.2"}`,
		`{"name":"Hoover","group":"WAN 2","host":""}`,
		`{"name":"Hoover","group":"WAN 2","host":"http://10.0.0.1/admin"}`,
		`{"name":"Hoover","group":"WAN 2","host":"1.2.3.4; rm -rf /"}`,
	} {
		if code, msg := pingCall(t, app, path, "test-token", bad); code != 400 {
			t.Errorf("%s: want 400, got %d %s", bad, code, msg)
		}
	}
	if code, _ := pingCall(t, app, path, "test-token", `{"name":"Hoover","group":"WAN 1","host":"9.9.9.9"}`); code != 409 {
		t.Fatalf("collision with config row: want 409, got %d", code)
	}
	code, body := pingCall(t, app, path, "test-token", `{"name":" Hoover ","group":"WAN 2","host":"icmp://2.2.2.2"}`)
	if code != 201 || !strings.Contains(body, `"url":"icmp://2.2.2.2"`) {
		t.Fatalf("add: got %d %s", code, body)
	}
	added := targets.Added()
	if len(added) != 1 || added[0].Name != "Hoover" || added[0].Key != "wan-2_hoover" {
		t.Fatalf("not persisted as expected: %+v", added)
	}
	if code, _ := pingCall(t, app, path, "test-token", `{"name":"Hoover","group":"WAN 2","host":"3.3.3.3"}`); code != 409 {
		t.Fatalf("duplicate add: want 409, got %d", code)
	}
}

func TestRemoveAndRestorePingTarget(t *testing.T) {
	app := pingTestApp(t)

	if code, _ := pingCall(t, app, "/v1/endpoints/targets/remove", "", `{"key":"wan-1_hoover"}`); code != 401 {
		t.Fatalf("no token: want 401, got %d", code)
	}
	if code, _ := pingCall(t, app, "/v1/endpoints/targets/remove", "test-token", `{"key":"nope"}`); code != 404 {
		t.Fatalf("unknown key: want 404, got %d", code)
	}
	// A config.yaml row is retired, and remembered for restoring.
	if code, body := pingCall(t, app, "/v1/endpoints/targets/remove", "test-token", `{"key":"wan-1_hoover"}`); code != 200 {
		t.Fatalf("remove: got %d %s", code, body)
	}
	removed := targets.Removed()
	if len(removed) != 1 || removed[0].URL != "icmp://1.1.1.1" || removed[0].Group != "WAN 1" {
		t.Fatalf("retire not recorded: %+v", removed)
	}
	// While retired, its card and row cannot be re-added under a new address.
	if code, _ := pingCall(t, app, "/v1/endpoints/targets", "test-token", `{"name":"Hoover","group":"WAN 1","host":"5.5.5.5"}`); code != 409 {
		t.Fatalf("re-add of a retired row: want 409, got %d", code)
	}
	if code, _ := pingCall(t, app, "/v1/endpoints/targets/restore", "test-token", `{"key":"wan-1_hoover"}`); code != 200 {
		t.Fatalf("restore: got %d", code)
	}
	if len(targets.Removed()) != 0 {
		t.Fatal("restore did not clear the retired key")
	}

	// A dashboard row is deleted outright.
	if code, _ := pingCall(t, app, "/v1/endpoints/targets", "test-token", `{"name":"Hoover","group":"WAN 3","host":"3.3.3.3"}`); code != 201 {
		t.Fatalf("add: got %d", code)
	}
	if code, _ := pingCall(t, app, "/v1/endpoints/targets/remove", "test-token", `{"key":"wan-3_hoover"}`); code != 200 {
		t.Fatalf("remove added: got %d", code)
	}
	if len(targets.Added()) != 0 || len(targets.Removed()) != 0 {
		t.Fatalf("dashboard row should be deleted, not retired: added=%v removed=%v", targets.Added(), targets.Removed())
	}
}
