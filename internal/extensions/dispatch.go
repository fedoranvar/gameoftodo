package extensions

import (
	"context"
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
		result, err = method.Run(ctx, Data{tx: tx, plugin: id, user: user, write: surface == RESTWrite, workspaceRead: slices.Contains(p.Permissions, WorkspaceRead)}, args)
		return err
	})
	if err != nil {
		if errors.Is(err, ErrArguments) {
			return nil, ErrArguments
		}
		if errors.Is(err, ErrUnavailable) {
			return nil, ErrUnavailable
		}
		r.log.Error("extension method failed", "plugin", id, "method", name, "err", err)
		return nil, ErrExecution
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}
