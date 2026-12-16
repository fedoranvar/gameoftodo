package gameoftodo

import (
	"context"
	"encoding/json"

	"github.com/OpenTodoApp/opentodo/extensions/sdk"
)

const ruleID = "task-completion"

type preferences struct {
	AwardXP int64 `json:"awardXP"`
	LevelXP int64 `json:"levelXP"`
	Version int64 `json:"version"`
}

func rules(ctx context.Context, data sdk.Data) (preferences, error) {
	prefs := preferences{AwardXP: 10, LevelXP: 100, Version: 1}
	_, err := data.Get(ctx, "preferences", &prefs)
	return prefs, err
}

func updateRules(ctx context.Context, data sdk.Data, args map[string]json.RawMessage) (any, error) {
	prefs, err := rules(ctx, data)
	if err != nil {
		return nil, err
	}
	award, step := integer(args, "awardXP", 0), integer(args, "levelXP", 0)
	if award < 1 || award > 1000 || step < 1 || step > 100000 {
		return nil, sdk.ErrArguments
	}
	if award != prefs.AwardXP {
		prefs.Version++
	}
	prefs.AwardXP, prefs.LevelXP = award, step
	return prefs, data.Put(ctx, "preferences", prefs)
}

type progress struct {
	XP          int64 `json:"xp"`
	Level       int64 `json:"level"`
	LevelXP     int64 `json:"levelXP"`
	IntoLevel   int64 `json:"intoLevel"`
	ToNextLevel int64 `json:"toNextLevel"`
}

func progression(xp, step int64) progress {
	xp = max(0, xp)
	return progress{XP: xp, Level: 1 + xp/step, LevelXP: step,
		IntoLevel: xp % step, ToNextLevel: step - xp%step}
}
