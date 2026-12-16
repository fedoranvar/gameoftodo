// Package extensions defines the contract for trusted extensions compiled into
// GameOfTodo. A plugin runs in the server process with the server's privileges.
package extensions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

const (
	ContractVersion = 1
	SDKMajor        = 1
	AppMajor        = 1

	TaskCompleted = "task.completed"
	RESTRead      = "rest.read"
	RESTWrite     = "rest.write"
	MCPTool       = "mcp.tool"
	MCPResource   = "mcp.resource"
	MCPPrompt     = "mcp.prompt"
)

var (
	ErrUnavailable = errors.New("extension contribution unavailable")
	ErrConflict    = errors.New("extension cannot change state")
	ErrArguments   = errors.New("invalid extension arguments")
	ErrExecution   = errors.New("extension execution failed")
	slug           = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	version        = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

type Manifest struct {
	ContractVersion int      `json:"contractVersion"`
	ID              string   `json:"id"`
	Name            string   `json:"name"`
	Description     string   `json:"description"`
	Version         string   `json:"version"`
	Author          string   `json:"author"`
	AppMajor        int      `json:"appMajor"`
	SDKMajor        int      `json:"sdkMajor"`
	Dependencies    []string `json:"dependencies"`
	Permissions     []string `json:"permissions"`
}

type Status struct {
	Manifest
	Compatible bool   `json:"compatible"`
	State      string `json:"state"`
	Error      string `json:"error,omitempty"`
}

type Event struct {
	ID       string
	Type     string
	Actor    string
	EntityID string
	ScopeID  string
}

type Handler func(context.Context, Data, map[string]json.RawMessage) (any, error)

type Argument struct {
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"-"`
}

type Method struct {
	Name        string
	Description string
	Arguments   map[string]Argument
	Run         Handler
}

type Plugin struct {
	Manifest   json.RawMessage
	Initialize func(context.Context) error
	Enable     func(context.Context) error
	Disable    func(context.Context) error
	Shutdown   func(context.Context) error
	Migrations []func(context.Context, Migration) error
	Events     map[string]func(context.Context, Data, Event) error
	Methods    map[string][]Method
}

func (m Method) Schema() map[string]any {
	properties := m.Arguments
	if properties == nil {
		properties = map[string]Argument{}
	}
	required := []string{}
	for name, arg := range properties {
		if arg.Required {
			required = append(required, name)
		}
	}
	slices.Sort(required)
	return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
}

func (m Method) parse(raw json.RawMessage) (map[string]json.RawMessage, error) {
	args := map[string]json.RawMessage{}
	if len(raw) != 0 && (json.Unmarshal(raw, &args) != nil || args == nil) {
		return nil, ErrArguments
	}
	for name, raw := range args {
		spec, known := m.Arguments[name]
		var value any
		if err := json.Unmarshal(raw, &value); err != nil || !known || value == nil {
			return nil, fmt.Errorf("%w: %s", ErrArguments, name)
		}
		switch spec.Type {
		case "string":
			_, known = value.(string)
		case "boolean":
			_, known = value.(bool)
		case "integer":
			var number int64
			known = json.Unmarshal(raw, &number) == nil
		default:
			known = false
		}
		if !known {
			return nil, fmt.Errorf("%w: %s", ErrArguments, name)
		}
	}
	for name, spec := range m.Arguments {
		if spec.Required && args[name] == nil {
			return nil, fmt.Errorf("%w: %s is required", ErrArguments, name)
		}
	}
	return args, nil
}
