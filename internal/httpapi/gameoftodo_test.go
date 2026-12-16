package httpapi

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

const gameProfile = "/api/v1/extensions/gameoftodo/methods/player-get"
const gamePreferences = "/api/v1/extensions/gameoftodo/methods/preferences"
const gameTools = "gameoftodo.gameoftodo."

func gameEnabled(e *env, enabled bool) {
	e.t.Helper()
	resp, out := e.do("PUT", "/api/v1/extensions/gameoftodo/state", map[string]bool{"enabled": enabled})
	e.mustStatus(resp, 200, out)
}

func gamePlayer(e *env, xp, level int) map[string]any {
	e.t.Helper()
	resp, out := e.do("GET", gameProfile, nil)
	e.mustStatus(resp, 200, out)
	p := out["progress"].(map[string]any)
	if p["xp"] != float64(xp) || p["level"] != float64(level) {
		e.t.Fatalf("player progress = %v, want %d XP at level %d", p, xp, level)
	}
	return out
}

func gameSetCompletion(e *env, id string, value any) {
	e.t.Helper()
	resp, out := e.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"completed_at": value})
	e.mustStatus(resp, 200, out)
}

func TestGameOfTodoRESTAndMCP(t *testing.T) {
	e := ownerEnv(t)
	anon := newClientFor(e)
	resp, out := anon.do("GET", gameProfile, nil)
	e.mustStatus(resp, 401, out)
	resp, out = e.do("GET", gameProfile, nil)
	e.mustStatus(resp, 404, out)
	gameEnabled(e, true)
	if p := gamePlayer(e, 0, 1); len(p["workspaces"].([]any)) != 1 || p["userId"] == "" {
		t.Fatalf("new player = %v", p)
	}
	resp, out = e.do("PUT", gamePreferences, map[string]int{"awardXP": -1, "levelXP": 10})
	e.mustStatus(resp, 400, out)
	resp, out = e.do("PUT", gamePreferences, map[string]int{"awardXP": 10, "levelXP": 10})
	e.mustStatus(resp, 200, out)
	id := e.newTask(map[string]any{"title": "Plan a release"})
	now := e.now.Now().UnixMilli()
	gameSetCompletion(e, id, now)
	gamePlayer(e, 10, 2)
	resp, out = e.do("PUT", gamePreferences, map[string]int{"awardXP": 20, "levelXP": 10})
	e.mustStatus(resp, 200, out)
	gameSetCompletion(e, id, nil)
	gamePlayer(e, 0, 1)
	gameSetCompletion(e, id, now)
	gamePlayer(e, 10, 2)

	e.enableMCP(true)
	token := e.token("full")
	for _, tool := range []string{"player-get", "progress-get", "ledger-list", "rules-list"} {
		if got := e.mcpTool(token, gameTools+tool, map[string]any{}); len(got) == 0 {
			t.Fatalf("missing output for %s", tool)
		}
	}
	page := e.mcpTool(token, gameTools+"ledger-list", map[string]any{"limit": 1})
	first := page["entries"].([]any)[0].(map[string]any)
	if first["xp"] != float64(10) || first["ruleVersion"] != float64(1) {
		t.Fatalf("first ledger page = %v", page)
	}
	page = e.mcpTool(token, gameTools+"ledger-list", map[string]any{"limit": 1, "cursor": page["nextCursor"]})
	second := page["entries"].([]any)[0].(map[string]any)
	if second["xp"] != float64(-10) || second["ruleVersion"] != float64(1) {
		t.Fatalf("compensation = %v", second)
	}
	if raw, _ := json.Marshal(page); strings.Contains(string(raw), id) || strings.Contains(string(raw), "eventId") {
		t.Fatalf("public history exposes source metadata: %s", raw)
	}
	if r := e.mcpTool(token, gameTools+"rules-list", map[string]any{})["rules"].([]any)[0].(map[string]any); r["xp"] != float64(20) || r["version"] != float64(2) {
		t.Fatalf("rule = %v", r)
	}
	for _, args := range []map[string]any{{"limit": 101}, {"userId": "foreign"}, {"cursor": "bogus"}} {
		result := e.rpc(token, "tools/call", map[string]any{"name": gameTools + "ledger-list", "arguments": args})
		if result["error"] == nil {
			t.Fatalf("accepted invalid arguments: %v", result)
		}
	}
	resp, out = e.do("POST", "/api/v1/tokens", map[string]any{"name": "Limited", "scope": "full", "workspaces": []string{defaultWorkspaceID(t, e)}})
	e.mustStatus(resp, 201, out)
	restricted := out["secret"].(string)
	resp, out = e.bearerClient().do("GET", gameProfile, nil, bearer(restricted)...)
	if resp.StatusCode != 403 && resp.StatusCode != 404 {
		t.Fatalf("restricted REST read = %d %v", resp.StatusCode, out)
	}
	result := e.rpc(restricted, "tools/call", map[string]any{"name": gameTools + "player-get"})
	if result["error"] == nil && result["result"].(map[string]any)["isError"] != true {
		t.Fatalf("restricted MCP read = %v", result)
	}

	gameEnabled(e, false)
	gameSetCompletion(e, id, nil)
	resp, out = e.do("GET", gameProfile, nil)
	e.mustStatus(resp, 404, out)
	gameEnabled(e, true)
	gameSetCompletion(e, id, now)
	if p := gamePlayer(e, 10, 2); len(p["recent"].([]any)) != 3 {
		t.Fatalf("disabled interval changed history: %v", p)
	}
	gameSetCompletion(e, id, nil)
	gamePlayer(e, 0, 1)
}

func TestGameOfTodoWorkspaceAccessAndSharedRewards(t *testing.T) {
	se := newShareEnv(t)
	alice, bob := se.alice, se.bob
	gameEnabled(alice, true)
	ws := createWorkspace(alice, "Work")
	resp, out := alice.do("PATCH", "/api/v1/projects/"+se.project, map[string]any{"workspace_id": ws})
	alice.mustStatus(resp, 200, out)
	now := alice.now.Now().UnixMilli()
	gameSetCompletion(alice, se.task, now)
	gamePlayer(alice, 10, 1)
	addByEmail(alice, bob, "/api/v1/workspaces/"+ws+"/members", "bob@example.com", "member")
	se.share(alice, "bob@example.com", "editor")

	// Sharing relabels the task's scope. A second account can still undo the
	// first account's award on the same task.
	gameSetCompletion(bob, se.task, nil)
	gamePlayer(alice, 0, 1)
	gamePlayer(bob, 0, 1)
	gameSetCompletion(bob, se.task, now)
	gamePlayer(alice, 0, 1)
	personal := bob.newTask(map[string]any{"title": "Sort personal files"})
	gameSetCompletion(bob, personal, now)
	p := gamePlayer(bob, 20, 1)
	if len(p["workspaces"].([]any)) != 2 || len(p["recent"].([]any)) != 2 {
		t.Fatalf("workspace attribution = %v", p)
	}
	for _, entry := range p["workspaces"].([]any) {
		if entry.(map[string]any)["xp"] != float64(10) {
			t.Fatalf("workspace subtotal = %v", entry)
		}
	}
	alice.enableMCP(true)
	token := bob.token("full")
	if got := bob.mcpTool(token, gameTools+"progress-get", map[string]any{"workspaceId": ws}); got["xp"] != float64(10) {
		t.Fatalf("workspace progress = %v", got)
	}
	resp, out = alice.do("PATCH", "/api/v1/workspaces/"+ws+"/members/"+se.ids["bob"], map[string]any{"role": "admin"})
	alice.mustStatus(resp, 200, out)
	resp, out = alice.do("DELETE", "/api/v1/projects/"+se.project+"/members/"+se.ids["bob"], nil)
	alice.mustStatus(resp, 204, out)
	p = gamePlayer(bob, 20, 1)
	if len(p["workspaces"].([]any)) != 2 || len(p["recent"].([]any)) != 1 || p["recent"].([]any)[0].(map[string]any)["workspaceId"] == ws {
		t.Fatalf("revoked project disclosed: %v", p)
	}
	se.share(alice, "bob@example.com", "editor")
	resp, out = alice.do("DELETE", "/api/v1/workspaces/"+ws+"/members/"+se.ids["bob"], nil)
	alice.mustStatus(resp, 204, out)
	p = gamePlayer(bob, 20, 1)
	if len(p["workspaces"].([]any)) != 1 || len(p["recent"].([]any)) != 1 || p["recent"].([]any)[0].(map[string]any)["workspaceId"] == ws {
		t.Fatalf("revoked workspace disclosed: %v", p)
	}
	inaccessible := bob.rpc(token, "tools/call", map[string]any{"name": gameTools + "progress-get", "arguments": map[string]any{"workspaceId": ws}})
	if inaccessible["result"].(map[string]any)["isError"] != true {
		t.Fatalf("revoked workspace MCP access = %v", inaccessible)
	}
	resp, out = alice.do("DELETE", "/api/v1/users/"+se.ids["bob"], map[string]string{"confirmEmail": "bob@example.com"})
	alice.mustStatus(resp, 204, out)
	resp, out = bob.do("GET", gameProfile, nil)
	bob.mustStatus(resp, 401, out)
	var stored int
	if err := alice.db.QueryRow(`SELECT
		(SELECT count(*) FROM gameoftodo_extension_data WHERE plugin='gameoftodo' AND user_id=?1)
		+ (SELECT count(*) FROM gameoftodo_extension_subjects WHERE plugin='gameoftodo' AND user_id=?1)
		+ (SELECT count(*) FROM gameoftodo_extension_deliveries WHERE plugin='gameoftodo' AND user_id=?1)`, se.ids["bob"]).
		Scan(&stored); err != nil || stored != 0 {
		t.Fatalf("deleted account's extension rows = %d, %v", stored, err)
	}
	gameSetCompletion(alice, se.task, nil)
	gamePlayer(alice, 0, 1)
}

func TestGameOfTodoRecurringOfflineAndImport(t *testing.T) {
	e := ownerEnv(t)
	e.now.Freeze(time.Date(2026, 10, 12, 12, 0, 0, 0, time.Local))
	gameEnabled(e, true)
	ws := createWorkspace(e, "Recurring")
	series := e.newTask(map[string]any{"title": "Weekly report", "workspace_id": ws,
		"due": map[string]any{"date": "2026-10-12"}, "recurrence": "every week"})
	complete := func(date string) string {
		t.Helper()
		resp, out := e.do("POST", "/api/v1/tasks/"+series+"/occurrences/"+date+"/complete", nil)
		e.mustStatus(resp, 200, out)
		return out["id"].(string)
	}
	record := complete("2026-10-19")
	second := complete("2026-10-26")
	p := gamePlayer(e, 20, 1)
	for _, entry := range p["recent"].([]any) {
		if entry.(map[string]any)["workspaceId"] != ws {
			t.Fatalf("occurrence workspace = %v", entry)
		}
	}
	ts := e.sync.ServerTS() + 1
	push := func(id string, stamp int64, value any) {
		t.Helper()
		resp, out := e.do("POST", "/api/v1/sync", map[string]any{"device": "offline", "cursor": 0, "ops": []any{
			map[string]any{"id": id, "device": "offline", "entity": "task", "entityId": record,
				"field": "completed_at", "ts": stamp, "value": value},
		}})
		e.mustStatus(resp, 200, out)
	}
	push("reopen", ts, nil)
	push("reopen", ts, nil)
	push("losing-completion", ts-1, ts-1)
	gamePlayer(e, 10, 1)
	push("redo", ts+1, ts+1)
	gamePlayer(e, 20, 1)
	ops := make([]any, 0, 3)
	for i, field := range []struct {
		name  string
		value any
	}{{"completed_at", nil}, {"skipped", true}, {"deleted_at", ts + 5}} {
		ops = append(ops, map[string]any{"device": "offline", "id": "undo-" + field.name,
			"entity": "task", "entityId": second, "field": field.name, "ts": ts + 2 + int64(i), "value": field.value})
	}
	resp, out := e.do("POST", "/api/v1/sync", map[string]any{"device": "offline", "cursor": 0, "ops": ops})
	e.mustStatus(resp, 200, out)
	gamePlayer(e, 10, 1)
	complete("2026-10-26")
	gamePlayer(e, 20, 1)

	resp, out = e.do("DELETE", "/api/v1/tasks/"+record, nil)
	e.mustStatus(resp, 204, out)
	gamePlayer(e, 20, 1)
	job := e.importAndWait("history.csv", []byte("title,completed\nHistorical,true\n"), nil)
	if job["status"] != "done" {
		t.Fatalf("historical import = %v", job)
	}
	gamePlayer(e, 20, 1)
	resp, exported := e.do("GET", "/api/v1/export", nil)
	e.mustStatus(resp, 200, exported)
	tasks := exported["tasks"].([]any)
	var historicalCompleted bool
	for _, entry := range tasks {
		item := entry.(map[string]any)
		if item["title"] == "Historical" {
			historicalCompleted = item["completed_at"] != nil
		}
	}
	if raw, _ := json.Marshal(exported); strings.Contains(string(raw), "ruleVersion") || !historicalCompleted {
		t.Fatalf("unexpected portable export: %s", raw)
	}
}

func TestGameOfTodoKeepsHistoricalXPAfterWorkspaceDeletion(t *testing.T) {
	e := ownerEnv(t)
	gameEnabled(e, true)
	ws := createWorkspace(e, "Temporary")
	id := e.newTask(map[string]any{"title": "Finish the move", "workspace_id": ws})
	gameSetCompletion(e, id, e.now.Now().UnixMilli())
	if p := gamePlayer(e, 10, 1); len(p["recent"].([]any)) != 1 {
		t.Fatalf("award missing: %v", p)
	}
	resp, out := e.do("PATCH", "/api/v1/tasks/"+id, map[string]any{"workspace_id": nil})
	e.mustStatus(resp, 200, out)
	resp, out = e.do("DELETE", "/api/v1/workspaces/"+ws, nil)
	e.mustStatus(resp, 204, out)
	p := gamePlayer(e, 10, 1)
	if len(p["workspaces"].([]any)) != 1 || len(p["recent"].([]any)) != 0 {
		t.Fatalf("deleted workspace visible: %v", p)
	}
	gameSetCompletion(e, id, nil)
	gamePlayer(e, 0, 1)
}
