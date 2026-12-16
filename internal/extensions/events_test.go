package extensions_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/importer"
	"github.com/OpenTodoApp/opentodo/internal/store/storetest"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

func TestCommittedExtensionTransitions(t *testing.T) {
	ctx := t.Context()
	db, _ := storetest.Open(t)
	if _, err := db.Exec(`INSERT INTO users(id,email,password_hash,created_at) VALUES('u','u@example.com','',0)`); err != nil {
		t.Fatal(err)
	}
	kinds := []string{
		extensions.TaskCreated, extensions.TaskCompleted, extensions.TaskCompletionChanged,
		extensions.TaskDeleted, extensions.TaskRestored, extensions.TaskRecurrenceChanged,
		extensions.HabitCheckinChanged, extensions.HabitTallyChanged, extensions.HabitTargetChanged,
	}
	manifest, err := json.Marshal(extensions.Manifest{ContractVersion: 1, ID: "events", Name: "Events",
		Description: "Test events", Author: "Test", Version: "1.0.0", AppMajor: 1, SDKMajor: 1, Permissions: kinds})
	if err != nil {
		t.Fatal(err)
	}
	var got []extensions.Event
	handlers := map[string]func(context.Context, extensions.Data, extensions.Event) error{}
	for _, kind := range kinds {
		handlers[kind] = func(_ context.Context, _ extensions.Data, event extensions.Event) error {
			got = append(got, event)
			return nil
		}
	}
	registry := extensions.New(db, nil)
	if err := registry.Register(extensions.Plugin{Manifest: manifest, Events: handlers}); err != nil {
		t.Fatal(err)
	}
	if err := registry.Initialize(ctx); err != nil {
		t.Fatal(err)
	}
	if err := registry.SetEnabled(ctx, "events", true); err != nil {
		t.Fatal(err)
	}
	service := opsync.NewService(db)
	now := time.Now().UnixMilli()
	service.SetBeforeCommit(func(ctx context.Context, tx *sql.Tx, changes []opsync.Change) error {
		return registry.DeliverChanges(ctx, tx, changes, now)
	})
	source := "phone"
	next := now - 1000
	ops := func(kind, id string, fields ...string) []opsync.Op {
		var out []opsync.Op
		for i := 0; i < len(fields); i += 2 {
			next++
			out = append(out, opsync.Op{ID: fmt.Sprint(next), Device: source, TS: next,
				Entity: kind, EntityID: id, Field: fields[i], Value: json.RawMessage(fields[i+1])})
		}
		return out
	}
	apply := func(batch []opsync.Op, want ...string) []extensions.Event {
		t.Helper()
		got = nil
		res, err := service.Apply(ctx, "u", batch)
		if err != nil || len(res.Rejected) > 0 {
			t.Fatalf("apply %+v: %v", res, err)
		}
		var names []string
		for _, event := range got {
			names = append(names, event.Type)
			if event.Actor != "u" || event.ScopeID != "user:u" || event.ObservedAt != now || event.Origin != source {
				t.Fatalf("event envelope = %+v", event)
			}
			id := event.Type + ":" + event.OperationID
			if event.Type == extensions.TaskCompleted {
				id = event.OperationID
			}
			if event.ID != id || event.OperationID == "" {
				t.Fatalf("event identity = %+v", event)
			}
		}
		if strings.Join(names, ",") != strings.Join(want, ",") {
			t.Fatalf("events = %v, want %v", names, want)
		}
		return got
	}
	apply(ops("task", "plain", "created_at", "1", "title", `"Plain"`), extensions.TaskCreated)
	first := ops("task", "plain", "completed_at", "123")
	apply(first, extensions.TaskCompleted, extensions.TaskCompletionChanged)
	apply(first)
	apply(ops("task", "plain", "completed_at", "124"))
	// A later winner can reopen the task. Re-completion has its own op ID.
	reopened := apply(ops("task", "plain", "completed_at", "null"), extensions.TaskCompletionChanged)[0]
	if string(reopened.Before) != "124" || string(reopened.After) != "null" {
		t.Fatalf("reopened = %+v", reopened)
	}
	apply(ops("task", "plain", "completed_at", "125"), extensions.TaskCompleted, extensions.TaskCompletionChanged)
	deleted := apply(ops("task", "plain", "deleted_at", "126"), extensions.TaskDeleted)[0]
	if string(deleted.PreviousCompletedAt) != "125" {
		t.Fatalf("deleted completed task = %+v", deleted)
	}
	apply(ops("task", "plain", "deleted_at", "null"), extensions.TaskRestored)

	date := "2026-10-12"
	due := `{"date":"` + date + `"}`
	apply(ops("task", "series", "created_at", "1", "due", due, "recurrence", `"every day"`), extensions.TaskCreated)
	occ := opsync.OccurrenceID("series", date)
	completion := apply(ops("task", occ, "created_at", "1", "series_id", `"series"`, "occurrence_date", `"`+date+`"`,
		"due", due, "completed_at", "24"), extensions.TaskCreated, extensions.TaskCompletionChanged)[1]
	if completion.SeriesID != "series" || completion.OccurrenceDate != date || completion.EntityID != occ {
		t.Fatalf("occurrence = %+v", completion)
	}
	apply(ops("task", occ, "completed_at", "null", "due", `{"date":"2026-10-20"}`), extensions.TaskCompletionChanged)
	again := apply(ops("task", occ, "completed_at", "26"), extensions.TaskCompleted, extensions.TaskCompletionChanged)[1]
	if again.OccurrenceDate != date || again.ID == completion.ID {
		t.Fatalf("rescheduled occurrence = %+v", again)
	}
	apply(ops("task", "series", "recurrence", `"every week"`), extensions.TaskRecurrenceChanged)
	plainSkip := opsync.OccurrenceID("series", "2026-10-19")
	apply(ops("task", plainSkip, "created_at", "24", "series_id", `"series"`, "due", `{"date":"2026-10-19"}`,
		"completed_at", "25", "skipped", "true"), extensions.TaskCreated)
	unskip := apply(ops("task", plainSkip, "skipped", "false"), extensions.TaskCompletionChanged)[0]
	if unskip.Field != "skipped" || unskip.OccurrenceDate != "2026-10-19" {
		t.Fatalf("legacy record without occurrence_date = %+v", unskip)
	}

	apply(ops("task", "habit", "created_at", "1", "due", due, "recurrence", `"every day"`, "habit", "true"), extensions.TaskCreated)
	habit := opsync.OccurrenceID("habit", date)
	skipped := apply(ops("task", habit, "created_at", "1", "series_id", `"habit"`, "due", due,
		"completed_at", "24", "skipped", "true"), extensions.TaskCreated, extensions.HabitCheckinChanged)[1]
	if skipped.HabitState != "skipped" || string(skipped.Before) != `"open"` || skipped.OccurrenceDate != date {
		t.Fatalf("skipped = %+v", skipped)
	}
	tiny := apply(ops("task", habit, "completed_at", "26", "skipped", "false", "tiny", "true"), extensions.HabitCheckinChanged)[0]
	if tiny.HabitState != "tiny" || string(tiny.Before) != `"skipped"` || string(tiny.After) != `"tiny"` {
		t.Fatalf("tiny = %+v", tiny)
	}
	apply(ops("task", habit, "tiny", "false"), extensions.HabitCheckinChanged)
	apply(ops("task", habit, "completed_at", "null"), extensions.HabitCheckinChanged)
	apply(ops("task", "habit", "habit_period", `"week"`, "habit_target", "4", "habit_amount", "5"),
		extensions.HabitTargetChanged, extensions.HabitTargetChanged, extensions.HabitTargetChanged)
	apply(ops("habit_tally", "tally", "series_id", `"habit"`, "date", `"`+date+`"`, "device", `"phone"`,
		"count", "2", "created_at", "1"), extensions.HabitTallyChanged)
	tally := apply(ops("habit_tally", "tally", "count", "0"), extensions.HabitTallyChanged)[0]
	if tally.SeriesID != "habit" || tally.OccurrenceDate != date || string(tally.Before) != "2" || string(tally.After) != "0" {
		t.Fatalf("tally = %+v", tally)
	}
	source = importer.Device
	apply(ops("task", "ordinary-device", "created_at", "1", "completed_at", "2"), extensions.TaskCreated)
	// Check the background importer, including its undo path.
	got = nil
	imports := importer.New(db, service, nil)
	job, err := imports.Start(ctx, "u", []byte("title,completed\nImported,true\n"), importer.Options{})
	if err != nil {
		t.Fatal(err)
	}
	imports.Wait()
	finished, err := imports.Job(ctx, "u", job.ID)
	if err != nil || finished.Status != importer.StatusDone || finished.Totals.Written != 1 || len(got) != 0 {
		t.Fatalf("historic import = %+v, %v, events = %v", finished, err, got)
	}
	if _, err := imports.Undo(ctx, "u", job.ID); err != nil || len(got) != 0 {
		t.Fatalf("undo import: %v, events = %v", err, got)
	}
}
