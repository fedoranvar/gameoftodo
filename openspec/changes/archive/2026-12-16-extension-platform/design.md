## Design

A tenant builds its own registry and uses prefixed tables in its SQLite database. The extension schema has its own version and does not advance OpenTodo's user_version. An upstream archive includes the tables with its database snapshot. Upstream entity import/export stays portable.

The op-log resolver supplies net winning changes and the completion operation ID. A subscriber's storage changes and deduplication receipt share a savepoint in the core transaction. Subscribers are trusted compiled code limited by the SDK contract to quick, local storage updates. Failures roll back the subscriber's work and leave the core write eligible to commit. Devices receive the same upstream sync payload, and plugin state is requested from the server.

REST dispatch lives under /api/v1/extensions. Version 2025-11-25 MCP clients can listen for list change notifications via authenticated SSE on /mcp. POST retains JSON responses.

The UI uses settings cards, buttons, links and existing spacing. The client hides extension UI on a server with no discovery endpoint.
