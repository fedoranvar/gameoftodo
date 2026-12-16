package services

import (
	"context"
	"database/sql"
	"time"

	"github.com/OpenTodoApp/opentodo/extensions/gameoftodo"
	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/extensions/demo"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
)

func (s *Set) wireExtensions(ctx context.Context, db *sql.DB, now func() time.Time) {
	if s.Cfg.Demo || s.Hosted != nil {
		return
	}
	registry := extensions.New(db, s.Log)
	for _, plugin := range []extensions.Plugin{demo.Plugin(), gameoftodo.Plugin()} {
		if err := registry.Register(plugin); err != nil {
			s.Log.Error("extension registration failed", "err", err)
		}
	}
	if err := registry.Initialize(ctx); err != nil {
		s.Log.Error("extension registry failed", "err", err)
		return
	}
	s.Extensions = registry
	if now == nil {
		now = time.Now
	}
	s.Sync.SetBeforeCommit(func(ctx context.Context, tx *sql.Tx, changes []opsync.Change) error {
		return registry.DeliverChanges(ctx, tx, changes, now().UnixMilli())
	})
}
