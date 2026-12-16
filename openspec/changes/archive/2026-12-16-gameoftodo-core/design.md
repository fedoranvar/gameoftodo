## Identity and attribution

One server account maps to one player. The operation author earns XP for a committed completion. A reopen or skip compensates the current reward owner even when another participant wrote the winning operation. Subject ordering spans actors for plugins that explicitly opt in. Legacy SDK subscriptions retain their existing delivery order and event identities. Recurring subjects use the series and occurrence date from Stage 2.

Capture workspace placement at source commit. A reversal uses the award's workspace and original rule. Completed task history survives ordinary Trash, restore and permanent deletion. Undo of a newly materialized recurring completion can clear its completion while tombstoning the record. This transition compensates the award. A completion transition after a previously observed reopen awards the original personal amount for that subject when available, otherwise the currently configured rule. A completion with an outstanding reward does nothing, including after an unobserved disabled-interval reopen. Pending events retain their original attribution and are evaluated with the rule in effect when processed.

## Storage and privacy

Persist individual signed operations in independent plugin storage. Profiles and workspace balances derive from the same ledger. A player exists logically from the first read at level 1 and zero XP, with persistent records created when needed. Full backups carry extension data and the delivery queue. Portable task export and import carry tasks. Existing tasks and disabled periods are never scanned for rewards.

Membership controls workspace statistics and history visibility. A project grant also controls visibility of history originating in that project's scope. The global aggregate includes the player's own historical XP after access is lost. Restricted workspaces, task identifiers and source events are excluded from public history. User deletion purges their player history through the SDK account namespace.

## Progression and interface

Default award is 10 XP, configurable from 1 to 1,000 per player. Each level costs a fixed 100 XP by default, configurable from 1 to 100,000. For nonnegative XP, level is 1 plus integer division by the step. The remainder is progress toward the next level. A constant step is understandable from the displayed numbers and allows levels to be recalculated without rewriting rewards. The owner uses the extension manager to enable the plugin instance-wide.

The profile and preferences live under the existing Extensions screen. They add no task properties, sidebar destinations or shortcuts. The Settings pane keeps its existing scroll regions. The contribution loads on demand and adds no dependencies or independent service.

## Distribution

Put plugin code behind an importable SDK facade. Keep discovery and host adapters in the application. Document remaining web composition, Go compatibility, migration tooling and release coordination gaps before adopting an installation mechanism.
