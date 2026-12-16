---
title: GameOfTodo upstream workflow
summary: The baseline revision, NixOS environment and update workflow for GameOfTodo.
audience: developer
section: Internals
specs: []
screens: []
order: 90
---
# GameOfTodo and OpenTodo upstream

The fork starts at OpenTodo `main` commit `f4fdc756022d5c4507646212560a5a81ebee82f8` (`v1.22.0-13-gf4fdc7560`). The upstream web package reports `1.22.1`. The Go module, license and Git history retain OpenTodo's identity and authorship.

## Development on NixOS

```sh
nix develop
make build
make test
make cli-smoke
```

The locked shell provides official Node.js 24.22.3 with its bundled compression library and the Go launcher. The official build reproduces OpenTodo’s compressed theme link vectors. Go selects the toolchain named in `go.mod` and verifies it with the module checksum service. The initial Go and npm downloads need network access. The upstream lockfiles pin dependencies. `make web` builds the PWA into `internal/web/dist` before the server embeds it.

For a manual preview with a blank database, run `OPENTODO_DATA_DIR="$(mktemp -d)" OPENTODO_ADDR=127.0.0.1:18080 ./bin/opentodo`. The CLI smoke test starts its own loopback server and creates a separate data directory and CLI profile. Upstream browser E2E uses the Playwright version in `.playwright-version` and temporary databases. Use a disposable copy for testing upgrades of an existing database.

## Updating

```sh
git fetch --prune upstream
git switch -c update/opentodo
git merge --no-ff upstream/main
```

Review changes to the sync, HTTP and MCP handlers, migrations and client routing before resolving conflicts. Run the upstream checks and re-run the compatibility scenarios in [COMPATIBILITY.md](COMPATIBILITY.md) against the new baseline. Review the fork delta with `git diff upstream/main...HEAD` before merging the update into the fork's main branch. Update the reference revision in the extension CI workflow after recording the new baseline.
