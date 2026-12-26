# Technical decisions

## One Go codebase and a Vue 3 client

The team prefers Vue 3. TypeScript makes component inputs and API states explicit. A composable owns the health request and cancellation so that rendering stays separate from network behavior.

Go with chi keeps HTTP routing small and lets future workers share business rules with the API. PHP with Laravel offers more queue machinery out of the box. With Go we take responsibility for scheduling, shutdown and recovery tests.

## Database initialization and sample history

Run golang-migrate and the demo seed from one short-lived Go command before starting the API. An image initialization script would only run on an empty volume. Versioned migrations can also upgrade an existing volume. The SQL ships in the binary, so a checkout needs no host migration tool.

Store the unique seed marker, users and events in one transaction. Concurrent starts compete for the same marker. On failure the marker rolls back, allowing another attempt. Re-running the seed preserves consent changes and event timestamps. It will not restore manually deleted fixtures.

Anchor relative event ages to the first seed transaction. Use explicit examples for boundary cases and deterministic generated rows for volume. Event history supports repeated events and both orders of cart and purchase. The index groups each user's events by type and time for future existence checks. Query performance still needs measurement against the actual segment queries.

## Segment rules and time

Use a flat AND rule with exact city equality and independent event windows. Unknown fields, duplicate keys, empty filters and contradictory windows fail validation before any query. Ignoring a filter could increase the audience. Event order, product attributes and OR groups would need additional semantics and tests.

The product supports 1 through 365 whole days of history to keep the campaign window meaningful to marketers. The API and query builder both truncate the reference instant to UTC microsecond precision so direct callers get the same PostgreSQL boundaries. An event exactly N × 24 hours earlier is included, and a future event is excluded. This is elapsed time, independent of local calendar boundaries.

Use parameterized EXISTS and NOT EXISTS predicates to preserve one row per user even after repeated activity. Compute reach in a single PostgreSQL statement so all counts share a snapshot. Consent and a nonblank destination determine channel reach separately from segment membership. Missing destinations produce explicit false values so row-level reads into Go booleans agree with the aggregate counts. A preview does not freeze recipients or authorize delivery.

## PostgreSQL owns durable work, Redis coordinates rate limits

PostgreSQL and Redis run in Compose. The delivery design below is agreed but has not been implemented or load-tested.

- Persist approval, a fixed recipient list, message content and delivery jobs in one PostgreSQL transaction. A separate broker would require coordination to recover a crash between commit and publish. Database-backed jobs still need safe concurrent claims and recovery of abandoned work.
- Coordinate SMS and email pacing independently in Redis. This keeps frequent coordination off the durable write path. A PostgreSQL-only design would use fewer services. We have no measurement showing a database bottleneck at the case volume.
- A Redis outage must pause dispatch. Verify restart behavior and actual provider request timing across workers and retries before claiming a rate guarantee. A reservation alone cannot prove when a paused worker will send.

## Local execution and test scope

Separate process liveness from readiness. Compose checks `/api/live` so the UI can still start and explain a Redis outage. The badge uses `/api/health` and reports the most recent PostgreSQL and Redis checks. Parallel pings share one second to bound latency even when both fail. The response exposes only service names and boolean results. Each open tab adds two pings every ten seconds, a trade-off for automatic recovery feedback.

Use a single local entry point through Vite's API proxy. This avoids a separate development CORS setup. Rebuild the images to pick up source changes. Vite is a development server.

Run the default suite in short-lived Compose services to avoid host SDKs and browser downloads. A separate Playwright suite is planned because component tests cannot establish actual browser streaming or navigation behavior.
