## 1. Implementation

- [x] 1.1 Persist and retry enabled deliveries, preserving the v1 SDK and its receipts. Verify with extension registry and backup tests.
- [x] 1.2 Derive task, occurrence and habit transitions from the resolver. Verify ordinary tasks, imports, repeat actions and concurrent offline pushes.
- [x] 1.3 Verify Demo recovery, restart, duplicate operation and enablement behavior with a disposable SQLite database.

## 2. Verification and release

- [x] 2.1 Update developer docs, project memory, compatibility and roadmap. Run make docs and make docs-check.
- [x] 2.2 Verify the make check targets, the CLI smoke and the four OpenTodo compatibility pairs. Run HTTP in six complete shards after the monolithic ten-minute timeout. Verify the web performance budget with a single-worker rerun of the quick-add sample. Record native test availability.
