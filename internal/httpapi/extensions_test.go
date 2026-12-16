package httpapi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/OpenTodoApp/opentodo/internal/mcp"
)

func TestExtensionsHTTPAndMCP(t *testing.T) {
	e := newEnv(t, true)
	anon := newClientFor(e)
	resp, out := anon.do("GET", "/api/v1/extensions", nil)
	e.mustStatus(resp, 401, out)
	e.register("owner@example.com")
	e.enableMCP(true)
	token := e.token("full")

	for _, revision := range []string{"2025-03-26", mcp.ExtensionEventsVersion} {
		init := e.rpc(token, "initialize", map[string]string{"protocolVersion": revision})
		capabilities := init["result"].(map[string]any)["capabilities"].(map[string]any)
		if got := capabilities["tools"].(map[string]any)["listChanged"]; got != (revision == mcp.ExtensionEventsVersion) {
			t.Fatalf("listChanged for %s = %v", revision, got)
		}
	}

	const stats = "/api/v1/extensions/demo/methods/stats"
	const toggle = "/api/v1/extensions/demo/state"
	const tool = "gameoftodo.demo.stats"
	setEnabled := func(on bool) {
		t.Helper()
		resp, out := e.do("PUT", toggle, map[string]bool{"enabled": on})
		e.mustStatus(resp, 200, out)
	}
	completed := func(want float64) {
		t.Helper()
		resp, out := e.do("GET", stats, nil)
		e.mustStatus(resp, 200, out)
		if out["completed"] != want {
			t.Fatalf("completed = %v, want %v", out, want)
		}
	}
	list := func() []any {
		t.Helper()
		return e.rpc(token, "tools/list", nil)["result"].(map[string]any)["tools"].([]any)
	}
	baseline := list()
	resp, out = e.do("GET", stats, nil)
	e.mustStatus(resp, 404, out)
	resp, out = e.do("GET", "/api/v1/extensions", nil)
	e.mustStatus(resp, 200, out)

	member := newClientFor(e)
	member.register("member@example.com")
	resp, out = member.do("PUT", toggle, map[string]bool{"enabled": true})
	e.mustStatus(resp, 403, out)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+"/mcp", nil)
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("MCP-Protocol-Version", mcp.ExtensionEventsVersion)
	stream, err := e.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != 200 {
		t.Fatalf("SSE status = %d", stream.StatusCode)
	}
	lines := bufio.NewScanner(stream.Body)
	notification := func() {
		t.Helper()
		for lines.Scan() {
			if strings.Contains(lines.Text(), "notifications/tools/list_changed") {
				return
			}
		}
		t.Fatalf("missing list notification: %v", lines.Err())
	}
	setEnabled(true)
	notification()
	enabled := list()
	if len(enabled) != len(baseline)+1 || !reflect.DeepEqual(enabled[:len(baseline)], baseline) {
		t.Fatalf("built-in tool list changed")
	}

	resp, out = e.do("POST", "/api/v1/tasks", map[string]string{"title": "Offline completion"})
	e.mustStatus(resp, 201, out)
	id := out["id"].(string)
	ts := e.sync.ServerTS() + 1
	push := func(opID string, stamp int64, completedAt any) {
		t.Helper()
		ops := []map[string]any{{
			"id": opID, "entity": "task", "entityId": id, "field": "completed_at",
			"ts": stamp, "device": "phone", "value": completedAt,
		}}
		resp, out := e.do("POST", "/api/v1/sync", map[string]any{"device": "phone", "cursor": 0, "ops": ops})
		e.mustStatus(resp, 200, out)
	}
	push("completion-1", ts, ts)
	push("completion-1", ts, ts)
	push("stale-reopen", ts-1, nil)
	push("restamp", ts+1, ts)
	completed(1)
	if got := e.mcpTool(token, tool, map[string]any{})["completed"]; got != float64(1) {
		t.Fatalf("MCP completion count %v", got)
	}
	resp, out = member.do("GET", stats, nil)
	e.mustStatus(resp, 200, out)
	if out["completed"] != float64(0) {
		t.Fatalf("member read another account's data: %v", out)
	}
	wrong := e.rpc(token, "tools/call", map[string]any{"name": tool, "arguments": map[string]bool{"extra": true}})
	if fmt.Sprint(wrong["error"].(map[string]any)["code"]) != "-32602" {
		t.Fatalf("unexpected validation response: %v", wrong)
	}
	setEnabled(false)
	notification()
	push("reopen", ts+2, nil)
	push("completion-2", ts+3, ts+3)
	if !reflect.DeepEqual(list(), baseline) {
		t.Fatal("disabled extension changed built-in tool list")
	}
	refused := e.rpc(token, "tools/call", map[string]any{"name": tool})
	if refused["result"].(map[string]any)["isError"] != true {
		t.Fatalf("disabled tool remained callable: %v", refused)
	}
	setEnabled(true)
	completed(1)
	resp, out = e.do("PUT", "/api/v1/extensions/demo/methods/preferences", map[string]bool{"counting": false})
	e.mustStatus(resp, 200, out)
	push("reopen-again", ts+4, nil)
	push("completion-3", ts+5, ts+5)
	completed(1)
}

func TestDemoExtensionRecurringAndConcurrentSync(t *testing.T) {
	e := ownerEnv(t)
	gameEnabled(e, true)
	e.now.Freeze(time.Date(2026, 10, 12, 12, 0, 0, 0, time.Local))
	resp, out := e.do("PUT", "/api/v1/extensions/demo/state", map[string]bool{"enabled": true})
	e.mustStatus(resp, 200, out)
	series := e.newTask(map[string]any{"title": "Weekly report", "due": map[string]any{"date": "2026-10-12"}, "recurrence": "every week"})
	resp, out = e.do("POST", "/api/v1/tasks/"+series+"/occurrences/2026-10-19/complete", nil)
	e.mustStatus(resp, 200, out)
	record := out["id"].(string)
	count := func(want float64) {
		t.Helper()
		resp, out := e.do("GET", "/api/v1/extensions/demo/methods/stats", nil)
		e.mustStatus(resp, 200, out)
		if out["completed"] != want {
			t.Fatalf("Demo count = %v, want %v", out, want)
		}
	}
	// The v1 classifier treats initial occurrence materialization as creation.
	count(0)
	ts := e.sync.ServerTS() + 1
	op := func(id, device string, stamp int64, value any) map[string]any {
		return map[string]any{"id": id, "entity": "task", "entityId": record,
			"field": "completed_at", "ts": stamp, "device": device, "value": value}
	}
	resp, out = e.do("POST", "/api/v1/sync", map[string]any{"device": "phone", "cursor": 0,
		"ops": []any{op("undo-record", "phone", ts, nil)}})
	e.mustStatus(resp, 200, out)
	count(0)
	// Two devices complete the same open record. Even if both values win in
	// sequence, only one is a null-to-value transition.
	results := make(chan error, 2)
	for i, device := range []string{"phone", "tablet"} {
		go func() {
			stamp := ts + int64(i) + 1
			body, err := json.Marshal(map[string]any{"device": device, "cursor": 0,
				"ops": []any{op("complete-"+device, device, stamp, stamp)}})
			if err != nil {
				results <- err
				return
			}
			resp, err := e.client.Post(e.srv.URL+"/api/v1/sync", "application/json", bytes.NewReader(body))
			if err != nil {
				results <- err
				return
			}
			defer resp.Body.Close()
			var out struct{ Applied int }
			err = json.NewDecoder(resp.Body).Decode(&out)
			if err == nil && (resp.StatusCode != 200 || out.Applied != 1) {
				err = fmt.Errorf("status %d, applied %d", resp.StatusCode, out.Applied)
			}
			results <- err
		}()
	}
	for range 2 {
		if err := <-results; err != nil {
			t.Fatalf("concurrent sync: %v", err)
		}
	}
	count(1)
	gamePlayer(e, 10, 1)
	resp, out = e.do("GET", "/api/v1/tasks/"+record, nil)
	e.mustStatus(resp, 200, out)
	if out["completed_at"] != float64(ts+2) || out["occurrence_date"] != "2026-10-19" {
		t.Fatalf("converged occurrence = %v", out)
	}
}
