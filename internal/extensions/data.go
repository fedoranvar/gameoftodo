package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/OpenTodoApp/opentodo/internal/store"
)

func (d Data) AccountID() string { return d.user }

// ProcessingTime is the server time in Unix milliseconds of this delivery attempt.
func (d Data) ProcessingTime() int64 { return d.processedAt }

// Subject is the stable logical subject of a subject-ordered callback.
func (d Data) Subject() string { return d.subject }

// SubjectOwner grants an event handler access to the account namespace that
// previously claimed this subject within the same plugin.
func (d Data) SubjectOwner(ctx context.Context) (Data, bool, error) {
	if d.subject == "" {
		return Data{}, false, ErrUnavailable
	}
	var user string
	err := d.tx.QueryRowContext(ctx, `SELECT user_id FROM gameoftodo_extension_subjects
		WHERE plugin=? AND stream=?`, d.plugin, d.subject).Scan(&user)
	if errors.Is(err, sql.ErrNoRows) {
		return Data{}, false, nil
	}
	if err != nil {
		return Data{}, false, err
	}
	d.user, d.subject = user, ""
	return d, true, nil
}

// ClaimSubject associates the current subject with the event author's namespace.
func (d Data) ClaimSubject(ctx context.Context) error {
	if d.subject == "" || !d.write {
		return ErrUnavailable
	}
	_, err := d.tx.ExecContext(ctx, `INSERT INTO gameoftodo_extension_subjects(plugin,stream,user_id)
		VALUES(?,?,?) ON CONFLICT(plugin,stream) DO UPDATE SET user_id=excluded.user_id`, d.plugin, d.subject, d.user)
	return err
}

type Record struct {
	Key   string
	Value json.RawMessage
}

// Records returns a page of the account's keys in descending order. Before is
// an exclusive key cursor. Use a reserved prefix for each collection.
func (d Data) Records(ctx context.Context, prefix, before string, limit int) ([]Record, error) {
	if prefix == "" || limit < 1 || limit > 100 || before != "" && !strings.HasPrefix(before, prefix) {
		return nil, ErrArguments
	}
	if before == "" {
		before = prefix + "\U0010ffff"
	}
	return store.AppendRows(ctx, d.tx, []Record{}, func(row store.Scanner) (Record, error) {
		var record Record
		var value []byte
		err := row.Scan(&record.Key, &value)
		record.Value = value
		return record, err
	}, `SELECT key,value FROM gameoftodo_extension_data
		WHERE plugin=? AND user_id=? AND key>=? AND key<? ORDER BY key DESC LIMIT ?`, d.plugin, d.user, prefix, before, limit)
}

type Workspace struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Workspaces lists the caller's current memberships within the read transaction.
func (d Data) Workspaces(ctx context.Context) ([]Workspace, error) {
	if !d.workspaceRead {
		return nil, ErrUnavailable
	}
	return store.AppendRows(ctx, d.tx, []Workspace{}, func(row store.Scanner) (Workspace, error) {
		var w Workspace
		err := row.Scan(&w.ID, &w.Name)
		return w, err
	}, `SELECT w.id,w.name FROM workspace_members m JOIN workspaces w ON w.id=m.workspace_id
		WHERE m.user_id=? AND w.deleted_at IS NULL ORDER BY w.name,w.id`, d.user)
}

// ReadableScope checks current visibility of a captured event's sync scope.
func (d Data) ReadableScope(ctx context.Context, scope string) (bool, error) {
	if !d.workspaceRead {
		return false, ErrUnavailable
	}
	if project, shared := strings.CutPrefix(scope, "project:"); shared {
		var visible bool
		err := d.tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM project_members WHERE project_id=? AND user_id=?)`,
			project, d.user).Scan(&visible)
		return visible, err
	}
	return scope == "user:"+d.user, nil
}

// Insert creates an immutable record. The callback fails if the key exists.
func (d Data) Insert(ctx context.Context, key string, value any) error {
	if !d.write {
		return errors.New("extension method is read-only")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = d.tx.ExecContext(ctx, `INSERT INTO gameoftodo_extension_data(plugin,user_id,key,value)
		VALUES(?,?,?,?)`, d.plugin, d.user, key, string(raw))
	return err
}
