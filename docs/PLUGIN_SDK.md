---
title: GameOfTodo Plugin SDK
summary: The registry, storage, event, HTTP, MCP and web contracts for built-in extensions.
audience: developer
section: Internals
specs: []
screens: []
order: 91
---
# GameOfTodo Plugin SDK

Build extensions as independent Go packages under `internal/extensions/`. The server registers trusted packages at startup in `internal/tenant/services/extensions.go`. The PWA registers corresponding React components in `web/src/extensions/contributions.tsx`.

## Manifest and lifecycle

A plugin carries an embedded JSON manifest with a slug ID, name, description, author and three-part version. Contract 1 evaluates the application's and SDK's supported major version, required plugin IDs and declared permissions. The permission names are `task.completed`, `rest.read`, `rest.write`, `mcp.tool`, `mcp.resource` and `mcp.prompt`. IDs and operation names are lowercase slugs. Dependencies initialize before dependents and must be enabled first. Disable dependent extensions before disabling a dependency.

Registration precedes initialization and migration. The owner's enabled state survives restarts. On startup the registry calls `Enable` for compatible plugins that were enabled. Owners can invoke `Enable` and `Disable` through the state endpoint. The tenant calls `Shutdown` for initialized plugins in reverse dependency order. A failing disable hook still closes the plugin's entry points. Initialization and callbacks are guarded against Go panics. Plugin handlers must finish promptly and must not perform I/O outside the scoped SDK transaction. Trusted Go code shares the full host process and must be reviewed accordingly.

## Events and storage

V1 offers `task.completed`. It reuses OpenTodo's webhook classification for a net winning transition of `completed_at` from null to a value. Creation and deletion have precedence, as in OpenTodo's classifier. Same-value and losing writes, already-completed imports and duplicate op IDs have no completion effect. The event describes the author, scope and entity ID. It uses the winning field op ID, unique within the author account.

An enabled subscriber runs during the core transaction. Its receipt and plugin updates share a SQLite savepoint. Failure rolls back plugin writes and the receipt, records a visible error when SQLite is available, and leaves the task write eligible to commit. A failed delivery has no automatic retry after core commit. The order follows the server's SQLite writer and the resolver's batch order. Offline and concurrent devices may upload events at different times. The counter describes server-observed transitions and is not a reconstruction of user activity in device wall-clock order. A completion received while disabled does not backfill later.

`Data.Get` and `Data.Put` use the plugin ID and event actor or authenticated account as namespaces. Reads and MCP callbacks get read-only access. Per-plugin migrations run in order in one transaction at startup. They advance a plugin version in the platform's table and leave upstream `user_version` available for OpenTodo. The V1 migration API supports renaming keys in the plugin's own namespace. Preserve prior migration steps when appending one. An older plugin refuses storage created with a higher schema version.

Existing full SQLite snapshots include the prefixed extension tables. User deletion cascades plugin values and receipts. Task import/export and the device sync protocol carry OpenTodo objects only. Extension data is server-authoritative, visible on connected clients, and has no separate offline replica. V1 runs on the self-hosted single-tenant path.

## HTTP and web

`GET /api/v1/extensions` returns the contract version, supported capabilities and plugin statuses. An original server can return 404. The PWA uses the optional `extensionContractVersion` in auth status before requesting the catalog. The PWA hides its extension entry when discovery is unavailable or the contract is unknown.

`PUT /api/v1/extensions/{plugin}/state` accepts an `enabled` boolean and requires an owner credential. Plugin methods are registered under `/api/v1/extensions/{plugin}/methods/{method}`. GET methods read without arguments. PUT methods may change the caller's plugin data. Calls require an authenticated account with unrestricted access to its own account-level extension data. Built-in web contributions use extension-owned components for pages, settings, task actions and task detail blocks. The Settings manager provides extension navigation. A missing matching web contribution leaves an API-only plugin visible in the registry.

## MCP

Register read-only tools, static resources or text prompts as SDK methods. The transport adds `gameoftodo.<plugin>.<method>` for tool and prompt names and `gameoftodo://extensions/<plugin>/<method>` for resource URIs. Registrations validate identifiers and prevent duplicate names within a surface. Tool arguments accept declared strings, booleans and integers. Prompt arguments are strings. A prompt returns text. Resource handlers take no arguments and return JSON content.

The existing `/mcp` HTTP layer authenticates callers and validates Origin. A dedicated agent account or workspace-limited token cannot access account-wide extension data. Discovery and dispatch check current lifecycle state. Original tools, prompts and resources continue through their existing handlers. The agent tool registry shared with the in-app assistant remains separate from extension contributions.

For MCP version 2025-11-25, clients that advertise `text/event-stream` during initialization receive list-change capabilities. An authenticated GET to `/mcp` with that Accept type and version header can open a bounded SSE stream. Plugin changes emit the corresponding tools, resources and prompts list-change notifications. Notifications are live hints. Clients reconnect and re-list after interruptions. Older negotiated revisions and JSON-only clients re-list on demand.
