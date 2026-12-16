---
title: GameOfTodo extensions
summary: Find, enable and use built-in extensions on a GameOfTodo server.
audience: user
section: Guides
specs: [extension-platform]
screens: [settings/extensions]
order: 91
---
# GameOfTodo extensions

<picture><source srcset="images/extensions-dark.webp" media="(prefers-color-scheme: dark)"><img src="images/extensions-light.webp" alt="The Extensions settings with Demo Plugin enabled and links to open its page and settings."></picture>

On a self-hosted GameOfTodo server, open **Settings → Extensions**. The list shows each extension's description, version, compatibility, state and errors. The owner can turn extensions on or off for the server. An extension that reaches its event retry limit keeps its pending work. After correcting the cause, turn the extension off and back on to retry it. An enabled extension can offer its own page and settings.

**Demo Plugin** starts disabled. Turn it on and open its page to see how many task completions this account has recorded since activation. The Demo Plugin settings let each person pause their own counter. Turning off the extension preserves the counter and preference. Completing a task offline affects the counter when its completion reaches the server. If you reopen a task and complete it again, it can count as a new completion.

The Demo Plugin MCP tool is `gameoftodo.demo.stats`. It reads the caller's own counter. It appears when the extension and the server's MCP setting are both on. The tool takes an empty arguments object. Existing MCP credentials, origin checks and limits still apply.

Full server backups carry extension data. The normal task export is intended for moving OpenTodo data between servers. To restore extension state, use a full server backup and a build with compatible extensions.

See [the SDK](PLUGIN_SDK.md) for the developer contract and [compatibility](COMPATIBILITY.md) for verified clients.

See [GameOfTodo XP and levels](GAMEOFTODO.md) for the progression plugin.
