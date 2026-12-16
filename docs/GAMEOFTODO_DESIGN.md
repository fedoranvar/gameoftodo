---
title: GameOfTodo design workflow
summary: Penpot project index, interface audit and review workflow for GameOfTodo.
audience: developer
section: Internals
specs: []
screens: []
order: 93
---
# GameOfTodo design workflow

Penpot is the visual source of truth for approved GameOfTodo interfaces. The application code defines actual behavior. Stage 3.1 covers design and review of optional presentation for a task manager. The Stage 3 plugin still owns its XP rules, ledger and account progress. The server and PWA retain the upstream task, workspace, REST, MCP and sync contracts.

## Penpot project

Studio `DOM Design` (`de39e24d-6832-8117-8009-1afcef946e0d`), project `GameOfTodo` (`3da07b5d-75c6-808b-8009-1b00fb8e49b2`).

| File | File ID | Purpose and verification |
| --- | --- | --- |
| [Foundations](http://127.0.0.1:9001/?screen=workspace&team-id=de39e24d-6832-8117-8009-1afcef946e0d&file-id=3da07b5d-75c6-808b-8009-1b00fba2043b&page-id=3da07b5d-75c6-808b-8009-1b00fba2043c) | `3da07b5d-75c6-808b-8009-1b00fba2043b` | `Tokens and styles` (`3da07b5d-75c6-808b-8009-1b00fba2043c`). Verified both saved editable boards, `8a949b1a-7aaa-80ee-8009-1b022c38ba4a` (light) and `8a949b1a-7aaa-80ee-8009-1b02325f59af` (dark). The light board was exported. Includes 38 semantic color tokens across two appearances and 14 shared spacing, size and radius tokens. |
| Components | `3da07b5d-75c6-808b-8009-1b00fbc38a05` | Created. Reserved for reusable components mapped to `web/src/ui` and the audit. |
| Current UI | `3da07b5d-75c6-808b-8009-1b00fbd230a1` | Created. Reserved for reconstruction of the captured screens. See the component map below. |
| Gamification | `3da07b5d-75c6-808b-8009-1b00fbe87f33` | Created. Reserved for the Stage 3 profile and Recent XP, which live under Settings → Extensions. |
| Periodic Activities | `3da07b5d-75c6-808b-8009-1b00fbf41982` | Created. Reserved for period states, history and reward drafts. |
| Global Overview | `3da07b5d-75c6-808b-8009-1b00fc024736` | Empty roadmap placeholder. |
| Concepts | `3da07b5d-75c6-808b-8009-1b00fc0fb06d` | Verified four saved editable boards on [A — Native](http://127.0.0.1:9001/?screen=workspace&team-id=de39e24d-6832-8117-8009-1afcef946e0d&file-id=3da07b5d-75c6-808b-8009-1b00fc0fb06d&page-id=3da07b5d-75c6-808b-8009-1b00fc0fb06e). |

The sRGB swatches are sampled from the browser's semantic colors. This Penpot instance offered Source Sans Pro as its only available font during the audit. The board and its type styles use that family as a visual stand-in for the bundled Inter in the application.

## Review and implementation

1. Reproduce the task flow on the current build with disposable data and record its routes, viewport and theme. Use the [interface guide](interface-guide.md) and [design system](design-system.md) for inherited controls, reading order, density and contrast.
2. Start from editable Penpot layers. Name drafts by route, state, viewport and theme. Keep raster references separate from the board to preserve editable text and controls. Show interaction states, including focus and narrow-screen layout, before requesting approval for implementation.
3. Review the boards in Penpot with the user. Record the chosen direction, approved board IDs and remaining decisions in the implementation proposal. Period definitions and rewards require separate approval even when a visual direction has been chosen.
4. For a behavior change, follow the [OpenSpec workflow](contributing/openspec.md). Use the existing extension contribution slots and shared React components. Verify the resulting behavior in the app on both themes at 1280 and 390 px and attach the comparison to the pull request.

## Penpot MCP

Use the connected local Penpot session. Read `high_level_overview` once per session and query `penpot_api_info` for the APIs in use. Call `execute_code` to confirm the team, project, file and current page before editing. Restrict changes to the GameOfTodo project. Reacquire handles after opening a file or page. When Penpot reports a lost connection, stop and ask the user to reconnect the plugin.

Create text, boards, shapes, components and tokens in the native API. Keep asset and shape names aligned with the application vocabulary. After a successful save, read the page and inspect the layer structure. Use `export_shape` for PNG review and SVG handoff, and inspect the resulting image before marking a board ready. Treat a rollback or save failure as unverified. If a board is intended to change with a theme, validate its token binding in Penpot before approval.

For editable backups, export each file from its dashboard card as a `.penpot` archive. Select **Include libraries** when a file uses shared assets. The MCP equivalent is `penpot.currentFile.export('penpot', 'include-libraries')` where supported. Date the archives and record team, project, file and page IDs with the snapshot. Test a restore into a separate project and check components, fonts, tokens and asset links. PNG and SVG exports serve as review artifacts. See [Penpot file export and import](https://help.penpot.dev/user-guide/export-import/export-import-files/).

## Current interface audit

The audit used the local Stage 3 working tree, a server built in the pinned Nix shell and disposable accounts. Playwright captured 14 views at 1280 and 390 px in both system themes. The fixture included tasks, a weekly and a monthly series, two habits, and XP awards and a reversal. The 390 px shots cover the responsive PWA.

| Audit capture | React implementation |
| --- | --- |
| `home`, `sidebar`, `task-list` | `web/src/app/Shell.tsx`, `Sidebar.tsx`, `TaskListView.tsx` and `task-list/useListScreen.tsx`. |
| `create-task` | `web/src/app/QuickAdd.tsx`, `QuickAddSheet.tsx` and `surfaces/QuickAddHost.tsx`. Wide screens use the inline field and narrow screens use a bottom sheet. |
| `edit-task`, `recurring-task`, `repeat-rule` | `web/src/app/task-detail/TaskDetail.tsx`, `TaskPageView.tsx`, the When editor, and `web/src/phone/screens/PhoneTaskPage.tsx`. |
| `habits`, `habit-history` | `web/src/app/habits/HabitsScreen.tsx`, `HabitBoard.tsx`, `HabitRow.tsx` and `HabitPage.tsx`. |
| `calendar` | `web/src/app/MonthView.tsx` and components under `web/src/app/calendar/`. |
| `settings`, `extensions` | Settings screens and `web/src/extensions/ExtensionManager.tsx`. |
| `player-profile`, `xp-history` | `web/src/extensions/gameoftodo/GameOfTodo.tsx`. Recent XP is part of the existing profile. |
| Mobile navigation and editing | `web/src/app/TabBar.tsx` and `web/src/phone/`. |

The app maps CSS variables to semantic classes in `web/src/index.css`, with token validation under `web/src/ui/tokens/`. The base UI uses bundled OpenTodo Inter. The observed gutters are 16 px on a narrow screen and 24 px from 768 px. Default radii range from 6 px for chips to 16 px for phone cards. The icon catalog is in `web/src/ui/icons/`. Use current screenshots when comparing exact glyphs, font metrics or layout states.

## Audit of periodic activities

| Existing behavior | Design implication |
| --- | --- |
| A scheduled habit is backed by a task with calendar recurrence. Its day can be kept, tiny, skipped, missed, due or a rest day. A skip preserves a scheduled habit's streak. | Reuse the Today habit card, check-in marks, month and year history, and explicit status labels for Dailies. Preserve the differences between a skip, a rest day and a miss. |
| A flexible target counts check-ins per week or month. The week follows the user's first-day setting and the month begins on the first. Days without a check-in are rest days. Skipping is unavailable for target and amount habits. | Reuse the target bar for Weeklies and Monthlies. Display incomplete live periods separately from closed unmet periods. Avoid inferring missed days from empty slots. |
| Amount habits measure a daily quantity and sum per-device increments. A partial amount counts like a tiny check-in. | Show the recorded quantity and target independently of any optional reward. A period reward cannot be inferred from a raw increment. |
| A task can repeat daily, weekly, monthly or by more specific calendar rules. After-completion rules move with the actual completion date. Calendar views can project future calendar occurrences. | Show the original recurrence and distinguish a future projection from an actual saved completion. Fixed-window activities and rolling recurrences need different period semantics. |
| Completing a recurring task records an occurrence and advances the series. Skipping advances the series. An overdue completion can jump over earlier dates. The normal completion history omits skips. | Reuse recorded occurrences and explicit exception events where available. An empty gap in completion history is insufficient to identify a miss or skip. A detached occurrence and its parent series need distinct identities. |
| Stage 2 exposes permission-gated occurrence and habit transitions. Stage 3 awards and compensates XP for observed winning task completions. It applies the existing access rules and excludes earlier history and portable imports from automatic XP. | Display period rewards as draft placeholders. Approve the actor, time zone, boundaries, late sync and edits, reward eligibility, reversals, reconciliation and historical coverage in a later spec. |

See [Habits](habits.md), [Habit days](habit-days.md), [Targets and amounts](habit-targets.md), [Repeat rules](repeat-rules.md), [Repeating on the calendar](repeating-on-the-calendar.md), the [Plugin SDK](PLUGIN_SDK.md) and the [Stage 3 guide](GAMEOFTODO.md). The implementation paths include `web/src/lib/habitDay.ts`, `habitTargets.ts`, `recurring.ts`, `recurrence.ts`, `internal/habits` and `internal/recurrence`.

## Concept directions

| Direction | Presentation | Review tradeoff |
| --- | --- | --- |
| A — Native | OpenTodo semantic colors, compact progress, standard task vocabulary. | Smallest departure from the existing interface. XP is easiest to overlook. |
| B — Gamified Minimal | XP and current level have a distinct card, with segmented period progress and selective indigo emphasis. | Most visible progress with familiar vocabulary. Tasks and XP compete for some attention. |
| C — RPG Inspired | Adventure log, Rituals and Journal use a warm palette and a shield icon. | Distinct visual identity. Alternative labels require review for discoverability and localization. |

The variant labels describe draft presentation. Future terminology choices belong in localizable UI. Keep the existing domain names in data, APIs and sync. Global Overview is reserved for its independent roadmap.
