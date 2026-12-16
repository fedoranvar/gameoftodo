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

Build extensions against the importable Go contract at `github.com/OpenTodoApp/opentodo/extensions/sdk`. The GameOfTodo plugin is under `extensions/gameoftodo`. The host registers trusted packages in `internal/tenant/services/extensions.go` and their React entry points in `web/src/extensions/contributions.tsx`.

## Manifest and lifecycle

A plugin carries an embedded JSON manifest with a slug ID, name, description, author and three-part version. Contract 1 evaluates the application's and SDK's supported major version, required plugin IDs and declared permissions. Each event subscription requires its event name in the permissions list. Method permissions are `rest.read`, `rest.write`, `mcp.tool`, `mcp.resource` and `mcp.prompt`. IDs and operation names are lowercase slugs. Dependencies initialize before dependents and must be enabled first. Disable dependent extensions before disabling a dependency.

The additive `workspace.read` permission grants directory and captured scope reads in methods. `storage.subject` permits plugins to opt in to subject ordering and account ownership within an event.

Registration precedes initialization and migration. The owner's enabled state survives restarts. On startup the registry calls `Enable` for compatible plugins that were enabled. Owners can invoke `Enable` and `Disable` through the state endpoint. The tenant calls `Shutdown` for initialized plugins in reverse dependency order. A failing disable hook still closes the plugin's entry points. Initialization and callbacks are guarded against Go panics. Plugin handlers must finish promptly and must not perform I/O outside the scoped SDK transaction. Trusted Go code shares the full host process and must be reviewed accordingly.

## Events and storage

### Event identity and ordering

`EntityID` identifies the affected OpenTodo row and `EntityType` identifies its kind. A repeating task normally has a series row and a separate occurrence record. Identify a logical occurrence by `ScopeID`, `SeriesID` and the floating `OccurrenceDate`. The latter comes from `occurrence_date` and falls back to the stored due date on older records. A move keeps the date when the record has an explicit occurrence date. A split can create a new series piece. OpenTodo's `split_from` lineage links those pieces. A final completion on the series itself uses the series ID and its current due date.

`OperationID` identifies the winning field op within the actor account. `Actor` is the account that uploaded the batch and owns the subscriber's data namespace. Identify a delivery by plugin, actor, event type and `ID`. The original `task.completed` retains the raw operation ID. New event IDs are the event type followed by a colon and the winning operation ID. Retries reuse the captured event. `Field`, `Before` and `After` describe the transition. The event also carries the winning record's completion time and its previous completion time, when present. `ObservedAt` is server time in Unix milliseconds. `Origin` is the device of the last changed winning field on the entity in the batch.

The SDK uses net changes per entity and field after OpenTodo applies its usual last-writer-wins rules. A losing or duplicate op and a batch that ends with the original field value have no effect. If a distinct later batch wins a reversal, it produces its own transition. A change that only replaces one non-null completion timestamp with another does not reopen or complete the task. Off-device delivery begins when an offline change commits on the server. Two devices completing the same open row can both have accepted ops, while only one transition opens the completed state. Another arrival order can produce a different sequence of intermediate transitions on another server. Events describe one server's history of winning commits. There is no global device-time order.

### Subscribable transitions

| OpenTodo behavior | SDK event |
| --- | --- |
| A task row is created | `task.created`, including occurrence records and tasks created already completed. Creation of an ordinary already-completed task does not emit a completion transition. |
| An existing task completes, reopens, or completes again | `task.completion_changed`. Its values are null when open and a timestamp when completed. A distinct recompletion has a distinct event ID. The original `task.completed` still uses the webhook classifier's precedence for creation and deletion, and only checks for a net null-to-value `completed_at` write. The Demo Plugin uses that original subscription and reads its counting preference when each attempt runs. |
| A completed task is moved to Trash or restored | `task.deleted` or `task.restored`. Use the completion and check-in snapshot to reconcile the affected row. Trash can also represent clearing a habit's past day or undoing its check-in. Permanent cleanup after Trash does not emit another event. |
| A recurring task advances or an occurrence is materialized | An advance of the series due date alone emits no completion. A completed occurrence record, including one created with a completion value in the same commit, emits `task.completion_changed` if it is not a habit. A skipped record can carry `completed_at` and does not count as a completion in this event. Reopening or recompleting a record affects that occurrence. |
| A habit is logged, skipped, reopened or corrected | `habit.checkin_changed` carries a transition between `open`, `full`, `tiny` and `skipped`. The SDK looks up the series habit flag because an occurrence may omit it. No committed check-in represents a missed day, so the calendar passing a day does not emit an event. |
| An amount habit's tally changes | `habit.tally_changed` carries the change to one device's tally row for the occurrence date. A tombstone counts as zero. Multiple tally rows contribute to a day; a tally write alone does not mean the habit goal was met. |
| A schedule or habit target changes | `task.recurrence_changed` carries the previous and current repeat rules after creation. `habit.target_changed` carries a changed `habit_period`, `habit_target` or `habit_amount` field. No past events are rewritten. |
| Historic data is imported | The built-in importer's batches emit no new event kinds. The original `task.completed` classification remains in effect, so initial completed imports with a creation field stay excluded. The server marks import writes internally. Ordinary sync uploads follow the normal transitions regardless of their device name. Restoring a full server backup restores the existing queue and receipts without scanning tasks for new events. |

A subscriber can use the completion and habit state events with Trash, restore and recurrence events to build a reversible projection. Subscribe to the state-change events for new projections and use the original `task.completed` for the legacy completion counter. A rule for daily, weekly or monthly periods needs an explicit calendar and time zone. `OccurrenceDate` is a schedule date, `CompletedAt` is a client or server supplied task value, and `ObservedAt` records when this server observed the transition. A future rebuild needs a defined starting snapshot and reconciliation with current OpenTodo state to cover imports, disabled intervals and legacy history.

### Delivery and recovery

The core mutation and each enabled subscriber's outbox row commit together. Queue storage errors abort that mutation so the writer can retry. A healthy stream gets its first attempt in the core transaction. Callback writes and the success marker commit together. An error or panic rolls back the callback's writes, records an attempt and lets the core mutation commit. The tenant job attempts pending events in fresh transactions, including after a restart. Outside effects are outside the SDK transaction and are forbidden in event callbacks. A callback can be invoked repeatedly before success, so this contract does not promise exactly-once delivery.

Retries are due after 1, 2, 4, 8 and 16 seconds following successive failures, subject to job scheduling. After six failed attempts the event is parked. Pending events are processed in sequence within one plugin, actor and scoped subject, using the logical occurrence for recurring records and tally rows. A failed head can hold later events in that stream. Other subjects and subscribers can continue. Successful rows record attempts and retain their captured payload for diagnosis. Original completion receipts still prevent counting an event restored or migrated from Stage 1.

Disabling an extension pauses pending work and skips new commits during that interval. Successfully enabling it again resumes queued work and gives parked rows a fresh attempt budget. Handler failures appear in the existing extension catalog and logs. A failure from Stage 1 that was never queued cannot be reconstructed by this migration.

Operators can inspect a full backup or open the live database read-only. Undelivered rows have `delivered=0`. A null `next_attempt` on those rows means parked. The timestamp is Unix milliseconds and zero means ready. The sequence identifies server capture order within the database.

```sql
SELECT seq, plugin, event_type, event_id, attempts, next_attempt
FROM gameoftodo_extension_deliveries
WHERE delivered = 0
ORDER BY seq;
```

`Data.Get` and `Data.Put` use the plugin ID and event actor or authenticated account as namespaces. Reads and MCP callbacks get read-only access. Per-plugin migrations run in order in one transaction at startup. They advance a plugin version in the platform's table and leave upstream `user_version` available for OpenTodo. The V1 migration API supports renaming keys in the plugin's own namespace. Preserve prior migration steps when appending one. An older plugin refuses storage created with a higher schema version.

Existing full SQLite snapshots include the prefixed extension tables. User deletion cascades plugin values, receipts and delivery history. Task import/export and the device sync protocol carry OpenTodo objects only. Extension data is server-authoritative, visible on connected clients, and has no separate offline replica. V1 runs on the self-hosted single-tenant path.

## HTTP and web

`GET /api/v1/extensions` returns the contract version, supported capabilities and plugin statuses. An original server can return 404. The PWA uses the optional `extensionContractVersion` in auth status before requesting the catalog. The PWA hides its extension entry when discovery is unavailable or the contract is unknown.

`PUT /api/v1/extensions/{plugin}/state` accepts an `enabled` boolean and requires an owner credential. Plugin methods are registered under `/api/v1/extensions/{plugin}/methods/{method}`. GET methods read without arguments. PUT methods may change the caller's plugin data. Calls require an authenticated account with unrestricted access to its own account-level extension data. Built-in web contributions use extension-owned components for pages, settings, task actions and task detail blocks. The Settings manager provides extension navigation. A missing matching web contribution leaves an API-only plugin visible in the registry.

## MCP

Register read-only tools, static resources or text prompts as SDK methods. The transport adds `gameoftodo.<plugin>.<method>` for tool and prompt names and `gameoftodo://extensions/<plugin>/<method>` for resource URIs. Registrations validate identifiers and prevent duplicate names within a surface. Tool arguments accept declared strings, booleans and integers. Prompt arguments are strings. A prompt returns text. Resource handlers take no arguments and return JSON content.

The existing `/mcp` HTTP layer authenticates callers and validates Origin. A dedicated agent account or workspace-limited token cannot access account-wide extension data. Discovery and dispatch check current lifecycle state. Original tools, prompts and resources continue through their existing handlers. The agent tool registry shared with the in-app assistant remains separate from extension contributions.

For MCP version 2025-11-25, clients that advertise `text/event-stream` during initialization receive list-change capabilities. An authenticated GET to `/mcp` with that Accept type and version header can open a bounded SSE stream. Plugin changes emit the corresponding tools, resources and prompts list-change notifications. Notifications are live hints. Clients reconnect and re-list after interruptions. Older negotiated revisions and JSON-only clients re-list on demand.

### Collaborative subjects and history reads

A plugin declaring `storage.subject` may set `Plugin.SubjectEvents`. The host then serializes that plugin's deliveries for each subject across authors. For supported task events, the host can supply `WorkspaceID` at commit and a `SubjectID` derived from the task or series creation op. The identity survives sharing a project, which changes the scope on existing records and ops. Older rows without the creation op use the scope and logical subject. SDK v1 subscribers that retain default ordering continue to use per-actor streams and existing receipts. Changing a deployed subscriber between ordering modes requires a queue and subject migration.

In a subject callback, `Data.ClaimSubject` can link that subject to the event author. `Data.SubjectOwner` retrieves that linked account's data within the same plugin namespace and callback transaction. A plugin can then reverse the original effect after a different author edits a shared task. User deletion cascades subject claims. `Data.ProcessingTime` reports the attempt time in Unix milliseconds. `Data.Insert` creates a key once and `Data.Records` pages a reserved key prefix in descending order.

Methods with `workspace.read` can read current `Data.Workspaces` and check `Data.ReadableScope` within their transaction. A workspace member may lack access to a shared project inside it. Check both when returning records with source details. The GameOfTodo ledger keeps a signed XP delta, rule and version, account, event and operation identifiers, workspace, task and optional occurrence, observed time, processing time and logical subject. When its totals index is missing, the plugin sums the ledger and resumes appending after the highest key. For a subject index rebuild, read each player’s history in journal order. Their first award gives the rule and amount. Their latest entry gives the workspace and whether the award is outstanding. Each subject can have at most one player with an outstanding award.

## Independent distribution

| Area | SDK v1 today | Minimal next step |
| --- | --- | --- |
| Go dependency boundary | The public Go facade can be imported from another module. It aliases host-owned contracts. GameOfTodo imports the facade and Go's standard library. The Demo Plugin predates the facade and uses the internal package. | Pin and publish a versioned SDK module or a supported facade release. Add an external build fixture and a small contract test host so extension tests can run against multiple SDK releases. |
| Server composition | Trusted plugin code is statically linked and selected by host wiring. A downstream build can import an external Go module and register it. The stock upstream build has no registry. | Generate the built-in registration from a build manifest with pinned Go module versions. Put the generic registry and contracts up for upstream review independently of the plugins. |
| Client composition | REST and MCP work without a matching web contribution. The optional React page is lazy-loaded from the host build and uses host-owned UI and localization. | Define a versioned web contribution API for routes, theme and localization. Use an independently testable web package with host-supplied primitives and build-time registration. |
| Data and assets | Migrations run in the SDK namespace with independent schema versions and backups. Go resources can be embedded in the plugin package. Web assets are currently packaged and signed with the PWA. | Publish schema upgrade fixtures and a web compatibility contract. Keep data migration and resource packaging under the plugin owner's release tests. |
| Compatibility and versions | Manifests carry plugin, SDK and app versions, with major checks and dependency IDs. There is no dependency version solver or per-capability minor negotiation. | Publish a tested host/SDK/plugin version matrix. Add capability or minor requirements only when a plugin needs them. |
| GitHub Releases | A plugin repository can publish source, versioned manifests and static build inputs. Users need a host binary built with those inputs to run the plugin. | Produce releases with reproducible inputs, a compatibility declaration and checksums. Verify the inputs during a downstream host build. |
| Extension Manager | The manager discovers compiled plugins and enables or disables them. Persistent data survives disablement. | Define verified installation and upgrade, rollback across migrations, and removal with an explicit data retention decision. Start with building a compatible host artifact. Dynamic loading, a marketplace and a separate runtime remain future work. |
