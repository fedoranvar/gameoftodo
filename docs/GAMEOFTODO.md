---
title: GameOfTodo XP and levels
summary: Enable GameOfTodo, change your reward settings and follow your progress across workspaces.
audience: user
section: Guides
specs: [gameoftodo-core]
screens: []
order: 92
---
# GameOfTodo XP and levels

<picture><source srcset="images/gameoftodo-dark.webp" media="(prefers-color-scheme: dark)"><img src="images/gameoftodo-light.webp" alt="The GameOfTodo profile with level progress, workspace XP and recent rewards and reversals."></picture>

The server owner can enable GameOfTodo in **Settings → Extensions**. Choose **Open** to see your level, XP, next level, workspace progress and the 20 most recent visible rewards and reversals. In **Settings**, set the XP for a first task completion and the XP needed per level. Each account has its own settings.

A new player starts at level 1 with 0 XP. The initial reward is 10 XP and the initial level step is 100 XP. For any balance, divide XP by the level step and round down, then add 1 to get the level. The remainder is the progress within that level. Both the total and workspace figures use this calculation. A smaller balance can lower the level. Changing the step recalculates both figures immediately.

- Completing an existing task or a recurring occurrence earns XP for the account that completed it. A reopen or skip reverses that award for the same account, even if another editor reopens it. When a player earns a reward for the same task again, their first reward amount and rule version still apply. Other tasks use their current preferences.
- Ordinary Trash, restoration and purge preserve earned XP. Undoing a recurring completion can clear its completion and send the occurrence record to Trash in one update. That update compensates the reward.
- A reward records the task's workspace at completion. Its compensation uses the same workspace even if the task moved. A shared project outside your workspace memberships can contribute to your total. Your workspace list and recent history use your current workspace and project access. The overall balance retains your historical XP after access is removed or a workspace is deleted. Deleting the account removes its game data.
- The server awards XP when it processes a winning synced transition. Earlier task history and portable imports earn no automatic XP. A portable task export contains task data. A full server backup includes GameOfTodo preferences, the ledger and pending events.
- While disabled, GameOfTodo hides its pages and tools, keeps its stored data and pauses queued deliveries. New writes during that interval are outside its queue. A reopen during that time leaves an earlier reward in place. If that task completes again after enablement, its outstanding reward prevents a second award. A later observed reopen can reverse it. Pre-existing queued deliveries resume using their captured workspace and the preferences in effect at processing time.

The four read-only MCP tools follow the extension namespacing convention.

| Tool | Arguments |
| --- | --- |
| `gameoftodo.gameoftodo.player-get` | None |
| `gameoftodo.gameoftodo.progress-get` | Optional `workspaceId` for current workspace progress |
| `gameoftodo.gameoftodo.ledger-list` | Optional `workspaceId`, `limit` from 1 to 100 and `cursor` from the last page's `nextCursor` |
| `gameoftodo.gameoftodo.rules-list` | None |

The tools read the authenticated player's data. Ledger pages omit task identifiers and source events. Workspace-limited and dedicated agent credentials cannot call the game tools.
