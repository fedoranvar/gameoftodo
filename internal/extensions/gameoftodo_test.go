package extensions_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/OpenTodoApp/opentodo/extensions/gameoftodo"
	"github.com/OpenTodoApp/opentodo/extensions/sdk"
	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/store"
)

func TestGameOfTodoRetriesAcrossAccountsAndRestarts(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := store.Migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO users(id,email,password_hash,created_at)
		VALUES('alice','alice@example.com','',1),('bob','bob@example.com','',1)`); err != nil {
		t.Fatal(err)
	}
	install := func(fail bool) *extensions.Registry {
		t.Helper()
		p := gameoftodo.Plugin()
		if fail {
			original := p.Events[sdk.TaskCompletionChanged]
			p.Events[sdk.TaskCompletionChanged] = func(ctx context.Context, data sdk.Data, event sdk.Event) error {
				if err := original(ctx, data, event); err != nil {
					return err
				}
				if event.ID == "complete" {
					return errors.New("injected failure after ledger write")
				}
				return nil
			}
		}
		registry := extensions.New(db, nil)
		if err := registry.Register(p); err != nil {
			t.Fatal(err)
		}
		if err := registry.Initialize(ctx); err != nil {
			t.Fatal(err)
		}
		return registry
	}
	registry := install(true)
	enable := func(on bool) {
		t.Helper()
		if err := registry.SetEnabled(ctx, "gameoftodo", on); err != nil {
			t.Fatal(err)
		}
	}
	enable(true)
	timestamp := time.UnixMilli(5000)
	deliver := func(id, actor, after string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := registry.Deliver(ctx, tx, sdk.Event{ID: id, Actor: actor, Type: sdk.TaskCompletionChanged,
			EntityType: "task", EntityID: "task", WorkspaceID: "work", ScopeID: "project:test",
			ObservedAt: timestamp.UnixMilli(), After: json.RawMessage(after)}); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	history := func(want int) {
		t.Helper()
		var count int
		if err := db.QueryRow(`SELECT count(*) FROM gameoftodo_extension_data
			WHERE plugin='gameoftodo' AND key LIKE 'ledger/%'`).Scan(&count); err != nil || count != want {
			t.Fatalf("journal length = %d, want %d: %v", count, want, err)
		}
	}
	deliver("complete", "alice", "5000")
	deliver("reopen", "bob", "null")
	history(0)

	enable(false)
	deliver("disabled", "alice", "5000")
	registry.Shutdown(ctx)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	registry = install(false)
	now := timestamp.Add(3 * time.Second)
	if err := registry.RetryEvents(ctx, now); err != nil {
		t.Fatal(err)
	}
	history(0)
	enable(true)
	if err := registry.RetryEvents(ctx, now); err != nil {
		t.Fatal(err)
	}
	deliver("complete", "alice", "5000")
	deliver("reopen", "bob", "null")
	history(2)
	var xp, workspaceXP, rebuilt, processed int64
	if err := db.QueryRow(`SELECT json_extract(value,'$.xp'), json_extract(value,'$.workspaces.work'),
		(SELECT SUM(json_extract(value,'$.xp')) FROM gameoftodo_extension_data WHERE key LIKE 'ledger/%'),
		(SELECT max(json_extract(value,'$.processedAt')) FROM gameoftodo_extension_data WHERE key LIKE 'ledger/%')
		FROM gameoftodo_extension_data WHERE user_id='alice' AND key='totals'`).Scan(&xp, &workspaceXP, &rebuilt, &processed); err != nil {
		t.Fatal(err)
	}
	if xp != 0 || workspaceXP != rebuilt || rebuilt != 0 || processed != now.UnixMilli() {
		t.Fatalf("derived totals = %d, %d, ledger = %d, processed at %d", xp, workspaceXP, rebuilt, processed)
	}
	var deliveries int
	if err := db.QueryRow(`SELECT count(*) FROM gameoftodo_extension_deliveries WHERE delivered=1`).Scan(&deliveries); err != nil || deliveries != 2 {
		t.Fatalf("successful deliveries = %d, want 2: %v", deliveries, err)
	}
}
