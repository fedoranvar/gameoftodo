# GameOfTodo project memory

## Foundation

`fedoranvar/gameoftodo` is a GitHub fork of `OpenTodoApp/OpenTodo`. The reference is `f4fdc756022d5c4507646212560a5a81ebee82f8` (`v1.22.0-13-gf4fdc7560`). Its web package reports `1.22.1`. The Go module, license (AGPL-3.0) and Git history retain upstream identity and attribution. Fetching `upstream/main` works.

The server is Go with SQLite. The embedded React PWA uses Dexie/IndexedDB and a field-level last-writer-wins op log. Native shells host web views for non-native screens. The CLI, browser capture extension and Obsidian integration are separate API clients. The existing MCP transport is on `/mcp`, with bearer authentication and OAuth. OpenTodo’s agent tool registry also serves the in-app assistant.

The locked x86_64-linux Nix shell builds with official Node 24.22.3, npm 11.19.1 and Go 1.27.5. Official Node’s bundled zlib reproduces upstream’s compressed theme vectors. The aarch64-linux shell is pinned but was not run. All runtime checks use disposable accounts, databases and CLI config files.

## Extension platform

A self-hosted tenant registers trusted built-in Go plugins. The V1 registry reads embedded JSON manifests, verifies application and SDK majors, checks dependencies and permissions, and persists owner-controlled enablement. The PWA uses the optional auth status capability and extension catalog. Its Settings manager mounts extension pages and preferences and the task UI has action and block slots.

SDK v1 retains the original `task.completed` classifier and raw winning operation ID. Stage 2 adds permission-gated task lifecycle, normalized task completion, recurrence, habit check-in, target and tally events. The classifier distinguishes row ID, series/date, winning op and delivery ID. The built-in importer skips additive events.

The core transaction captures an outbox row before attempting delivery. A savepoint rolls back failed callback writes and receipts, and the tenant job retries pending work after commit and restart. Attempts are bounded with a persisted schedule. Disabling pauses the plugin's backlog and skips new events. Enabling resumes the backlog and resets parked attempts. Ordering is scoped to the plugin, actor and logical subject. See the [Plugin SDK](docs/PLUGIN_SDK.md).

Extension tables are namespaced in the same SQLite database and use independent plugin migration versions. The existing server backup includes them. Device sync and portable task import/export retain the OpenTodo schemas. Plugin state is server-authoritative.

The existing MCP server appends permitted, enabled tool, resource and prompt contributions. Modern eligible clients can subscribe to list-change hints over authenticated SSE. Older clients can re-list. The Demo Plugin is disabled by default and exposes the per-account counter, personal counting preference and `gameoftodo.demo.stats`.

## Verification

- OpenTodo baseline passed the CLI smoke, ten upstream Chromium E2E scripts, 11 client contract tests, 1,013 HTTP test cases split into six groups, and the original Go package tests outside HTTP. The official Node run passed the web unit suite with 13,260 passed and 9 skipped. Obsidian and the browser capture extension passed their original unit suites.
- GameOfTodo passed the four PWA/server pairs in [the compatibility matrix](docs/COMPATIBILITY.md), including upgrade of an original database. The extension manager was exercised at 390 and 1280 pixels in light and dark. The CLI smoke, all ten upstream Chromium E2E scripts and all 11 sync client contracts passed.
- The extension and HTTP suites cover duplicate delivery, losing writes, re-enable with data, dependencies, migration success and rollback, failure isolation, account access, export/import, the upstream API surface, and MCP contract and catalog changes. A full backup restoration verifies the disabled flag, plugin state and receipt.
- The GameOfTodo web unit run passed 13,262 tests and skipped four. Four route, guide and catalog checks found fixtures that needed the new extension surfaces. All 76 tests in the four affected suites passed after the fixes. Both versions passed all 28 web performance tests when run with one worker. The production web bundle measured 359.5 KB for the entry and 633.2 KB for its static closure, within the upstream gzip limits.
- The full GameOfTodo HTTP suite was run in six groups. The API guide, additive contract fixture and demo authorization checks that detected new surfaces were updated and passed on rerun.
- Two builds of Stage 1 on the locked shell produced byte-identical server binaries. ESLint, Knip, TypeScript, Go vet, staticcheck and the upstream dead-code and modernization checks passed. The focused settings, help, locale and screen suites passed all 90 tests after stabilizing the Settings route selection.
- The GitHub workflow passed its build, Go extension contracts, upstream sync contracts and four-pair PWA matrix on the Stage 1 commit. The focused Settings tests and hook lint also passed on the follow-up fix. [GitHub Actions run](https://github.com/fedoranvar/gameoftodo/actions/runs/49746551721).
- The pinned workflow adds registry, lifecycle, migration, MCP, REST, backup and browser compatibility gates alongside upstream CI. Repository, formatter, documentation, OpenSpec and translation checks passed after updating their fixtures and package map. Separate native-device runs were outside this verification.

## Stage 2 verification

The extension tests cover transition classification, backoff, parked events, ordered retries, isolation and deduplication. The tenant tests exercise Demo failure and recovery after reopening the database, and roll back a core mutation when outbox storage fails. The HTTP tests verify concurrent completion of the same recurring occurrence. The importer test covers completed CSV rows, import undo and an ordinary sync device named `import`.

All Go packages outside HTTP passed together. The single-package HTTP run hit the Go test ten-minute limit, and all 1,015 HTTP tests passed across six shards. Focused extension, tenant, HTTP, MCP and backup tests also passed with the race detector. The CLI smoke, ten upstream Chromium end-to-end scripts, 11 client contract tests and four PWA/server pairs passed. The web unit suite passed 13,266 tests with four skipped. The quick-add performance sample measured 2.04 ms against a 2 ms limit in the full run and passed in isolation. The other 27 performance tests, the browser capture and Obsidian suites, static analysis, and CI repository checks passed. Native bridge generation tests passed. Android and iOS execution was unavailable on the Linux host.

## Next iteration

Design the GameOfTodo Plugin's initial snapshot, reconciliation and period rules using the Stage 2 event contract. Decide how user time zones and late arrivals affect period boundaries, and which historic data participates. See the [roadmap](docs/roadmap.md#gameoftodo-plugin-roadmap) for GameOfTodo, DOM Protocol and Custom MCP.
