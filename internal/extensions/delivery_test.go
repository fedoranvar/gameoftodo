package extensions_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/store/storetest"
)

func TestDeliveryRetryLimitOrderingAndIsolation(t *testing.T) {
	ctx := t.Context()
	db, _ := storetest.Open(t)
	if _, err := db.Exec(`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`); err != nil {
		t.Fatal(err)
	}
	registry := extensions.New(db, nil)
	type handler = func(context.Context, extensions.Data, extensions.Event) error
	register := func(id string, callback handler) {
		t.Helper()
		plugin := extensions.Plugin{Manifest: json.RawMessage(strings.Replace(manifest, `"id":"example"`, `"id":"`+id+`"`, 1)),
			Events: map[string]handler{extensions.TaskCompleted: callback}}
		if err := registry.Register(plugin); err != nil {
			t.Fatal(err)
		}
	}
	failing := true
	var healthy []string
	register("healthy", func(_ context.Context, _ extensions.Data, e extensions.Event) error {
		healthy = append(healthy, e.ID)
		return nil
	})
	register("unstable", func(ctx context.Context, data extensions.Data, e extensions.Event) error {
		var ids []string
		if _, err := data.Get(ctx, "seen", &ids); err != nil {
			return err
		}
		if err := data.Put(ctx, "seen", append(ids, e.ID)); err != nil {
			return err
		}
		if e.ID == "first" && failing {
			return errors.New("injected partial write")
		}
		return nil
	})
	if err := registry.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	enable := func(id string, on bool) {
		t.Helper()
		if err := registry.SetEnabled(ctx, id, on); err != nil {
			t.Fatal(err)
		}
	}
	enable("healthy", true)
	enable("unstable", true)

	now := time.UnixMilli(123000)
	retry := func(at time.Time) {
		t.Helper()
		if err := registry.RetryEvents(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	event := func(id, entity string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		err = registry.Deliver(ctx, tx, extensions.Event{ID: id, Actor: "u", Type: extensions.TaskCompleted,
			EntityID: entity, ObservedAt: now.UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	event("first", "a")
	event("later", "a")
	event("other", "b")
	if !slices.Equal(healthy, []string{"first", "later", "other"}) {
		t.Fatalf("healthy handler deliveries = %v", healthy)
	}
	state := func(want string) {
		t.Helper()
		var value string
		if err := db.QueryRow(`SELECT value FROM gameoftodo_extension_data WHERE plugin='unstable'`).Scan(&value); err != nil || value != want {
			t.Fatalf("plugin data = %s, %v; want %s", value, err, want)
		}
	}
	state(`["other"]`)
	retry(now)
	attempts := func(want int, parked bool) {
		t.Helper()
		var count int
		var next sql.NullInt64
		err := db.QueryRow(`SELECT attempts,next_attempt FROM gameoftodo_extension_deliveries WHERE plugin='unstable' AND event_id='first'`).Scan(&count, &next)
		if err != nil || count != want || next.Valid == parked {
			t.Fatalf("attempts=%d next=%v err=%v, want %d parked=%v", count, next, err, want, parked)
		}
	}
	attempts(1, false)
	for i, seconds := range []int{1, 3, 7, 15, 31} {
		want := now.Add(time.Duration(seconds) * time.Second)
		next, ok, err := registry.NextEventAttempt(ctx)
		if err != nil || !ok || !next.Equal(want) {
			t.Fatalf("retry scheduled %v (%v, %v), want %v", next, ok, err, want)
		}
		retry(want)
		attempts(i+2, i == 4)
	}
	retry(now.Add(time.Hour))
	attempts(6, true)
	state(`["other"]`)
	if statuses, err := registry.List(ctx); err != nil || !strings.Contains(statuses[1].Error, "retry limit") {
		t.Fatalf("parked delivery status = %v, %v", statuses, err)
	}

	enable("unstable", false)
	retry(now.Add(time.Hour))
	event("disabled", "a")
	state(`["other"]`)
	failing = false
	enable("unstable", true)
	retry(now.Add(time.Hour))
	event("first", "a")
	state(`["other","first","later"]`)
	if statuses, err := registry.List(ctx); err != nil || statuses[1].Error != "" {
		t.Fatalf("recovered delivery status = %v, %v", statuses, err)
	}
}
