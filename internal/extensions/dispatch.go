package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
)

type Contribution struct {
	PluginID string
	Method
}

func (r *Registry) Contributions(ctx context.Context, surface string) ([]Contribution, error) {
	if r == nil || r.stopped.Load() {
		return nil, nil
	}
	statuses, err := r.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []Contribution
	for _, status := range statuses {
		if status.State == "enabled" {
			for _, method := range r.plugins[status.ID].plugin.Methods[surface] {
				out = append(out, Contribution{PluginID: status.ID, Method: method})
			}
		}
	}
	return out, nil
}

func (r *Registry) Call(ctx context.Context, user, surface, id, name string, raw json.RawMessage) (any, error) {
	if r == nil || r.stopped.Load() || user == "" {
		return nil, ErrUnavailable
	}
	p := r.plugins[id]
	if p == nil || !p.ready {
		return nil, ErrUnavailable
	}
	methods := p.plugin.Methods[surface]
	i := slices.IndexFunc(methods, func(m Method) bool { return m.Name == name })
	if i < 0 {
		return nil, ErrUnavailable
	}
	method := methods[i]
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if r.stopped.Load() {
		return nil, ErrUnavailable
	}
	enabled, err := isEnabled(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if !enabled {
		return nil, ErrUnavailable
	}
	args, err := method.parse(raw)
	if err != nil {
		return nil, err
	}
	var result any
	err = protect(func() error {
		var err error
		result, err = method.Run(ctx, Data{tx: tx, plugin: id, user: user, write: surface == RESTWrite}, args)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrArguments) {
			return nil, ErrArguments
		}
		r.log.Error("extension method failed", "plugin", id, "method", name, "err", err)
		return nil, ErrExecution
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// Deliver can be used only from the core transaction. The savepoint contains
// both the receipt and the callback's data writes. Ordering follows that
// transaction's event order and the tenant's SQLite writer.
func (r *Registry) Deliver(ctx context.Context, tx *sql.Tx, event Event) {
	if r == nil || r.stopped.Load() || event.ID == "" || event.Actor == "" {
		return
	}
	for _, p := range r.order {
		handler := p.plugin.Events[event.Type]
		if handler == nil {
			continue
		}
		enabled, err := isEnabled(ctx, tx, p.ID)
		if err != nil {
			r.log.Error("extension event state unavailable", "plugin", p.ID, "err", err)
			continue
		}
		if enabled {
			r.deliver(ctx, tx, p.ID, event, handler)
		}
	}
}

func (r *Registry) deliver(ctx context.Context, tx *sql.Tx, id string, event Event, run func(context.Context, Data, Event) error) {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT gameoftodo_extension_event`); err != nil {
		r.log.Error("extension event savepoint failed", "plugin", id, "err", err)
		return
	}
	err := protect(func() error {
		result, err := tx.ExecContext(ctx, `INSERT INTO gameoftodo_extension_receipts(plugin,user_id,event_id) VALUES(?,?,?) ON CONFLICT DO NOTHING`, id, event.Actor, event.ID)
		if err != nil {
			return err
		}
		n, err := result.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		return run(ctx, Data{tx: tx, plugin: id, user: event.Actor, write: true}, event)
	})
	if err != nil {
		r.log.Error("extension event failed", "plugin", id, "err", err)
		if _, rollbackErr := tx.ExecContext(ctx, `ROLLBACK TO gameoftodo_extension_event`); rollbackErr != nil {
			r.log.Error("extension event rollback failed", "plugin", id, "err", rollbackErr)
		}
	}
	if _, releaseErr := tx.ExecContext(ctx, `RELEASE gameoftodo_extension_event`); releaseErr != nil {
		r.log.Error("extension event release failed", "plugin", id, "err", releaseErr)
		return
	}
	if err != nil {
		if _, statusErr := tx.ExecContext(ctx, `UPDATE gameoftodo_extensions SET error='Event handler failed' WHERE plugin=?`, id); statusErr != nil {
			r.log.Error("extension event status failed", "plugin", id, "err", statusErr)
		}
	}
}
