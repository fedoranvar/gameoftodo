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

The SDK SHALL invoke enabled completion subscribers on a winning task transition from open to completed, preserving the existing creation and deletion precedence and the operation ID used by SDK v1.

#### Scenario: A device retries a push

- **WHEN** a device retries an already accepted completion operation, including after offline sync
- **THEN** the plugin's stored effect is applied once and the upstream devices converge under their existing merge rules.

#### Scenario: A subscriber fails

- **WHEN** a subscriber fails during the task transaction
- **THEN** its effect is rolled back, the core task can still commit, and the failed delivery is retained for retry.

### Requirement: Discovery and MCP dispatch

The PWA SHALL offer extensions only when it discovers the supported server contract. MCP SHALL list and invoke enabled contributions for authorized callers and retain the original registry's entries.

#### Scenario: An original OpenTodo server responds

- **WHEN** the extension discovery endpoint is missing on an otherwise working server
- **THEN** the PWA operates in its base mode.

#### Scenario: A contribution is disabled while listening

- **WHEN** an eligible MCP client listens for list changes and an extension with MCP tools is disabled
- **THEN** the server sends notifications/tools/list_changed and subsequent calls to the disabled tool fail.

### Requirement: Durable isolated extension delivery

The platform SHALL capture deliveries atomically with the server mutation, transactionally record subscriber effects, retry failures with a persisted schedule and expose diagnostics for unfinished deliveries. The server SHALL preserve ordering within a subscriber's account and logical subject. Device-only writes become eligible when committed by the server, and retry state SHALL remain local to the server.

#### Scenario: A server restarts with a failed delivery

- **WHEN** it restarts before retrying an eligible delivery
- **THEN** it resumes from the persisted schedule using the same event ID and applies the plugin's database effects once on success.

#### Scenario: An owner turns a subscriber off and on

- **WHEN** the owner disables a subscriber with pending work and later enables it
- **THEN** existing pending work resumes, with exhausted attempts reset, and writes committed during disablement are skipped.

#### Scenario: A failure persists

- **WHEN** attempts for a delivery are exhausted
- **THEN** the server retains a diagnosable parked row and continues to process other streams and subscribers.

### Requirement: Additive task and habit transitions

The SDK SHALL offer permission-gated creation, deletion, restoration, completion state, recurrence rule, habit check-in, target and tally changes derived from net winning server writes. Payloads SHALL identify the source operation, entity and applicable occurrence independently.

#### Scenario: A recurring occurrence is completed offline

- **WHEN** a device syncs a winning completion for a recurring occurrence, including a new completed occurrence record
- **THEN** the additively defined completion event identifies that occurrence and its transition, and upstream sync converges according to the existing resolver.

#### Scenario: A completed occurrence is reopened or a habit is skipped

- **WHEN** a winning batch reopens an occurrence or changes a habit check-in to skipped
- **THEN** the corresponding state change describes the previous and current state.

#### Scenario: Historic data is imported

- **WHEN** the built-in importer writes historic records
- **THEN** the additive SDK events skip those writes and the original completion classifier remains compatible.
