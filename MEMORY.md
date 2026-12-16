# GameOfTodo project memory

The GitHub repository `fedoranvar/gameoftodo` is a fork of `OpenTodoApp/OpenTodo`. `origin/main` and `upstream/main` started at `f4fdc756022d5c4507646212560a5a81ebee82f8` (`v1.22.0-13-gf4fdc7560`). AGPL-3.0 and upstream attribution are retained.

The upstream Go/SQLite server serves the embedded React PWA. The PWA uses Dexie/IndexedDB and a field-level last-writer-wins op log. Native shells host web views for non-native screens. The CLI, browser capture extension and Obsidian integration are separate API clients. The server already has a post-commit sync observer and one MCP transport on `/mcp`. See [architecture](docs/architecture.md).

Baseline checks use temporary databases and CLI config files. See [development and upstream](docs/UPSTREAM.md).

Stage 0 built the PWA, server and CLI with Node 24.22.3 and Go 1.27.5. The Nix shell resolved those tool versions and GNU Make 4.4.1 on x86_64-linux. The upstream CLI smoke passed on a free loopback port, including setup, task creation and completion, vault and export. The browser capture extension and Obsidian unit suites passed. The full upstream suites and browser runs continue from the preserved baseline binaries and source.
