package extensions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
)

const schema = `
CREATE TABLE IF NOT EXISTS gameoftodo_extensions (
    plugin TEXT PRIMARY KEY,
    schema_version INTEGER NOT NULL DEFAULT 0,
    enabled INTEGER NOT NULL DEFAULT 0,
    error TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS gameoftodo_extension_data (
    plugin TEXT NOT NULL REFERENCES gameoftodo_extensions(plugin),
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    key TEXT NOT NULL,
    value TEXT NOT NULL,
    PRIMARY KEY (plugin, user_id, key)
);
CREATE TABLE IF NOT EXISTS gameoftodo_extension_receipts (
    plugin TEXT NOT NULL REFERENCES gameoftodo_extensions(plugin),
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    event_id TEXT NOT NULL,
    PRIMARY KEY (plugin, user_id, event_id)
);
CREATE TABLE IF NOT EXISTS gameoftodo_extension_deliveries (
    seq INTEGER PRIMARY KEY,
    plugin TEXT NOT NULL REFERENCES gameoftodo_extensions(plugin),
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    stream TEXT NOT NULL,
    event_type TEXT NOT NULL,
    event_id TEXT NOT NULL,
    payload TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    next_attempt INTEGER,
    delivered INTEGER NOT NULL DEFAULT 0,
    UNIQUE (plugin, user_id, event_type, event_id)
);
CREATE INDEX IF NOT EXISTS gameoftodo_extension_stream
    ON gameoftodo_extension_deliveries(plugin,user_id,stream,seq) WHERE delivered=0;
CREATE INDEX IF NOT EXISTS gameoftodo_extension_subject_stream
    ON gameoftodo_extension_deliveries(plugin,stream,seq) WHERE delivered=0;
CREATE TABLE IF NOT EXISTS gameoftodo_extension_subjects (
    plugin TEXT NOT NULL REFERENCES gameoftodo_extensions(plugin),
    stream TEXT NOT NULL,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (plugin, stream)
);
CREATE INDEX IF NOT EXISTS gameoftodo_extension_subject_user ON gameoftodo_extension_subjects(user_id);
CREATE INDEX IF NOT EXISTS gameoftodo_extension_retry
    ON gameoftodo_extension_deliveries(plugin,next_attempt,seq) WHERE delivered=0;
`

// Data operates within the current callback's transaction and user namespace.
type Data struct {
	tx            *sql.Tx
	plugin        string
	user          string
	write         bool
	workspaceRead bool
	subject       string
	processedAt   int64
}

func (d Data) Get(ctx context.Context, key string, value any) (bool, error) {
	var raw []byte
	err := d.tx.QueryRowContext(ctx, `SELECT value FROM gameoftodo_extension_data WHERE plugin=? AND user_id=? AND key=?`, d.plugin, d.user, key).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(raw, value)
}

func (d Data) Put(ctx context.Context, key string, value any) error {
	if !d.write {
		return errors.New("extension method is read-only")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = d.tx.ExecContext(ctx, `INSERT INTO gameoftodo_extension_data(plugin,user_id,key,value) VALUES(?,?,?,?)
		ON CONFLICT(plugin,user_id,key) DO UPDATE SET value=excluded.value`, d.plugin, d.user, key, string(raw))
	return err
}

// Migration operates on all accounts in one extension namespace.
type Migration struct {
	tx     *sql.Tx
	plugin string
}

func (m Migration) RenameKey(ctx context.Context, from, to string) error {
	_, err := m.tx.ExecContext(ctx, `UPDATE gameoftodo_extension_data SET key=? WHERE plugin=? AND key=?`, to, m.plugin, from)
	return err
}

func migrate(ctx context.Context, tx *sql.Tx, p *entry) error {
	var current int
	if err := tx.QueryRowContext(ctx, `SELECT schema_version FROM gameoftodo_extensions WHERE plugin=?`, p.ID).Scan(&current); err != nil {
		return err
	}
	if current > len(p.plugin.Migrations) {
		return errors.New("plugin storage needs a newer build")
	}
	for n, migration := range p.plugin.Migrations[current:] {
		if err := migration(ctx, Migration{tx: tx, plugin: p.ID}); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE gameoftodo_extensions SET schema_version=? WHERE plugin=?`, current+n+1, p.ID); err != nil {
			return err
		}
	}
	return nil
}
