# Technical decisions

## One Go codebase and a Vue 3 client

The team prefers Vue 3. TypeScript makes component inputs and API states explicit. A composable owns the health request and cancellation so that rendering stays separate from network behavior.

Go with chi keeps HTTP routing small and lets future workers share business rules with the API. PHP with Laravel offers more queue machinery out of the box. With Go we take responsibility for scheduling, shutdown and recovery tests. Only the API process exists at M1.

## PostgreSQL owns durable work, Redis coordinates rate limits

PostgreSQL and Redis run in Compose. The delivery design below is agreed but has not been implemented or load-tested.

- Persist approval, a fixed recipient list, message content and delivery jobs in one PostgreSQL transaction. A separate broker would require coordination to recover a crash between commit and publish. Database-backed jobs still need safe concurrent claims and recovery of abandoned work.
- Coordinate SMS and email pacing independently in Redis. This keeps frequent coordination off the durable write path. A PostgreSQL-only design would use fewer services. We have no measurement showing a database bottleneck at the case volume.
- A Redis outage must pause dispatch. Verify restart behavior and actual provider request timing across workers and retries before claiming a rate guarantee. A reservation alone cannot prove when a paused worker will send.

## Local execution and test scope

Use a single local entry point through Vite's API proxy. This avoids a separate development CORS setup. Rebuild the images to pick up source changes. Vite is a development server.

Run the default suite in short-lived Compose services to avoid host SDKs and browser downloads. A separate Playwright suite is planned because component tests cannot establish actual browser streaming or navigation behavior.
