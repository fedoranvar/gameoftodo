// Package demo exercises the GameOfTodo extension platform.
package demo

import (
	"context"
	_ "embed"
	"encoding/json"

	"github.com/OpenTodoApp/opentodo/internal/extensions"
)

//go:embed manifest.json
var manifest []byte

type state struct {
	Completed int64 `json:"completed"`
	Counting  bool  `json:"counting"`
}

func load(ctx context.Context, data extensions.Data) (state, error) {
	s := state{Counting: true}
	_, err := data.Get(ctx, "state", &s)
	return s, err
}

func completion(ctx context.Context, data extensions.Data, _ extensions.Event) error {
	s, err := load(ctx, data)
	if err != nil || !s.Counting {
		return err
	}
	s.Completed++
	return data.Put(ctx, "state", s)
}

func preferences(ctx context.Context, data extensions.Data, args map[string]json.RawMessage) (any, error) {
	s, err := load(ctx, data)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(args["counting"], &s.Counting); err != nil {
		return nil, extensions.ErrArguments
	}
	return s, data.Put(ctx, "state", s)
}

func Plugin() extensions.Plugin {
	stats := extensions.Method{
		Name: "stats", Description: "Read this account's Demo Plugin completion count and counting preference.",
		Run: func(ctx context.Context, data extensions.Data, _ map[string]json.RawMessage) (any, error) {
			return load(ctx, data)
		},
	}
	return extensions.Plugin{
		Manifest: manifest,
		Events: map[string]func(context.Context, extensions.Data, extensions.Event) error{
			extensions.TaskCompleted: completion,
		},
		Methods: map[string][]extensions.Method{
			extensions.RESTRead: {stats},
			extensions.MCPTool:  {stats},
			extensions.RESTWrite: {{
				Name: "preferences", Description: "Set whether to count future task completions.",
				Arguments: map[string]extensions.Argument{"counting": {Type: "boolean", Required: true}},
				Run:       preferences,
			}},
		},
	}
}
