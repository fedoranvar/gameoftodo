package extensions_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/store/storetest"
)

const manifest = `{"contractVersion":1,"id":"example","name":"Example","description":"Example extension","version":"1.0.0","author":"Test","appMajor":1,"sdkMajor":1,"dependencies":[],"permissions":["task.completed","rest.read"]}`

func TestLifecycleMigrationAndEventIsolation(t *testing.T) {
	ctx := t.Context()
	db, _ := storetest.Open(t)
	if _, err := db.Exec(`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`); err != nil {
		t.Fatal(err)
	}
	var calls []string
	hook := func(name string) func(context.Context) error {
		return func(context.Context) error { calls = append(calls, name); return nil }
	}
	key := "original"
	plugin := extensions.Plugin{
		Manifest:   json.RawMessage(manifest),
		Initialize: hook("initialize"), Enable: hook("enable"), Disable: hook("disable"), Shutdown: hook("shutdown"),
		Events: map[string]func(context.Context, extensions.Data, extensions.Event) error{
			extensions.TaskCompleted: func(ctx context.Context, data extensions.Data, e extensions.Event) error {
				var n int
				_, err := data.Get(ctx, key, &n)
				if err != nil {
					return err
				}
				if err := data.Put(ctx, key, n+1); err != nil {
					return err
				}
				if e.ID == "panic" {
					panic("deliberate test failure")
				}
				return nil
			},
		},
		Methods: map[string][]extensions.Method{extensions.RESTRead: {{
			Name: "count", Description: "Get the count",
			Run: func(ctx context.Context, data extensions.Data, _ map[string]json.RawMessage) (any, error) {
				var n int
				_, err := data.Get(ctx, key, &n)
				return n, err
			},
		}}},
	}
	makeRegistry := func(p extensions.Plugin) *extensions.Registry {
		t.Helper()
		r := extensions.New(db, nil)
		if err := r.Register(p); err != nil {
			t.Fatal(err)
		}
		if err := r.Register(p); err == nil {
			t.Fatal("duplicate plugin accepted")
		}
		future := p
		future.Manifest = json.RawMessage(strings.ReplaceAll(strings.ReplaceAll(manifest, `"id":"example"`, `"id":"future"`), `"contractVersion":1`, `"contractVersion":2`))
		if err := r.Register(future); err != nil {
			t.Fatal(err)
		}
		if err := r.Initialize(ctx); err != nil {
			t.Fatal(err)
		}
		if err := r.SetEnabled(ctx, "future", true); !errors.Is(err, extensions.ErrConflict) {
			t.Fatalf("unsupported manifest enabled: %v", err)
		}
		return r
	}
	registry := makeRegistry(plugin)
	set := func(on bool) {
		t.Helper()
		if err := registry.SetEnabled(ctx, "example", on); err != nil {
			t.Fatal(err)
		}
	}
	deliver := func(ids ...string) {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		for _, id := range ids {
			if err := registry.Deliver(ctx, tx, extensions.Event{ID: id, Actor: "u", Type: extensions.TaskCompleted}); err != nil {
				t.Fatal(err)
			}
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want int) {
		t.Helper()
		got, err := registry.Call(ctx, "u", extensions.RESTRead, "example", "count", nil)
		if err != nil || got != want {
			t.Fatalf("count = %v, err = %v, want %d", got, err, want)
		}
	}
	set(true)
	deliver("first", "first", "panic", "second")
	check(2)
	status, err := registry.List(ctx)
	if err != nil || status[0].Error != "Event handler failed" {
		t.Fatalf("event error status: %v, %v", status, err)
	}
	set(false)
	deliver("disabled")
	if _, err := registry.Call(ctx, "u", extensions.RESTRead, "example", "count", nil); !errors.Is(err, extensions.ErrUnavailable) {
		t.Fatalf("disabled method: %v", err)
	}
	set(true)
	check(2)
	registry.Shutdown(ctx)
	if got := strings.Join(calls, ","); got != "initialize,enable,disable,enable,shutdown" {
		t.Fatalf("lifecycle %s", got)
	}

	plugin.Migrations = []func(context.Context, extensions.Migration) error{
		func(ctx context.Context, migration extensions.Migration) error {
			return migration.RenameKey(ctx, "original", "renamed")
		},
	}
	key = "renamed"
	registry = makeRegistry(plugin)
	defer registry.Shutdown(ctx)
	check(2)
	deliver("second", "third")
	check(3)
	registry.Shutdown(ctx)

	oldPlugin := plugin
	plugin.Migrations = append([]func(context.Context, extensions.Migration) error{}, oldPlugin.Migrations...)
	plugin.Migrations = append(plugin.Migrations, func(ctx context.Context, migration extensions.Migration) error {
		if err := migration.RenameKey(ctx, "renamed", "lost"); err != nil {
			return err
		}
		return errors.New("deliberate migration failure")
	})
	failed := makeRegistry(plugin)
	if _, err := failed.Call(ctx, "u", extensions.RESTRead, "example", "count", nil); !errors.Is(err, extensions.ErrUnavailable) {
		t.Fatalf("failed migration exposed plugin data: %v", err)
	}
	registry = makeRegistry(oldPlugin)
	defer registry.Shutdown(ctx)
	check(3)
}

func TestExtensionDependencies(t *testing.T) {
	db, _ := storetest.Open(t)
	ctx := t.Context()
	registry := extensions.New(db, nil)
	for _, raw := range []string{
		manifest,
		strings.ReplaceAll(strings.ReplaceAll(manifest, `"id":"example"`, `"id":"child"`), `"dependencies":[]`, `"dependencies":["example"]`),
		strings.ReplaceAll(strings.ReplaceAll(manifest, `"id":"example"`, `"id":"missing"`), `"dependencies":[]`, `"dependencies":["absent"]`),
	} {
		if err := registry.Register(extensions.Plugin{Manifest: json.RawMessage(raw)}); err != nil {
			t.Fatal(err)
		}
	}
	if err := registry.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	for _, step := range []struct {
		id   string
		on   bool
		want error
	}{
		{"missing", true, extensions.ErrConflict},
		{"child", true, extensions.ErrConflict},
		{"example", true, nil},
		{"child", true, nil},
		{"example", false, extensions.ErrConflict},
		{"child", false, nil},
		{"example", false, nil},
	} {
		if err := registry.SetEnabled(ctx, step.id, step.on); !errors.Is(err, step.want) {
			t.Fatalf("change state of %s to %v: got %v, want %v", step.id, step.on, err, step.want)
		}
	}
}
