## Why

A completion can commit after its extension handler fails, leaving no record to retry. Extensions also need stable occurrence identity and committed state transitions to interpret recurring tasks, habits and reversals. This advances Extension Platform Hardening in the GameOfTodo roadmap.

## What Changes

- Queue deliveries transactionally, preserve SDK v1 completions and retry failures across restarts.
- Add permission-gated task, recurrence and habit transitions with immutable delivery payloads.
- Verify old databases, client and MCP contracts, concurrent sync and restart recovery with the Demo Plugin.

## Capabilities

### Modified Capabilities

- `extension-platform` gains durable delivery and additive event kinds.

## Impact

The tenant uses prefixed SQLite tables. Existing upstream entities, API, sync and MCP keep their contracts. GameOfTodo Plugin, gameplay, Global Overview, DOM Protocol, Custom MCP and external plugin execution are out of scope.
