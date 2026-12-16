package sync

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"

	"github.com/OpenTodoApp/opentodo/internal/store"
)

// TaskEventSource captures a logical subject and its workspace before the
// source transaction commits. The creation op sequence survives project
// sharing, which relabels scopes without rewriting their operations.
func TaskEventSource(ctx context.Context, tx *sql.Tx, scope, task, series string) (string, string, error) {
	subject := task
	if series != "" {
		subject = series
	}
	var seq int64
	err := tx.QueryRowContext(ctx, `SELECT o.seq FROM scope_fields f JOIN ops o
		ON o.entity_id=f.entity_id AND o.entity=f.entity AND o.field=f.field AND o.ts=f.ts AND o.device=f.device
		JOIN op_scopes s ON s.seq=o.seq AND s.scope_id=f.scope_id
		WHERE f.scope_id=? AND f.entity='task' AND f.entity_id=? AND f.field='created_at'
		ORDER BY o.seq LIMIT 1`, scope, subject).Scan(&seq)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil // Older materialized records may lack a creation operation.
	}
	if err != nil {
		return "", "", err
	}
	workspace, err := taskSourceWorkspace(ctx, tx, scope, task, series)
	if seq == 0 {
		return "", workspace, err
	}
	return strconv.FormatInt(seq, 10), workspace, err
}

// taskSourceWorkspace finds the task's workspace in the source transaction.
// A shared project keeps its original workspace for attribution even when an
// editor's own workspace list displays that project under their default.
func taskSourceWorkspace(ctx context.Context, tx *sql.Tx, scope, task, series string) (string, error) {
	if project, shared := strings.CutPrefix(scope, "project:"); shared {
		ws, err := projectWorkspace(ctx, tx, project)
		if ws != "" || err != nil {
			return ws, err
		}
		var owner string
		err = tx.QueryRowContext(ctx, `SELECT owner_id FROM project_scopes WHERE project_id=?`, project).Scan(&owner)
		if err != nil {
			return "", err
		}
		return store.DefaultWorkspaceID(owner), nil
	}
	owner, personal := strings.CutPrefix(scope, "user:")
	if !personal {
		return "", nil
	}
	placement := func(kind, id string) ([3]string, bool, error) {
		var project, parent, workspace []byte
		err := tx.QueryRowContext(ctx, `SELECT
			(SELECT value FROM scope_fields WHERE scope_id=?1 AND entity=?2 AND entity_id=?3 AND field='project_id'),
			(SELECT value FROM scope_fields WHERE scope_id=?1 AND entity=?2 AND entity_id=?3 AND field='parent_id'),
			(SELECT value FROM scope_fields WHERE scope_id=?1 AND entity=?2 AND entity_id=?3 AND field='workspace_id')
			WHERE EXISTS (SELECT 1 FROM scope_fields WHERE scope_id=?1 AND entity=?2 AND entity_id=?3)`,
			scope, kind, id).Scan(&project, &parent, &workspace)
		if errors.Is(err, sql.ErrNoRows) {
			return [3]string{}, false, nil
		}
		return [3]string{StringOf(project), StringOf(parent), StringOf(workspace)}, err == nil, err
	}
	p := Partition{Default: store.DefaultWorkspaceID(owner), Known: map[string]bool{},
		Tasks: map[string]PartitionTask{}, Projects: map[string]PartitionProject{}}
	recordWorkspace := func(id string) error {
		if id == "" || p.Known[id] {
			return nil
		}
		ok, err := isWorkspaceMember(ctx, tx, id, owner)
		p.Known[id] = ok
		return err
	}
	for id, depth := task, 0; id != "" && depth <= maxDepth; depth++ {
		fields, found, err := placement("task", id)
		if err != nil {
			return "", err
		}
		if !found {
			break
		}
		if id == task && series != "" && series != task && fields == [3]string{} {
			fields[1] = series
		}
		p.Tasks[id] = PartitionTask{ProjectID: fields[0], ParentID: fields[1], WorkspaceID: fields[2]}
		if err := recordWorkspace(fields[2]); err != nil {
			return "", err
		}
		for project, n := fields[0], 0; project != "" && n <= maxDepth; n++ {
			projectFields, found, err := placement("project", project)
			if err != nil {
				return "", err
			}
			if !found {
				break
			}
			p.Projects[project] = PartitionProject{ParentID: projectFields[1], WorkspaceID: projectFields[2]}
			if err := recordWorkspace(projectFields[2]); err != nil {
				return "", err
			}
			project = projectFields[1]
		}
		if _, ok := p.Projects[fields[0]]; ok {
			break
		}
		id = fields[1]
	}
	return p.Task(task), nil
}
