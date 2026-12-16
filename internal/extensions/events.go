package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/OpenTodoApp/opentodo/internal/importer"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/webhook"
)

func knownEvent(kind string) bool {
	switch kind {
	case TaskCompleted, TaskCreated, TaskDeleted, TaskRestored, TaskCompletionChanged,
		TaskRecurrenceChanged, HabitCheckinChanged, HabitTallyChanged, HabitTargetChanged:
		return true
	default:
		return false
	}
}

// DeliverChanges reads only identity and transition fields from the final
// materialized records, inside the same writer transaction as the source ops.
func (r *Registry) DeliverChanges(ctx context.Context, tx *sql.Tx, changes []opsync.Change, observedAt int64) error {
	importing := importer.IsWrite(ctx)
	var subscribed map[string]bool
	var location bool
	for _, change := range changes {
		if !relevantChange(change) {
			continue
		}
		if subscribed == nil {
			var err error
			subscribed, location, err = r.subscribedEvents(ctx, tx)
			if err != nil || len(subscribed) == 0 {
				return err
			}
		}
		legacy := subscribed[TaskCompleted] && change.Entity == "task" && webhook.EventFor(change) == TaskCompleted
		legacyOnly := len(subscribed) == 1 && subscribed[TaskCompleted]
		if !legacy && (legacyOnly || importing) {
			continue
		}
		fields, err := readEventFields(ctx, tx, change)
		if err != nil {
			return err
		}
		base := eventSnapshot(change, fields, observedAt)
		for _, event := range deriveEvents(base, change, fields, legacy, importing) {
			if !subscribed[event.Type] {
				continue
			}
			if location && (event.Type == TaskCompletionChanged || event.Type == TaskDeleted) {
				event.SubjectID, event.WorkspaceID, err = opsync.TaskEventSource(ctx, tx, event.ScopeID, event.EntityID, event.SeriesID)
				if err != nil {
					return err
				}
			}
			if err := r.Deliver(ctx, tx, event); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *Registry) subscribedEvents(ctx context.Context, tx *sql.Tx) (map[string]bool, bool, error) {
	out := map[string]bool{}
	var location bool
	for _, p := range r.order {
		if len(p.plugin.Events) == 0 {
			continue
		}
		enabled, err := isEnabled(ctx, tx, p.ID)
		if err != nil {
			return nil, false, err
		}
		if enabled {
			observesTasks := p.plugin.Events[TaskCompletionChanged] != nil || p.plugin.Events[TaskDeleted] != nil
			location = location || observesTasks && (p.plugin.SubjectEvents || slices.Contains(p.Permissions, WorkspaceRead))
			for kind := range p.plugin.Events {
				out[kind] = true
			}
		}
	}
	return out, location, nil
}

func relevantChange(change opsync.Change) bool {
	var fields []string
	switch change.Entity {
	case "task":
		fields = []string{"created_at", "deleted_at", "completed_at", "skipped", "tiny", "recurrence", "habit_target", "habit_period", "habit_amount"}
	case "habit_tally":
		fields = []string{"count", "deleted_at"}
	}
	for _, field := range fields {
		if _, ok := change.Fields[field]; ok {
			return true
		}
	}
	return false
}

func readEventFields(ctx context.Context, tx *sql.Tx, change opsync.Change) (opsync.Entity, error) {
	rows, err := tx.QueryContext(ctx, `SELECT field,value FROM scope_fields
		WHERE scope_id=? AND entity=? AND entity_id=? AND field IN
			('series_id','occurrence_date','due','recurrence','habit','completed_at',
			'skipped','tiny','created_at','deleted_at','date','count')`, change.ScopeID, change.Entity, change.EntityID)
	if err != nil {
		return nil, err
	}
	fields := opsync.Entity{}
	for rows.Next() {
		var field string
		var value []byte
		if err := rows.Scan(&field, &value); err != nil {
			rows.Close()
			return nil, err
		}
		fields[field] = value
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if series := fields.String("series_id"); change.Entity == "task" && series != "" {
		// An occurrence normally has no habit flag of its own.
		var habit []byte
		err := tx.QueryRowContext(ctx, `SELECT value FROM scope_fields
			WHERE scope_id=? AND entity='task' AND entity_id=? AND field='habit'`,
			change.ScopeID, series).Scan(&habit)
		if err != nil && err != sql.ErrNoRows {
			return nil, err
		}
		if opsync.BoolOf(habit) {
			fields["habit"] = habit
		}
	}
	return fields, nil
}

func eventSnapshot(change opsync.Change, fields opsync.Entity, observedAt int64) Event {
	event := Event{
		Actor: change.UserID, ScopeID: change.ScopeID, EntityID: change.EntityID, EntityType: change.Entity,
		Origin: change.Origin, ObservedAt: observedAt, CompletedAt: fields["completed_at"],
		SeriesID: fields.String("series_id"), OccurrenceDate: fields.String("occurrence_date"),
		Skipped: fields.Bool("skipped"), Recurrence: fields.String("recurrence"), PreviousCompletedAt: previous(change, fields, "completed_at"),
	}
	if fields.Bool("habit") {
		event.HabitState = checkinState(fields["completed_at"], fields["skipped"], fields["tiny"])
	}
	if change.Entity == "habit_tally" {
		event.OccurrenceDate = fields.String("date")
		return event
	}
	if event.SeriesID == "" && event.Recurrence != "" {
		event.SeriesID = change.EntityID
	}
	if event.SeriesID != "" && event.OccurrenceDate == "" {
		var due struct{ Date string }
		_ = json.Unmarshal(fields["due"], &due)
		event.OccurrenceDate = due.Date
	}
	return event
}

func deriveEvents(base Event, change opsync.Change, fields opsync.Entity, legacy, importing bool) []Event {
	var events []Event
	add := func(kind, field string, before, after json.RawMessage) {
		op := change.Fields[field]
		if op.OpID == "" {
			return
		}
		event := base
		event.Type, event.Field, event.OperationID = kind, field, op.OpID
		event.ID = kind + ":" + op.OpID
		if kind == TaskCompleted {
			event.ID = op.OpID
		}
		event.Before, event.After = before, after
		if len(event.Before) == 0 {
			event.Before = json.RawMessage("null")
		}
		if len(event.After) == 0 {
			event.After = json.RawMessage("null")
		}
		events = append(events, event)
	}
	addField := func(kind, field string) {
		op := change.Fields[field]
		add(kind, field, op.From, op.To)
	}

	if legacy {
		addField(TaskCompleted, "completed_at")
	}
	if importing {
		return events
	}
	if change.Entity == "habit_tally" {
		old, next := tallyState(change, fields)
		if !opsync.SameJSON(old, next) {
			field := "count"
			if _, changed := change.Fields["deleted_at"]; changed {
				field = "deleted_at"
			}
			add(HabitTallyChanged, field, old, next)
		}
		return events
	}
	created := webhook.EventFor(change) == TaskCreated
	if created {
		addField(TaskCreated, "created_at")
	}
	if op, changed := change.Fields["deleted_at"]; changed {
		switch {
		case opsync.IsNull(op.From) && !opsync.IsNull(op.To):
			addField(TaskDeleted, "deleted_at")
		case !opsync.IsNull(op.From) && opsync.IsNull(op.To):
			addField(TaskRestored, "deleted_at")
		}
	}
	if !created {
		addField(TaskRecurrenceChanged, "recurrence")
		if fields.Bool("habit") {
			for _, field := range []string{"habit_period", "habit_target", "habit_amount"} {
				addField(HabitTargetChanged, field)
			}
		}
	}
	if !opsync.IsNull(fields["deleted_at"]) {
		return events
	}
	if fields.Bool("habit") {
		before, after, field := checkinTransition(change, fields, created)
		if before != after {
			add(HabitCheckinChanged, field, opsync.JSONOf(before), opsync.JSONOf(after))
		}
	} else if !created || fields.String("series_id") != "" {
		before, after := previous(change, fields, "completed_at"), fields["completed_at"]
		field := "completed_at"
		if opsync.IsNull(before) == opsync.IsNull(after) {
			field = "skipped"
		}
		if opsync.BoolOf(previous(change, fields, "skipped")) {
			before = nil
		}
		if fields.Bool("skipped") {
			after = nil
		}
		if opsync.IsNull(before) != opsync.IsNull(after) {
			add(TaskCompletionChanged, field, before, after)
		}
	}
	return events
}

func previous(change opsync.Change, fields opsync.Entity, field string) json.RawMessage {
	if op, ok := change.Fields[field]; ok {
		return op.From
	}
	return fields[field]
}

func checkinState(completed, skipped, tiny json.RawMessage) string {
	switch {
	case opsync.IsNull(completed):
		return "open"
	case opsync.BoolOf(skipped):
		return "skipped"
	case opsync.BoolOf(tiny):
		return "tiny"
	default:
		return "full"
	}
}

func checkinTransition(change opsync.Change, fields opsync.Entity, created bool) (before, after, field string) {
	before = "open"
	if !created {
		before = checkinState(previous(change, fields, "completed_at"), previous(change, fields, "skipped"), previous(change, fields, "tiny"))
	}
	after = checkinState(fields["completed_at"], fields["skipped"], fields["tiny"])
	switch {
	case before == "open" || after == "open":
		field = "completed_at"
	case before == "skipped" || after == "skipped":
		field = "skipped"
	default:
		field = "tiny"
	}
	return before, after, field
}

func tallyState(change opsync.Change, fields opsync.Entity) (before, after json.RawMessage) {
	before, after = json.RawMessage("0"), json.RawMessage("0")
	if count := previous(change, fields, "count"); !opsync.IsNull(count) && opsync.IsNull(previous(change, fields, "deleted_at")) {
		before = count
	}
	if !opsync.IsNull(fields["count"]) && opsync.IsNull(fields["deleted_at"]) {
		after = fields["count"]
	}
	return before, after
}
