package backup

import (
	"encoding/json"

	"github.com/OpenTodoApp/opentodo/extensions/gameoftodo"
	"testing"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/extensions/demo"
	"github.com/OpenTodoApp/opentodo/internal/store"
)

func TestRestoreArchiveWithExtensions(t *testing.T) {
	e := newTestEnv(t)
	user := seed(t, e)
	ctx := t.Context()
	open := func(dbRegistry *extensions.Registry) {
		t.Helper()
		if err := dbRegistry.Register(demo.Plugin()); err != nil {
			t.Fatal(err)
		}
		if err := dbRegistry.Initialize(ctx); err != nil {
			t.Fatal(err)
		}
	}
	registry := extensions.New(e.db, nil)
	open(registry)
	if err := registry.SetEnabled(ctx, "demo", true); err != nil {
		t.Fatal(err)
	}
	delivery := func(registry *extensions.Registry, id string) {
		t.Helper()
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := registry.Deliver(ctx, tx, extensions.Event{ID: id, Actor: user, Type: extensions.TaskCompleted}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	delivery(registry, "original-event")
	// Stage 1 archives have only the receipt, with no row in the outbox.
	if _, err := e.db.Exec(`DROP TABLE gameoftodo_extension_deliveries`); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetEnabled(ctx, "demo", false); err != nil {
		t.Fatal(err)
	}
	archive := backupOnce(t, e, "")
	registry.Shutdown(ctx)
	if err := e.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(RestoreOptions{DataDir: e.dir, Archive: archive}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.db = db
	defer e.db.Close()
	registry = extensions.New(e.db, nil)
	open(registry)
	list, err := registry.List(ctx)
	if err != nil || len(list) != 1 || list[0].State != "disabled" {
		t.Fatalf("restored registry = %v, %v", list, err)
	}
	if err := registry.SetEnabled(ctx, "demo", true); err != nil {
		t.Fatal(err)
	}
	delivery(registry, "original-event")
	out, err := registry.Call(ctx, user, extensions.RESTRead, "demo", "stats", nil)
	if err != nil || out == nil {
		t.Fatalf("restored stats = %v, %v", out, err)
	}
	var n int
	if err := e.db.QueryRow(`SELECT json_extract(value,'$.completed') FROM gameoftodo_extension_data WHERE plugin='demo' AND user_id=?`, user).Scan(&n); err != nil || n != 1 {
		t.Fatalf("restored completion count = %d, %v", n, err)
	}
}

func TestRestoreArchiveWithGameOfTodo(t *testing.T) {
	e := newTestEnv(t)
	user := seed(t, e)
	ctx := t.Context()
	open := func() *extensions.Registry {
		t.Helper()
		r := extensions.New(e.db, nil)
		if err := r.Register(gameoftodo.Plugin()); err != nil {
			t.Fatal(err)
		}
		if err := r.Initialize(ctx); err != nil {
			t.Fatal(err)
		}
		return r
	}
	registry := open()
	if err := registry.SetEnabled(ctx, "gameoftodo", true); err != nil {
		t.Fatal(err)
	}
	set := func(id, after string) {
		t.Helper()
		tx, err := e.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		event := extensions.Event{ID: id, Actor: user, EntityID: "t1", EntityType: "task",
			Type: extensions.TaskCompletionChanged, ScopeID: "user:" + user, WorkspaceID: store.DefaultWorkspaceID(user),
			ObservedAt: 123, After: json.RawMessage(after)}
		if err := registry.Deliver(ctx, tx, event); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	set("complete", "123")
	archive := backupOnce(t, e, "")
	registry.Shutdown(ctx)
	if err := e.db.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(RestoreOptions{DataDir: e.dir, Archive: archive}); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(e.dir)
	if err != nil {
		t.Fatal(err)
	}
	e.db = db
	defer e.db.Close()
	registry = open()
	set("complete", "123")
	if _, err := db.Exec(`DELETE FROM gameoftodo_extension_data WHERE plugin='gameoftodo' AND key='totals'`); err != nil {
		t.Fatal(err)
	}
	out, err := registry.Call(ctx, user, extensions.RESTRead, "gameoftodo", "player-get", nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	var profile struct{ Progress struct{ XP int } }
	if err := json.Unmarshal(raw, &profile); err != nil || profile.Progress.XP != 10 {
		t.Fatalf("journal-derived player = %s: %v", raw, err)
	}
	set("reopen", "null")
	var sum, count int
	if err := db.QueryRow(`SELECT sum(json_extract(value,'$.xp')), count(*)
		FROM gameoftodo_extension_data WHERE plugin='gameoftodo' AND key LIKE 'ledger/%' AND user_id=?`, user).
		Scan(&sum, &count); err != nil || sum != 0 || count != 2 {
		t.Fatalf("restored journal = %d XP in %d entries, %v", sum, count, err)
	}
}
