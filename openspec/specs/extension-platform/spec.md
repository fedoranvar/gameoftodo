# extension-platform Specification

## Purpose
GameOfTodo registers trusted built-in extensions without changing OpenTodo entity contracts. This specification defines their activation, task events, web discovery and contribution to the existing MCP endpoint.

## Requirements

### Requirement: Built-in extension lifecycle

The server SHALL expose registered and compatible built-in extensions to signed-in users and SHALL require the owner to change their enabled state.

#### Scenario: An owner disables a plugin

- **WHEN** the owner disables a plugin
- **THEN** its methods and MCP contributions become unavailable and its stored data is preserved.

#### Scenario: A signed-out visitor calls an extension method

- **WHEN** a signed-out visitor calls an extension method
- **THEN** the server rejects the request before plugin dispatch.

### Requirement: Commit-based completion event

The SDK SHALL invoke enabled completion subscribers on a winning task transition from open to completed.

#### Scenario: A device retries a push

- **WHEN** a device retries an already accepted completion operation
- **THEN** the plugin's stored effect is applied once.

#### Scenario: A subscriber fails

- **WHEN** a subscriber fails during the task transaction
- **THEN** its effect is rolled back and the core task can still commit.

### Requirement: Discovery and MCP dispatch

The PWA SHALL offer extensions only when it discovers the supported server contract. MCP SHALL list and invoke enabled contributions for authorized callers and retain the original registry's entries.

#### Scenario: An original OpenTodo server responds

- **WHEN** the extension discovery endpoint is missing on an otherwise working server
- **THEN** the PWA operates in its base mode.

#### Scenario: A contribution is disabled while listening

- **WHEN** an eligible MCP client listens for list changes and an extension with MCP tools is disabled
- **THEN** the server sends notifications/tools/list_changed and subsequent calls to the disabled tool fail.
