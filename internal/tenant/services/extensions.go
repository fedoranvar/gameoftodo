package services

import (
	"context"
	"database/sql"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
	"github.com/OpenTodoApp/opentodo/internal/extensions/demo"
	opsync "github.com/OpenTodoApp/opentodo/internal/sync"
	"github.com/OpenTodoApp/opentodo/internal/webhook"
)

func (s *Set) wireExtensions(ctx context.Context, db *sql.DB) {
	if s.Cfg.Demo || s.Hosted != nil {
		return
	}
	registry := extensions.New(db, s.Log)
	if err := registry.Register(demo.Plugin()); err != nil {
		s.Log.Error("extension registration failed", "err", err)
	}
	if err := registry.Initialize(ctx); err != nil {
		s.Log.Error("extension registry failed", "err", err)
		return
	}
	s.Extensions = registry
	s.Sync.SetBeforeCommit(func(ctx context.Context, tx *sql.Tx, changes []opsync.Change) {
		for _, change := range changes {
			if change.Entity == "task" && webhook.EventFor(change) == extensions.TaskCompleted {
				registry.Deliver(ctx, tx, extensions.Event{
					ID: change.Fields["completed_at"].OpID, Type: extensions.TaskCompleted,
					Actor: change.UserID, EntityID: change.EntityID, ScopeID: change.ScopeID,
				})
			}
		}
	})
}
