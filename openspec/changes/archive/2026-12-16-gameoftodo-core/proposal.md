## Why

GameOfTodo needs an optional incentive for completing tasks while keeping OpenTodo's task workflows and clients compatible.

## What Changes

- Add a disabled-by-default built-in plugin with a personal XP ledger, one level curve, workspace subtotals and preferences.
- Use durable completion transitions and add generic SDK services for transaction-scoped history, workspace attribution and collaborative subjects.
- Add a Settings contribution and four MCP reads through the existing extension server.
- Document and audit the path to independently maintained plugins.

## Capabilities

### New Capabilities

- `gameoftodo-core`: the optional progression plugin and its access and delivery rules.

## Impact

Advances `gameoftodo-core` in the GameOfTodo fork roadmap. Upstream entities, sync ops and existing routes stay compatible. Future periodic rewards, themes, alternate terminology, other plugins and dynamic installation are outside scope.
