// Package sdk exposes the Go contract for trusted, statically linked extensions.
package sdk

import "github.com/OpenTodoApp/opentodo/internal/extensions"

type (
	Plugin    = extensions.Plugin
	Manifest  = extensions.Manifest
	Event     = extensions.Event
	Data      = extensions.Data
	Migration = extensions.Migration
	Handler   = extensions.Handler
	Method    = extensions.Method
	Argument  = extensions.Argument
	Workspace = extensions.Workspace
	Record    = extensions.Record
)

const (
	ContractVersion = extensions.ContractVersion
	SDKMajor        = extensions.SDKMajor
	AppMajor        = extensions.AppMajor

	TaskCompleted         = extensions.TaskCompleted
	TaskCreated           = extensions.TaskCreated
	TaskDeleted           = extensions.TaskDeleted
	TaskRestored          = extensions.TaskRestored
	TaskCompletionChanged = extensions.TaskCompletionChanged
	TaskRecurrenceChanged = extensions.TaskRecurrenceChanged
	HabitCheckinChanged   = extensions.HabitCheckinChanged
	HabitTallyChanged     = extensions.HabitTallyChanged
	HabitTargetChanged    = extensions.HabitTargetChanged
	RESTRead              = extensions.RESTRead
	RESTWrite             = extensions.RESTWrite
	MCPTool               = extensions.MCPTool
	MCPResource           = extensions.MCPResource
	MCPPrompt             = extensions.MCPPrompt
	SubjectStorage        = extensions.SubjectStorage
	WorkspaceRead         = extensions.WorkspaceRead
)

var (
	ErrUnavailable = extensions.ErrUnavailable
	ErrArguments   = extensions.ErrArguments
)
