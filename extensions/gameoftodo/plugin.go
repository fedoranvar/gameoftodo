// Package gameoftodo implements optional task progression through the extension SDK.
package gameoftodo

import (
	"context"
	_ "embed"
	"encoding/json"
	"strconv"

	"github.com/OpenTodoApp/opentodo/extensions/sdk"
)

//go:embed manifest.json
var manifest []byte

type workspaceProgress struct {
	sdk.Workspace
	progress
}

type ledgerEntry struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	XP          int64  `json:"xp"`
	Reason      string `json:"reason"`
	RuleID      string `json:"ruleId"`
	RuleVersion int64  `json:"ruleVersion"`
	ObservedAt  int64  `json:"observedAt"`
}

type ledgerPage struct {
	Entries    []ledgerEntry `json:"entries"`
	NextCursor string        `json:"nextCursor,omitempty"`
}

type player struct {
	UserID     string              `json:"userId"`
	Progress   progress            `json:"progress"`
	Workspaces []workspaceProgress `json:"workspaces"`
	Recent     []ledgerEntry       `json:"recent"`
}

func stringArg(args map[string]json.RawMessage, name string) (out string) {
	_ = json.Unmarshal(args[name], &out)
	return
}

func integer(args map[string]json.RawMessage, name string, fallback int64) int64 {
	if raw := args[name]; raw != nil {
		_ = json.Unmarshal(raw, &fallback)
	}
	return fallback
}

func readPlayer(ctx context.Context, data sdk.Data, _ map[string]json.RawMessage) (any, error) {
	t, err := balance(ctx, data)
	if err != nil {
		return nil, err
	}
	prefs, err := rules(ctx, data)
	if err != nil {
		return nil, err
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	p := player{UserID: data.AccountID(), Progress: progression(t.XP, prefs.LevelXP),
		Workspaces: make([]workspaceProgress, 0, len(workspaces))}
	for _, w := range workspaces {
		p.Workspaces = append(p.Workspaces, workspaceProgress{Workspace: w, progress: progression(t.Workspaces[w.ID], prefs.LevelXP)})
	}
	recent, err := readLedger(ctx, data, workspaces, "", "", 20)
	p.Recent = recent.Entries
	return p, err
}

func readProgress(ctx context.Context, data sdk.Data, args map[string]json.RawMessage) (any, error) {
	t, err := balance(ctx, data)
	if err != nil {
		return nil, err
	}
	prefs, err := rules(ctx, data)
	if err != nil {
		return nil, err
	}
	id := stringArg(args, "workspaceId")
	if id == "" {
		return progression(t.XP, prefs.LevelXP), nil
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	for _, w := range workspaces {
		if w.ID == id {
			return workspaceProgress{Workspace: w, progress: progression(t.Workspaces[w.ID], prefs.LevelXP)}, nil
		}
	}
	return nil, sdk.ErrUnavailable
}

func listLedger(ctx context.Context, data sdk.Data, args map[string]json.RawMessage) (any, error) {
	limit := integer(args, "limit", 20)
	cursor := stringArg(args, "cursor")
	if limit < 1 || limit > 100 {
		return nil, sdk.ErrArguments
	}
	if cursor != "" {
		n, err := strconv.ParseInt(cursor, 10, 64)
		if len(cursor) != 19 || err != nil || n < 1 || cursor[0] < '0' || cursor[0] > '9' {
			return nil, sdk.ErrArguments
		}
		cursor = ledgerPrefix + cursor
	}
	workspaces, err := data.Workspaces(ctx)
	if err != nil {
		return nil, err
	}
	return readLedger(ctx, data, workspaces, stringArg(args, "workspaceId"), cursor, int(limit))
}

func readLedger(ctx context.Context, data sdk.Data, workspaces []sdk.Workspace, workspaceID, before string, limit int) (ledgerPage, error) {
	visibleWorkspaces := make(map[string]bool, len(workspaces))
	for _, w := range workspaces {
		visibleWorkspaces[w.ID] = true
	}
	if workspaceID != "" && !visibleWorkspaces[workspaceID] {
		return ledgerPage{}, sdk.ErrUnavailable
	}
	page := ledgerPage{Entries: make([]ledgerEntry, 0, limit)}
	scopes := map[string]bool{}
	for {
		records, err := data.Records(ctx, ledgerPrefix, before, 100)
		if err != nil {
			return page, err
		}
		for _, record := range records {
			var op operation
			if err := json.Unmarshal(record.Value, &op); err != nil {
				return page, err
			}
			if !visibleWorkspaces[op.WorkspaceID] || workspaceID != "" && workspaceID != op.WorkspaceID {
				continue
			}
			visible, checked := scopes[op.ScopeID]
			if !checked {
				visible, err = data.ReadableScope(ctx, op.ScopeID)
				if err != nil {
					return page, err
				}
				scopes[op.ScopeID] = visible
			}
			if visible {
				if len(page.Entries) == limit {
					page.NextCursor = page.Entries[limit-1].ID
					return page, nil
				}
				page.Entries = append(page.Entries, ledgerEntry{
					ID: record.Key[len(ledgerPrefix):], WorkspaceID: op.WorkspaceID,
					XP: op.XP, Reason: op.Reason, RuleID: op.RuleID, RuleVersion: op.RuleVersion, ObservedAt: op.ObservedAt,
				})
			}
		}
		if len(records) < 100 {
			return page, nil
		}
		before = records[len(records)-1].Key
	}
}

func readRules(ctx context.Context, data sdk.Data, _ map[string]json.RawMessage) (any, error) {
	return rules(ctx, data)
}

func Plugin() sdk.Plugin {
	profile := sdk.Method{Name: "player-get", Description: "Read your level, XP, visible workspaces and recent game operations.", Run: readPlayer}
	workspace := sdk.Argument{Type: "string", Description: "Filter to a workspace you currently belong to."}
	return sdk.Plugin{
		Manifest: manifest, SubjectEvents: true,
		// Version one establishes the ledger, award and preference key formats.
		Migrations: []func(context.Context, sdk.Migration) error{func(context.Context, sdk.Migration) error { return nil }},
		Events:     map[string]func(context.Context, sdk.Data, sdk.Event) error{sdk.TaskCompletionChanged: completion, sdk.TaskDeleted: completion},
		Methods: map[string][]sdk.Method{
			sdk.RESTRead: {profile, {Name: "preferences", Description: "Read your reward and level settings.", Run: readRules}},
			sdk.RESTWrite: {{
				Name: "preferences", Description: "Update your reward and level settings.", Run: updateRules,
				Arguments: map[string]sdk.Argument{"awardXP": {Type: "integer", Required: true}, "levelXP": {Type: "integer", Required: true}},
			}},
			sdk.MCPTool: {
				profile,
				{Name: "progress-get", Description: "Read your overall or workspace XP and level.", Run: readProgress,
					Arguments: map[string]sdk.Argument{"workspaceId": workspace}},
				{Name: "ledger-list", Description: "Read a page of your visible game history, newest first.", Run: listLedger,
					Arguments: map[string]sdk.Argument{
						"workspaceId": workspace,
						"limit":       {Type: "integer", Description: "Page size, 1–100. Default 20."},
						"cursor":      {Type: "string", Description: "The nextCursor returned by the previous page."},
					}},
				{Name: "rules-list", Description: "Read your task-completion reward rule and level step.", Run: func(ctx context.Context, data sdk.Data, _ map[string]json.RawMessage) (any, error) {
					prefs, err := rules(ctx, data)
					return map[string]any{"rules": []map[string]any{{"id": ruleID, "xp": prefs.AwardXP, "version": prefs.Version}}, "levelXP": prefs.LevelXP}, err
				}},
			},
		},
	}
}
