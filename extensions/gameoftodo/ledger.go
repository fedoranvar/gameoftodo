package gameoftodo

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/OpenTodoApp/opentodo/extensions/sdk"
)

const ledgerPrefix = "ledger/"
const awardPrefix = "award/"

type operation struct {
	Subject           string `json:"subject"`
	ID                string `json:"id"`
	UserID            string `json:"userId"`
	EventID           string `json:"eventId"`
	SourceOperationID string `json:"sourceOperationId"`
	ScopeID           string `json:"scopeId"`
	WorkspaceID       string `json:"workspaceId"`
	EntityID          string `json:"entityId"`
	SeriesID          string `json:"seriesId,omitempty"`
	OccurrenceDate    string `json:"occurrenceDate,omitempty"`
	XP                int64  `json:"xp"`
	Reason            string `json:"reason"`
	RuleID            string `json:"ruleId"`
	RuleVersion       int64  `json:"ruleVersion"`
	ObservedAt        int64  `json:"observedAt"`
	ProcessedAt       int64  `json:"processedAt"`
}

// Totals are an index of the ledger. The same operation updates the overall
// and workspace sums so the read path needs no full history scan.
type totals struct {
	Sequence   int64            `json:"sequence"`
	XP         int64            `json:"xp"`
	Workspaces map[string]int64 `json:"workspaces"`
}

func (t *totals) add(op operation) {
	t.XP += op.XP
	t.Workspaces[op.WorkspaceID] += op.XP
}

func balance(ctx context.Context, data sdk.Data) (totals, error) {
	t := totals{Workspaces: map[string]int64{}}
	found, err := data.Get(ctx, "totals", &t)
	if found || err != nil {
		return t, err
	}
	// The journal remains authoritative if the totals index is absent.
	var before string
	for {
		records, err := data.Records(ctx, ledgerPrefix, before, 100)
		if err != nil {
			return t, err
		}
		for _, record := range records {
			var op operation
			if err := json.Unmarshal(record.Value, &op); err != nil {
				return t, err
			}
			if t.Sequence == 0 {
				t.Sequence, err = strconv.ParseInt(record.Key[len(ledgerPrefix):], 10, 64)
				if err != nil {
					return t, err
				}
			}
			t.add(op)
		}
		if len(records) < 100 {
			return t, nil
		}
		before = records[len(records)-1].Key
	}
}

type award struct {
	XP          int64
	Version     int64
	WorkspaceID string
	Active      bool
}

func hasCompletion(value []byte) bool {
	return len(value) > 0 && string(value) != "null"
}

func completion(ctx context.Context, actor sdk.Data, event sdk.Event) error {
	finished := hasCompletion(event.After)
	if event.Type == sdk.TaskDeleted {
		// Undo of a newly materialized recurring completion clears completed_at
		// and tombstones the row in one batch. Ordinary Trash keeps its XP.
		if hasCompletion(event.CompletedAt) || !hasCompletion(event.PreviousCompletedAt) {
			return nil
		}
		finished = false
	}
	subject := actor.Subject()
	key := awardPrefix + subject
	owner, claimed, err := actor.SubjectOwner(ctx)
	if err != nil {
		return err
	}
	var previous award
	if claimed {
		if _, err := owner.Get(ctx, key, &previous); err != nil {
			return err
		}
	}
	if finished == previous.Active {
		return nil
	}
	if !finished {
		previous.Active = false
		return appendOperation(ctx, owner, subject, previous, event)
	}

	current := previous
	if !claimed || owner.AccountID() != actor.AccountID() {
		current = award{}
		if _, err := actor.Get(ctx, key, &current); err != nil {
			return err
		}
	}
	if current.Version == 0 {
		prefs, err := rules(ctx, actor)
		if err != nil {
			return err
		}
		current.XP, current.Version = prefs.AwardXP, prefs.Version
	}
	current.Active, current.WorkspaceID = true, event.WorkspaceID
	if err := actor.ClaimSubject(ctx); err != nil {
		return err
	}
	return appendOperation(ctx, actor, subject, current, event)
}

func appendOperation(ctx context.Context, data sdk.Data, subject string, award award, event sdk.Event) error {
	op := operation{
		Subject: subject,
		UserID:  data.AccountID(), EventID: event.ID, SourceOperationID: event.OperationID,
		ScopeID: event.ScopeID, WorkspaceID: award.WorkspaceID, EntityID: event.EntityID,
		SeriesID: event.SeriesID, OccurrenceDate: event.OccurrenceDate, XP: award.XP,
		Reason: "completed", RuleID: ruleID, RuleVersion: award.Version,
		ObservedAt: event.ObservedAt, ProcessedAt: data.ProcessingTime(),
	}
	if !award.Active {
		op.XP, op.Reason = -op.XP, "reopened"
		if event.Skipped && event.Type == sdk.TaskCompletionChanged {
			op.Reason = "skipped"
		}
	}

	t, err := balance(ctx, data)
	if err != nil {
		return err
	}
	t.Sequence++
	op.ID = fmt.Sprintf("%019d", t.Sequence)
	t.add(op)
	if err := data.Insert(ctx, ledgerPrefix+op.ID, op); err != nil {
		return err
	}
	if err := data.Put(ctx, "totals", t); err != nil {
		return err
	}
	return data.Put(ctx, awardPrefix+subject, award)
}
