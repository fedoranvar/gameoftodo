package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

const maxAttempts = 6

// A failed head holds subsequent events for that subject, including reversals.
// Different subjects and different subscribers can continue independently.
const dueDeliveries = `
	FROM gameoftodo_extension_deliveries d
	WHERE d.plugin=? AND d.delivered=0 AND d.next_attempt IS NOT NULL
	AND EXISTS (SELECT 1 FROM gameoftodo_extensions p WHERE p.plugin=d.plugin AND p.enabled=1)
	AND NOT EXISTS (SELECT 1 FROM gameoftodo_extension_deliveries older
		WHERE older.plugin=d.plugin AND (? OR older.user_id=d.user_id) AND older.stream=d.stream
		AND older.delivered=0 AND older.seq<d.seq)`

// Deliver captures an event in the source transaction and attempts the head of
// an idle stream. Only queue/storage errors can abort the source transaction.
func (r *Registry) Deliver(ctx context.Context, tx *sql.Tx, event Event) error {
	if r == nil || event.ID == "" || event.Actor == "" {
		return nil
	}
	if r.stopped.Load() {
		return ErrUnavailable
	}
	if event.ObservedAt == 0 {
		event.ObservedAt = time.Now().UnixMilli()
	}
	for _, p := range r.order {
		if p.plugin.Events[event.Type] == nil {
			continue
		}
		captured := event
		if !slices.Contains(p.Permissions, WorkspaceRead) {
			captured.WorkspaceID = ""
		}
		if !p.plugin.SubjectEvents {
			captured.SubjectID = ""
		}
		payload, err := json.Marshal(captured)
		if err != nil {
			return err
		}
		if err := r.enqueue(ctx, tx, p, captured, deliveryStream(p, captured), string(payload)); err != nil {
			return fmt.Errorf("queue extension %s event: %w", p.ID, err)
		}
	}
	return nil
}

func eventStream(event Event) string {
	subject := event.EntityID
	kind := event.EntityType
	date := ""
	if event.SeriesID != "" && event.OccurrenceDate != "" && event.Type != TaskRecurrenceChanged && event.Type != HabitTargetChanged {
		kind, subject, date = "occurrence", event.SeriesID, event.OccurrenceDate
	}
	if subject == "" {
		subject = event.ID
	}
	b, _ := json.Marshal([4]string{event.ScopeID, kind, subject, date})
	return string(b)
}

func deliveryStream(p *entry, event Event) string {
	if p.plugin.SubjectEvents && event.SubjectID != "" {
		date := ""
		if event.SeriesID != "" {
			date = event.OccurrenceDate
		}
		b, _ := json.Marshal([3]string{event.EntityType, event.SubjectID, date})
		return string(b)
	}
	return eventStream(event)
}

func (r *Registry) enqueue(ctx context.Context, tx *sql.Tx, p *entry, event Event, stream, payload string) error {
	// Stage 1 receipts predate the outbox. Keep their namespace for legacy
	// events so upgrading or restoring an original receipt cannot recount it.
	var seq int64
	err := tx.QueryRowContext(ctx, `INSERT INTO gameoftodo_extension_deliveries
		(plugin,user_id,stream,event_type,event_id,payload,next_attempt)
		SELECT p.plugin,?,?,?,?,?,0 FROM gameoftodo_extensions p WHERE p.plugin=? AND p.enabled=1
		AND NOT EXISTS (SELECT 1 FROM gameoftodo_extension_receipts
			WHERE ?='task.completed' AND plugin=p.plugin AND user_id=? AND event_id=?)
		ON CONFLICT(plugin,user_id,event_type,event_id) DO NOTHING RETURNING seq`,
		event.Actor, stream, event.Type, event.ID, payload, p.ID, event.Type, event.Actor, event.ID).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	var head bool
	if err := tx.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT 1 FROM gameoftodo_extension_deliveries
		WHERE plugin=? AND (? OR user_id=?) AND stream=? AND delivered=0 AND seq<?)`, p.ID, p.plugin.SubjectEvents, event.Actor, stream, seq).Scan(&head); err != nil || !head {
		return err
	}
	return r.attempt(ctx, tx, p, event, seq, 0, event.ObservedAt)
}

func (r *Registry) attempt(ctx context.Context, tx *sql.Tx, p *entry, event Event, seq int64, attempts int, now int64) error {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT gameoftodo_extension_event`); err != nil {
		return err
	}
	alreadyDelivered := false
	if event.Type == TaskCompleted {
		result, err := tx.ExecContext(ctx, `INSERT INTO gameoftodo_extension_receipts(plugin,user_id,event_id)
			VALUES(?,?,?) ON CONFLICT DO NOTHING`, p.ID, event.Actor, event.ID)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil {
			return err
		}
		alreadyDelivered = n == 0
	}
	run := p.plugin.Events[event.Type]
	runErr := protect(func() error {
		if alreadyDelivered {
			return nil
		}
		if run == nil {
			return ErrUnavailable
		}
		event.Before = slices.Clone(event.Before)
		event.After = slices.Clone(event.After)
		event.CompletedAt = slices.Clone(event.CompletedAt)
		event.PreviousCompletedAt = slices.Clone(event.PreviousCompletedAt)
		data := Data{tx: tx, plugin: p.ID, user: event.Actor, write: true, processedAt: now}
		if p.plugin.SubjectEvents {
			data.subject = deliveryStream(p, event)
		}
		return run(ctx, data, event)
	})
	if runErr != nil {
		if _, err := tx.ExecContext(ctx, `ROLLBACK TO gameoftodo_extension_event`); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `RELEASE gameoftodo_extension_event`); err != nil {
		return err
	}
	attempts++
	if runErr == nil {
		_, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extension_deliveries SET delivered=1, attempts=?,next_attempt=NULL WHERE seq=?`, attempts, seq)
		return err
	}
	var next sql.NullInt64
	if attempts < maxAttempts {
		delay := time.Second * (1 << (attempts - 1))
		next = sql.NullInt64{Int64: now + delay.Milliseconds(), Valid: true}
	}
	r.log.Error("extension event failed", "plugin", p.ID, "event", event.ID, "type", event.Type,
		"attempt", attempts, "parked", !next.Valid, "err", runErr)
	_, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extension_deliveries SET attempts=?,next_attempt=? WHERE seq=?`, attempts, next, seq)
	return err
}

func (r *Registry) NextEventAttempt(ctx context.Context) (time.Time, bool, error) {
	var next sql.NullInt64
	for _, p := range r.order {
		var at sql.NullInt64
		if err := r.db.QueryRowContext(ctx, `SELECT min(d.next_attempt)`+dueDeliveries, p.ID, p.plugin.SubjectEvents).Scan(&at); err != nil {
			return time.Time{}, false, err
		}
		if at.Valid && (!next.Valid || at.Int64 < next.Int64) {
			next = at
		}
	}
	return time.UnixMilli(next.Int64), next.Valid, nil
}

// RetryEvents makes a bounded pass, committing each attempt independently.
func (r *Registry) RetryEvents(ctx context.Context, now time.Time) error {
	var failures []error
	for _, p := range r.order {
		for range 32 {
			found, err := r.retryEvent(ctx, p, now.UnixMilli())
			if err != nil {
				failures = append(failures, fmt.Errorf("retry extension %s event: %w", p.ID, err))
				break
			}
			if !found {
				break
			}
		}
	}
	return errors.Join(failures...)
}

func (r *Registry) retryEvent(ctx context.Context, p *entry, now int64) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	if r.stopped.Load() {
		return false, nil
	}
	var seq int64
	var attempts int
	var payload []byte
	err = tx.QueryRowContext(ctx, `SELECT d.seq,d.attempts,d.payload`+dueDeliveries+
		` AND d.next_attempt<=? ORDER BY d.seq LIMIT 1`, p.ID, p.plugin.SubjectEvents, now).Scan(&seq, &attempts, &payload)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var event Event
	if err := json.Unmarshal(payload, &event); err != nil {
		return false, err
	}
	if err := r.attempt(ctx, tx, p, event, seq, attempts, now); err != nil {
		return false, err
	}
	return true, tx.Commit()
}
