## Context

The resolver coalesces winning writes, and the tenant currently invokes completion subscribers inside the op transaction. A callback failure rolls back its savepoint and leaves only a status message.

## Goals

Preserve SDK v1 completion semantics and receipts. Capture committed source transitions and observe recurrence identity from the final transaction snapshot. Store each subscribed delivery with the source mutation. The projection remains server-authoritative.

## Decisions

- Enqueue in the existing transactional observer. Keep the synchronous first attempt for healthy streams so existing SDK v1 readers still see completed updates immediately. Failing callbacks leave a committed delivery behind. A queue storage error aborts the op transaction so an accepted mutation cannot silently lose its delivery.
- A savepoint contains the handler's SQLite writes and delivery success marker. Retry in a fresh writer transaction through the tenant job runner. Limit attempts with a durable backoff and park exhausted rows. Reserve ordering within one plugin, actor and logical task or occurrence. Pause queued work on disable, skip commits made while disabled, and reset parked rows on re-enable.
- Preserve the original completion ID and receipt namespace. New event IDs include their kind and source operation. Store payloads and successful delivery records for diagnostics and audit. Use scoped recurrence identity and floating occurrence date, with the old due-date fallback. Store field transitions and a small set of non-content fields, including no task text.
- The upstream winner and import policies drive derivation. Completed occurrence creation is distinct from ordinary task creation and explicit completed imports. Habit amount tallies are component changes and a habit check-in is a state transition. The queue represents server commit order and survives source op compaction.

## Risks

The synchronous attempt retains the existing callback latency constraint. An exhausted event holds later events for its own stream until an owner retries it by re-enabling the plugin. Delivery history increases backup size in proportion to subscribed events and cascades with account deletion. There are no new dependencies or client assets.
