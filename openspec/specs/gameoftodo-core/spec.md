# GameOfTodo progression

## Purpose
GameOfTodo gives each OpenTodo account an optional level and experience balance. A reversible task reward ledger supports personal progress across workspaces and offers the same account data through Settings and MCP.

## Requirements

### Requirement: Reversible task rewards
GameOfTodo SHALL persist signed, source-attributed ledger operations from durably delivered winning task transitions. It SHALL retain the amount and rule version of each credited reward when compensating it. Recurring dates SHALL be independent.

#### Scenario: Another editor reopens a completed occurrence
- **WHEN** a completion has earned XP and a second editor reopens the same occurrence
- **THEN** the original player's reward is compensated once and the other occurrences keep their rewards

#### Scenario: Devices upload changes offline
- **WHEN** devices upload conflicting or duplicate completion operations after reconnecting
- **THEN** only server-observed winning transitions affect XP and every connected client reads the same resulting ledger

### Requirement: Player progression
GameOfTodo SHALL derive one personal balance and visible workspace subtotals from one ledger and apply the same configurable level formula on each balance. The lowest level SHALL be one.

#### Scenario: Compensation crosses a level threshold
- **WHEN** the ledger balance falls below a level threshold
- **THEN** the reported level decreases and progress is recalculated from the new total

#### Scenario: A workspace grant ends
- **WHEN** the player loses current workspace membership
- **THEN** the workspace is absent from progress and history while the personal total retains its historical net XP

### Requirement: Extension access
Enabled GameOfTodo SHALL expose its profile, personal rewards preferences and recent visible ledger through existing extension REST methods, and four read-only MCP tools. Offline task changes SHALL follow the regular sync protocol. Game data SHALL be served from the connected server.

#### Scenario: An unauthorized request calls a game method
- **WHEN** an anonymous or workspace-limited caller requests account-wide game data
- **THEN** the transport denies the call

#### Scenario: The extension is unavailable or the input is invalid
- **WHEN** a client opens an unavailable game contribution or submits out-of-range preferences
- **THEN** the extension dispatcher reports unavailable or invalid input respectively and leaves stored data intact

### Requirement: Lifecycle and recovery
The plugin SHALL start disabled, preserve history through lifecycle changes and backups, and rely on the committed extension delivery queue to retry failures. Imported history SHALL earn no automatic XP.

#### Scenario: A task reopens while the extension is disabled
- **WHEN** a previously rewarded task reopens in the disabled interval and the owner re-enables GameOfTodo
- **THEN** the ignored reopen adds no compensation and a later completion cannot duplicate an outstanding reward

#### Scenario: The server restarts with a pending event
- **WHEN** the server resumes an unsuccessful delivery
- **THEN** the operation and success marker commit together or remain eligible for retry
