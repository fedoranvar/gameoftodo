## 1. Server and SDK

- [x] 1.1 Implement the isolated plugin, transactional ledger, rewards, progression and access. Verify with plugin and extension integration tests and `go test ./...`.
- [x] 1.2 Verify collaborative transitions, sync, lifecycle, authorization, retries and backup restoration in HTTP, MCP, tenant and backup tests.

## 2. Client and documentation

- [x] 2.1 Build the Settings contribution. Verify with web unit tests, production build and four viewport/theme checks.
- [x] 2.2 Document player semantics and the SDK distribution audit. Run `make docs docs-check` and strict OpenSpec validation.

## 3. Compatibility

- [x] 3.1 Run `make check`, upstream sync contracts and four PWA/server pairs. Report native availability and remaining verification gaps.

## Verification

The combined `make check` run was interrupted in the Go suite. Its goals ran separately in the pinned Nix shell. All Go packages outside HTTP passed, and 1,019 HTTP cases passed across six shards. Focused post-fix checks covered the extension contracts, membership changes and backup recovery. The web suite passed 13,266 tests across three shards with four skipped, and all 28 performance tests, CLI smoke and both add-on test suites passed. Repository and deployment checks passed with the Node test runner serialized.

All 11 upstream sync client contracts, ten Chromium end-to-end scripts and four PWA/server pairs passed. Desktop and phone screenshots were reviewed in both themes. The browser build measured 359.5 KB gzip for the entry and 633.2 KB for its static closure. Android and iOS device checks were unavailable on the Linux host.
