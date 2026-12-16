# GameOfTodo project memory

## Foundation

`fedoranvar/gameoftodo` is a GitHub fork of `OpenTodoApp/OpenTodo`. The reference is `f4fdc756022d5c4507646212560a5a81ebee82f8` (`v1.22.0-13-gf4fdc7560`). Its web package reports `1.22.1`. The Go module, license (AGPL-3.0) and Git history retain upstream identity and attribution. Fetching `upstream/main` works.

The server is Go with SQLite. The embedded React PWA uses Dexie/IndexedDB and a field-level last-writer-wins op log. Native shells host web views for non-native screens. The CLI, browser capture extension and Obsidian integration are separate API clients. The existing MCP transport is on `/mcp`, with bearer authentication and OAuth. OpenTodo’s agent tool registry also serves the in-app assistant.

The locked x86_64-linux Nix shell builds with official Node 24.22.3, npm 11.19.1 and Go 1.27.5. Official Node’s bundled zlib reproduces upstream’s compressed theme vectors. The aarch64-linux shell is pinned but was not run. All runtime checks use disposable accounts, databases and CLI config files.

## Extension platform

A self-hosted tenant registers trusted built-in Go plugins. The V1 registry reads embedded JSON manifests, verifies application and SDK majors, checks dependencies and permissions, and persists owner-controlled enablement. The PWA uses the optional auth status capability and extension catalog. Its Settings manager mounts extension pages and preferences and the task UI has action and block slots.

The single V1 event is `task.completed`, derived from a net winning OpenTodo field transition. It keys off the final winning operation ID and batch actor. Plugin writes and receipts share a savepoint in the core transaction. Disabled subscriptions skip delivery. An error rolls back the subscriber’s writes, preserves the core task transaction and is reported in Settings.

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

## Next iteration

Define repeat-task and habit event semantics before calculating progression. Specify replay after plugin handler errors and how to reconcile server-authoritative state across installations. Decide whether MCP clients need resumable list notifications. See the [roadmap](docs/roadmap.md#gameoftodo-plugin-roadmap) for GameOfTodo, DOM Protocol and Custom MCP.
