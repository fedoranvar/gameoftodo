package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"sync/atomic"
)

type entry struct {
	Manifest
	plugin Plugin
	reason string
	ready  bool
}

// Registry is assembled before requests start. State transitions and calls
// serialize through the same SQLite writer that owns extension storage.
type Registry struct {
	db      *sql.DB
	log     *slog.Logger
	plugins map[string]*entry
	order   []*entry
	sealed  bool
	stopped atomic.Bool
	mu      sync.Mutex
	changed chan struct{}
}

func New(db *sql.DB, log *slog.Logger) *Registry {
	if log == nil {
		log = slog.Default()
	}
	return &Registry{db: db, log: log, plugins: map[string]*entry{}, changed: make(chan struct{})}
}

func (r *Registry) Register(p Plugin) error {
	if r.sealed {
		return errors.New("extension registry already initialized")
	}
	var m Manifest
	if err := json.Unmarshal(p.Manifest, &m); err != nil {
		return err
	}
	if !slug.MatchString(m.ID) || m.Name == "" || m.Author == "" || m.Description == "" || !version.MatchString(m.Version) {
		return errors.New("invalid plugin manifest")
	}
	if r.plugins[m.ID] != nil {
		return fmt.Errorf("duplicate plugin %q", m.ID)
	}
	if p.SubjectEvents && !slices.Contains(m.Permissions, SubjectStorage) {
		return fmt.Errorf("missing permission %s in %s", SubjectStorage, m.ID)
	}
	for name, callback := range p.Events {
		if !knownEvent(name) || callback == nil || !slices.Contains(m.Permissions, name) {
			return fmt.Errorf("invalid event %q in %s", name, m.ID)
		}
	}
	for surface, methods := range p.Methods {
		switch surface {
		case RESTRead, RESTWrite, MCPTool, MCPResource, MCPPrompt:
		default:
			return fmt.Errorf("unknown surface %q", surface)
		}
		if !slices.Contains(m.Permissions, surface) {
			return fmt.Errorf("missing permission %q in %s", surface, m.ID)
		}
		seen := map[string]bool{}
		for _, method := range methods {
			if !slug.MatchString(method.Name) || method.Run == nil || method.Description == "" || seen[method.Name] {
				return fmt.Errorf("invalid or duplicate method %q in %s", method.Name, m.ID)
			}
			if (surface == MCPResource || surface == RESTRead) && len(method.Arguments) != 0 {
				return fmt.Errorf("%s method %s cannot take arguments", surface, method.Name)
			}
			for _, arg := range method.Arguments {
				if arg.Type != "string" && (surface == MCPPrompt || (arg.Type != "boolean" && arg.Type != "integer")) {
					return fmt.Errorf("unsupported argument type %q for %s", arg.Type, method.Name)
				}
			}
			seen[method.Name] = true
		}
	}
	r.plugins[m.ID] = &entry{Manifest: m, plugin: p}
	return nil
}

func (r *Registry) Initialize(ctx context.Context) error {
	if r.sealed {
		return errors.New("extension registry already initialized")
	}
	r.sealed = true
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, schema); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	visiting := map[string]bool{}
	var visit func(*entry) bool
	visit = func(p *entry) bool {
		if p.ready {
			return true
		}
		if p.reason != "" {
			return false
		}
		if visiting[p.ID] {
			p.reason = "Dependency cycle"
			return false
		}
		if p.ContractVersion != ContractVersion || p.SDKMajor != SDKMajor || p.AppMajor != AppMajor {
			p.reason = "Unsupported application, SDK or manifest version"
			return false
		}
		visiting[p.ID] = true
		defer delete(visiting, p.ID)
		for _, id := range p.Dependencies {
			if dep := r.plugins[id]; dep == nil || !visit(dep) {
				p.reason = "Dependency unavailable: " + id
				return false
			}
		}
		if err := r.initializePlugin(ctx, p); err != nil {
			r.log.Error("extension initialization failed", "plugin", p.ID, "err", err)
			p.reason = "Initialization or storage migration failed"
			return false
		}
		p.ready = true
		r.order = append(r.order, p)
		return true
	}
	for _, id := range slices.Sorted(maps.Keys(r.plugins)) {
		visit(r.plugins[id])
	}
	return nil
}

func (r *Registry) initializePlugin(ctx context.Context, p *entry) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO gameoftodo_extensions(plugin) VALUES(?) ON CONFLICT DO NOTHING`, p.ID); err != nil {
		return err
	}
	if err := protect(func() error { return migrate(ctx, tx, p) }); err != nil {
		return err
	}
	if err := lifecycle(ctx, p.plugin.Initialize); err != nil {
		return err
	}
	enabled, err := isEnabled(ctx, tx, p.ID)
	if err != nil {
		return err
	}
	if enabled {
		err = checkDependencies(ctx, tx, p)
		if err == nil {
			err = lifecycle(ctx, p.plugin.Enable)
		}
		if err != nil {
			r.log.Error("extension enable on startup failed", "plugin", p.ID, "err", err)
			if _, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extensions SET enabled=0,error='Activation failed' WHERE plugin=?`, p.ID); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

func lifecycle(ctx context.Context, f func(context.Context) error) error {
	if f == nil {
		return nil
	}
	return protect(func() error { return f(ctx) })
}

func protect(f func() error) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("plugin panicked: %v", v)
		}
	}()
	return f()
}

func isEnabled(ctx context.Context, tx *sql.Tx, id string) (bool, error) {
	var enabled bool
	err := tx.QueryRowContext(ctx, `SELECT enabled FROM gameoftodo_extensions WHERE plugin=?`, id).Scan(&enabled)
	return enabled, err
}

func checkDependencies(ctx context.Context, tx *sql.Tx, p *entry) error {
	for _, id := range p.Dependencies {
		enabled, err := isEnabled(ctx, tx, id)
		if err != nil {
			return err
		}
		if !enabled {
			return fmt.Errorf("%w: enable %s first", ErrConflict, id)
		}
	}
	return nil
}

func (r *Registry) SetEnabled(ctx context.Context, id string, on bool) error {
	p := r.plugins[id]
	if p == nil || r.stopped.Load() {
		return ErrUnavailable
	}
	if !p.ready {
		return fmt.Errorf("%w: %s", ErrConflict, p.reason)
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if r.stopped.Load() {
		return ErrUnavailable
	}
	enabled, err := isEnabled(ctx, tx, id)
	if err != nil || enabled == on {
		return err
	}
	var message string
	var callback func(context.Context) error
	if on {
		if err := checkDependencies(ctx, tx, p); err != nil {
			return err
		}
		callback, message = p.plugin.Enable, "Activation failed"
	} else {
		for _, other := range r.order {
			if !slices.Contains(other.Dependencies, id) {
				continue
			}
			active, err := isEnabled(ctx, tx, other.ID)
			if err != nil {
				return err
			}
			if active {
				return fmt.Errorf("%w: disable %s first", ErrConflict, other.ID)
			}
		}
		callback, message = p.plugin.Disable, "Deactivation hook failed"
	}
	hookErr := lifecycle(ctx, callback)
	if hookErr == nil {
		message = ""
	} else {
		r.log.Error("extension lifecycle hook failed", "plugin", p.ID, "err", hookErr)
	}
	// A broken deactivation hook must still let the owner turn off a plugin.
	target := on && hookErr == nil
	if _, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extensions SET enabled=?,error=? WHERE plugin=?`, target, message, id); err != nil {
		return err
	}
	if target {
		if _, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extension_deliveries SET attempts=0,next_attempt=0
			WHERE plugin=? AND delivered=0 AND next_attempt IS NULL`, id); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if target != enabled {
		r.signal()
	}
	if hookErr != nil {
		return fmt.Errorf("%w: %s", ErrExecution, message)
	}
	return nil
}

func (r *Registry) List(ctx context.Context) ([]Status, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT p.plugin,p.enabled,CASE
		WHEN p.error != '' THEN p.error
		WHEN EXISTS (SELECT 1 FROM gameoftodo_extension_deliveries d
			WHERE d.plugin=p.plugin AND d.delivered=0 AND d.next_attempt IS NULL) THEN 'Event handler failed (retry limit reached)'
		WHEN EXISTS (SELECT 1 FROM gameoftodo_extension_deliveries d
			WHERE d.plugin=p.plugin AND d.delivered=0 AND d.attempts>0) THEN 'Event handler failed'
		ELSE '' END FROM gameoftodo_extensions p`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type persisted struct {
		enabled bool
		message string
	}
	current := map[string]persisted{}
	for rows.Next() {
		var id string
		var status persisted
		if err := rows.Scan(&id, &status.enabled, &status.message); err != nil {
			return nil, err
		}
		current[id] = status
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	statuses := make([]Status, 0, len(r.plugins))
	for _, id := range slices.Sorted(maps.Keys(r.plugins)) {
		p := r.plugins[id]
		status := Status{Manifest: p.Manifest, Compatible: p.ready, State: "disabled", Error: current[id].message}
		switch {
		case !p.ready:
			status.State, status.Error = "unavailable", p.reason
		case current[id].enabled:
			status.State = "enabled"
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

func (r *Registry) Changes() <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.changed
}

func (r *Registry) signal() {
	r.mu.Lock()
	defer r.mu.Unlock()
	close(r.changed)
	r.changed = make(chan struct{})
}

func (r *Registry) Shutdown(ctx context.Context) {
	if r == nil || r.stopped.Swap(true) {
		return
	}
	r.signal()
	// Calls that were already inside the database transaction can finish
	// before initialized instances are shut down.
	tx, err := r.db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
	}
	for _, p := range slices.Backward(r.order) {
		if err := lifecycle(ctx, p.plugin.Shutdown); err != nil {
			r.log.Error("extension shutdown hook failed", "plugin", p.ID, "err", err)
		}
	}
}
