---
title: GameOfTodo compatibility
summary: How GameOfTodo verifies compatibility with OpenTodo.
audience: developer
section: Internals
specs: []
screens: []
order: 90
---
# GameOfTodo compatibility

The OpenTodo reference is commit `f4fdc756022d5c4507646212560a5a81ebee82f8`. All runtime checks use disposable data directories, accounts and CLI profiles. See [the development and upstream guide](UPSTREAM.md) and [the upstream protocol policy](stability.md).

## Verified web combinations

The matrix runs in Chromium with the original and modified PWA assets from separate binaries. For mixed pairs, Playwright changes the static asset source while keeping the API and session on the chosen server.

| PWA | Server | Verified outcome |
| --- | --- | --- |
| OpenTodo | OpenTodo | Registration, server task creation and Inbox rendering. The upstream browser E2E also verifies offline sync, phone layout, views, habits and MCP. |
| OpenTodo | GameOfTodo | Login and Inbox rendering with a task preserved from the original database. The extension entry is absent. |
| GameOfTodo | OpenTodo | Login and Inbox rendering with original data. The server advertises no extension contract, its extension endpoint returns 404 and the settings entry is absent. |
| GameOfTodo | GameOfTodo | Core Inbox, extension discovery, owner activation, Demo page and settings, persisted state after off/on, and settings layout at 390 and 1280 pixels. |

Run the matrix after `make build` with Playwright available and `OPENTODO_REFERENCE_BIN=/path/to/original/opentodo node scripts/e2e-extensions.mjs`.

## Protocol and data checks

- The HTTP tests run upstream import/export round trips and OpenAPI contracts. The sync client contract suite replays older request/response pairs. Two-browser offline sync is covered by the original E2E suite.
- A GameOfTodo SQLite backup restores the Demo Plugin's disabled state, saved data and receipt. The original task database opens on the GameOfTodo binary without advancing the upstream schema for plugins.
- REST and MCP coverage includes unauthorized callers, workspace-bound credentials, extension argument validation, legacy MCP tools/list, enable/disable, duplicate completion delivery, migration, handler failure and list-change notifications.
- The CLI smoke test uses the same server behavior and reports the result separately from the PWA matrix.

## Boundaries

The matrix covers Chromium PWA combinations. Android, iOS, other browsers, Obsidian and browser capture packages have no GameOfTodo UI compatibility claim. The upstream Obsidian and browser capture unit suites can run independently. Hosted multi-tenant and public demo deployments stay in base mode.

Stage 2 preserves the SDK v1 completion classifier, its receipts and the Demo Plugin's stored counter and preference. Additive event subscriptions and the retry queue are server-side. Original clients continue to upload the same ops and use their usual merge rules. MCP notifications use authenticated SSE on protocol 2025-11-25 and clients on older revisions may re-list.

The Stage 2 checks cover winning and losing sync writes, duplicate uploads, recurring occurrence completion and reopening, and the pause and resume of retries. The tenant restart test reopens the same disposable database and runs the normal retry job against a real Demo Plugin failure. Backup restoration preserves existing Demo settings, state and completion receipts.

The validation host is Linux. Android ADB reported no device or emulator, and the Android SDK and Java toolchain were unavailable. iOS requires Xcode and an Apple simulator. Native device checks were unavailable for Stage 2.
