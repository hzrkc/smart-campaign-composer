# Technical decisions

## One Go codebase and a Vue 3 client

The team prefers Vue 3. TypeScript makes component inputs and API states explicit. A composable owns the health request and cancellation so that rendering stays separate from network behavior.

Go with chi keeps HTTP routing small and lets workers share business rules with the API. PHP with Laravel offers more queue machinery out of the box. With Go we take responsibility for scheduling, shutdown and recovery tests.

## Database initialization and sample history

Run golang-migrate and the demo seed from one short-lived Go command before starting the API. An image initialization script would only run on an empty volume. Versioned migrations can also upgrade an existing volume. The SQL ships in the binary, so a checkout needs no host migration tool.

Store the unique seed marker, users and events in one transaction. Concurrent starts compete for the same marker. On failure the marker rolls back, allowing another attempt. Re-running the seed preserves consent changes and event timestamps. It will not restore manually deleted fixtures.

Anchor relative event ages to the first seed transaction. Use explicit examples for boundary cases and deterministic generated rows for volume. Event history supports repeated events and both orders of cart and purchase. The index groups each user's events by type and time for future existence checks. Query performance still needs measurement against the actual segment queries.

## Segment rules and time

Use a flat AND rule with exact city equality and independent event windows. Unknown fields, duplicate keys, empty filters and contradictory windows fail validation before any query. Ignoring a filter could increase the audience. Event order, product attributes and OR groups would need additional semantics and tests.

The product supports 1 through 365 whole days of history to keep the campaign window meaningful to marketers. The API and query builder both truncate the reference instant to UTC microsecond precision so direct callers get the same PostgreSQL boundaries. An event exactly N × 24 hours earlier is included, and a future event is excluded. This is elapsed time, independent of local calendar boundaries.

Use parameterized EXISTS and NOT EXISTS predicates to preserve one row per user even after repeated activity. Read matching users in one ordered PostgreSQL statement so all counts and the revision share a snapshot. Consent and a nonblank destination determine channel reach separately from segment membership. Missing destinations produce explicit false values so row-level reads into Go booleans agree with the aggregate counts. A preview does not freeze recipients or authorize delivery.

## Counting and validating personalized copy

Count Unicode code points after NFC using Go's `utf8.RuneCountInString` and TypeScript's `Array.from`. This handles canonically equivalent Turkish letters and avoids counting UTF-16 surrogate pairs twice. Go makes the final decision. Both test suites read one fixture from a read-only Compose mount so their Docker build contexts stay separate.

Normalize CRLF and lone CR to LF before counting and checking control characters, both in templates and after substitution. This keeps Windows line endings consistent with the Vue counter. SMS and email body allow LF as the only control character. The single-line subject rejects all three line endings.

A combined emoji can contain several code points. Grapheme segmentation would add another version-sensitive algorithm to both runtimes. The 160 and 80 limits are product rules. Real SMS capacity depends on GSM-7 or UCS-2 encoding and multipart overhead. The composer does not estimate carrier segments or cost.

Require each template to pass even if no recipients are reachable or a short name would bring the message under its limit. Replace all exact `{{first_name}}` tokens in one pass, normalize the entire result again and reject leftover braces or invalid controls. An inserted name cannot introduce another substitution. Check overflow only on the channels reachable for that recipient.

Reuse the preview query in one read-only PostgreSQL statement. For the demo audience, materialize first names and eligibility flags in memory so rendering holds no database connection. Return only aggregate results and fixed error codes. At approval we revalidate against the actual snapshot because names and consent can change after preview.

## Draft generation and trust boundaries

Choose a provider once at startup. An explicit override takes priority over key detection. No key is needed for the deterministic Mock. Silent fallback would hide production failures and confuse Mock results with real model behavior.

Both providers stream text through the same Go service. The [Claude adapter](backend/internal/generation/claude.go) calls the Messages API with a fixed system prompt, a separate JSON user message containing only the brief and distinct cities, and a [closed schema](backend/internal/generation/schema.json) in [output_config.format](https://platform.claude.com/docs/en/build-with-claude/structured-outputs/raw-json-schema). No recipient names, addresses, database access, tools or approval operations are available to the model. Treat the brief and model output as untrusted. A schema cannot establish that targeting or offers match the brief. That requires separate semantic evaluations and human review.

Skip leading `thinking` and `redacted_thinking` blocks without forwarding their data or signatures. Enforce consecutive block indices and require exactly one text block in the [Claude stream](https://platform.claude.com/docs/en/build-with-claude/streaming). Require normal termination (`end_turn` followed by `message_stop`) before parsing the assembled output. A refusal, truncated response or provider error cannot complete the draft. Propagate cancellation upstream. Limit generation to 60 seconds, individual database lookups to three seconds and assembled model text to 64 KiB. The city query finishes before the provider call. The recipient query runs after template validation.

Require either a status-only clarification or a complete draft. Reject duplicate, unknown and missing fields. Reuse the segment parser and validate templates and personalized copy on reachable channels. Resolve generated city names against the original PostgreSQL values using trimmed NFC, Turkish lowercase and explicit Turkish-to-ASCII aliases. Unknown names and collisions require clarification, even on an exact spelling. Never use fuzzy matches or drop a city filter. Direct preview and content validation retain exact city matching.

## Audience preview in Vue

Use `fetch` to POST the brief and read SSE from the response. Native `EventSource` cannot submit the JSON body. Decode UTF-8 incrementally and buffer incomplete frames across reads. Show the provider from `start` and keep deltas out of targeting. Only a well-formed `complete` triggers preview. EOF before a terminal event is an error.

Brief edits and new generations invalidate both requests. Abort on cancellation or unmount and check request IDs before updating the UI because responses can already be queued. Client deadlines of 65 seconds for generation and six seconds for preview allow for the server deadlines. Refresh and retry reuse the completed segment to avoid another model call. A failed preview never displays zero counts.

## Streaming editor and approval readiness

Browser counters provide immediate feedback while typing. Once the current validation report arrives, use Go's template lengths for display and its verdict for readiness. Unicode versions may differ across runtimes. An edit discards the report and restores the local counter immediately.

The [incremental scanner](frontend/src/utils/partialDraft.ts) extracts only the three root copy strings for read-only display. It carries incomplete escapes across deltas and skips nested structures. This small subset needs no additional dependency. The scanner cannot validate a proposal. Only the API's `complete` event can replace the editable draft and start the audience and content checks. Mock pacing applies only to the running API. Offline evaluations and Claude keep their own timing.

Keep a generated baseline and create a new draft object for each edit. An edit immediately invalidates the previous report and cancels its request. Debounce the next validation by 400 ms. Only a report for the current draft object can unlock readiness. Refresh both checks if channel counts disagree. Matching counts cannot prove identical recipients because the two queries have separate reference times. Approval validates the exact recipients again.

Keep manual edits in memory during regeneration and require confirmation before replacing them. If a new stream fails or needs clarification, restore the previous draft for the same brief and recheck its reach and content. Changing the brief clears the draft. A shared message field handles counting, validation feedback and read-only display across SMS, subject and body.

## Evaluating campaign proposals

Use hand-labeled briefs and deterministic checks in the default suite. The Mock covers its two demo patterns and refusal paths. Replayed JSON exercises additional cases without teaching the Mock the expected answers. The optional Claude smoke run uses the same scorer and a six-case subset. Keep live costs and variable model behavior outside the default test gate. Identify the prompt by the first 12 hexadecimal digits of SHA-256 over the system prompt, one LF and the embedded schema bytes.

Compare the city and unordered AND conditions, then compare exact matches among the first 12 seed users at `seeded_at`. Equal counts can hide different recipients. Matching sample IDs alone can also hide a wrong time window. Check channel-specific rendering against every reachable recipient at the same instant. Unsupported targeting and prompt injection require clarification. A provider failure cannot count as a successful refusal.

Each fixture lists permitted commercial terms. Require each listed term at least once across the draft. Check all three fields independently for additional promises, including unnumbered discounts, percentages, Turkish lira amounts, coupons and Turkish or English free shipping. A different amount or code fails even if the correct value appears elsewhere.

Generic wording such as “fırsat”, “avantaj” or “offer” triggers review only when the brief permits no offer. It cannot satisfy a required percentage, amount, code or shipping promise. Extra benefits such as gifts, cashback or bonuses always trigger review, even alongside an authorized discount.

Interpret Turkish grouped TL amounts such as `1.000 TL` as 1000. Half-price wording must match a 50% permission. Flag multi-buy promises and common deadlines separately because no fixture authorizes them. Pattern matching can miss paraphrases and mistake a price, negation or product identifier for an offer. These checks help detect regressions in the fixture set. They do not establish semantic correctness for arbitrary briefs or act as a production approval gate.

## Approval and replay

Bind each preview to an opaque `audience_revision`. The API computes HMAC-SHA256 over the parsed rule and ordered matches, including each user ID, eligible destinations and the names used for personalization. The database holds a shared random key across API restarts. The reference time is excluded so an unchanged audience can still be approved. A change to membership, reach, a reachable address or a reachable name requires another review even when all counts agree. The revision exposes no individual record and grants no permission to send.

A moving segment can repeatedly return `409 audience_changed` as events enter or leave the window between preview and approval. The operator must refresh and review again. We accept that friction to keep approval tied to the exact reviewed audience. Even a same-size swap can change who receives a message.

Reserve the approval UUID under a unique constraint. Under PostgreSQL READ COMMITTED, a competing insert waits for the winning transaction and a subsequent SELECT can read its receipt. Compare the parsed rule, revision, NFC/LF templates and optional UTC schedule before returning that receipt. A replay must succeed even after the audience changes. The browser retains an uncertain request in memory for explicit retry. Reloading loses that recovery path.

For a new approval, use the database approval timestamp for event windows. Validate and render from the same in-memory members used to check the revision. Stream rendered rows into PostgreSQL via COPY, enforce one row per campaign, user and channel, then insert one job per row. Roll back the whole operation on failure. No model, provider or Redis call runs in this transaction.

Storing destinations and personalized messages costs space and creates a copy of contact data. It keeps length guarantees and retry payloads stable after profile edits. The demo uses synthetic data and materializes the audience in memory. Larger deployments need capacity and retention policies. Dispatch must still check current consent before every attempt.

## One-time campaign scheduling

Use the existing PostgreSQL due-job index. A nullable `campaigns.scheduled_at` records the original intent independently of retry times. Initialize each job's `available_at` to that timestamp or to `approved_at` for immediate delivery. The normal worker claim and consent checks apply. This needs no new scheduler process, Redis timer or job status.

Validate the future-time rule against the database approval timestamp only after winning the idempotency key. Checking before replay could reject a retry of a committed approval after its start time. A database constraint enforces the same strict boundary. Reject precision finer than microseconds so storage cannot move dispatch earlier.

The browser converts local input to UTC, rejects skipped local times and previews the chosen instant. Repeated daylight saving times use the browser's earlier occurrence. PostgreSQL computes the remaining delay for the dashboard so a skewed client clock cannot advance delivery. Scheduled time is a lower bound. Outages or a backlog can delay actual requests.

## PostgreSQL owns durable work, Redis coordinates rate limits

Compose starts PostgreSQL, Redis and one worker by default. Approval creates pending jobs that the worker dispatches to the local simulator. Redis coordinates worker requests across campaigns.

- Persist approval, a fixed recipient list, message content and delivery jobs in one PostgreSQL transaction. A separate broker would require coordination to recover a crash between commit and publish. Workers claim and recover jobs in PostgreSQL.
- Coordinate SMS and email pacing independently in Redis. This keeps frequent coordination off the durable write path. A PostgreSQL-only design would use fewer services. We have no measurement showing a database bottleneck at the case volume.
- A Redis outage must pause dispatch. Verify restart behavior and actual provider request timing across workers and retries before claiming a rate guarantee. A reservation alone cannot prove when a paused worker will send.

## Mock provider observations

Run the simulator as a separate HTTP process on the Compose network. It shares the PostgreSQL instance to keep local setup small. It owns two tables with no references to campaigns or delivery jobs. This keeps evidence across service restarts and makes the provider dependent on the same database availability as the API.

Record request arrival at the handler entrance, before parsing and locking. Persist it only for valid, committed attempts. Reserve the key on the first attempt, lock its row and compare a hash of the decoded fields in fixed order. This allows harmless JSON formatting changes. The provider stores only hashes for keys and payloads. They support equality checks and are unsuitable for protecting low-entropy personal data. Use synthetic inputs only.

Commit the decision and observation together. Delay the response or terminate the HTTP connection after commit so a client can lose evidence of a successful acceptance. An accepted key retains one message ID across restarts and scenario changes. Deterministic first-attempt faults make retries reproducible. The sender owns consent checks. PostgreSQL stores the next retry time. Initial requests and retries use the same pacing path.

## Worker ownership and consent

Each process claims one due job with `FOR UPDATE SKIP LOCKED`. This avoids waiting behind a busy worker or reserving a batch while consent changes. A partial index orders pending jobs by availability and processing jobs by lease expiry. The database clock sets a 15-second lease. A new claim rotates its token but keeps the job's unique provider key. An eight-second work deadline, a three-second HTTP timeout and a separate two-second completion budget leave room for recovery without heartbeats.

Just before dispatch, a short transaction checks the current lease and the live consent flag for the frozen channel. It records either an opt-out or the start of one attempt. A failed lookup blocks sending. An opt-out committed after that check cannot retract a request already authorized. No database lock spans the provider call. Disable redirects and automatic HTTP body replay so a second POST must pass through the worker again.

Store each result against its own token. A late receipt can complete an old attempt without overwriting the newer owner's job or reversing an opt-out. A crash between authorization and recording the response leaves an uncertain attempt. After lease expiry, a worker checks consent again and can safely replay the frozen payload while the provider retains its key.

Start one worker by default to dispatch due jobs automatically. Use `--scale worker=0` when inspecting existing snapshots. Before claiming, read permit and cooldown keys for both channels in one Redis MGET. Pass the eligible channels to the claim query. This lets a single worker reach due email jobs behind blocked SMS jobs and vice versa. A Redis read failure stops claims.

## Retry budget and evidence

Keep the total authorization count for backoff and reporting. Subtract recorded HTTP 429, 502, 503 and 504 responses when checking the three-attempt budget. HTTP 408 and 500, uncertain results and incomplete authorizations with NULL status still count. The simulator's temporary 500 is specific to one key. Pausing the channel on each such failure would stall unrelated jobs.

A service rejection at or after one hour from the earliest recorded authorization ends the job as `failed`, or `unknown` if a previous attempt was uncertain. Check this window only when saving a new service rejection. A job whose Retry-After exceeds an hour can still succeed on its next attempt. A valid receipt resolves uncertainty. Operator requeue remains out of scope.

Persist the result and next eligible time together using the database clock. The local delay doubles from one second, including less than 250 ms of jitter up to a 60-second cap. Honor a later Retry-After in full. An overflowing all-digit delay is parked in year 9999. Recheck consent and reuse the frozen payload and provider key. A 502 or 504 can hide an upstream acceptance, so safe retries depend on the provider retaining that key.

Use `httptrace.GotConn` to distinguish a transport failure before connection acquisition, including a stalled DNS lookup, from a possible submission. In the first case, pause the channel and call `ReturnUnsent` to remove only this authorization. If no connection is ever obtained, the job can wait indefinitely, as during a Redis outage. After connection acquisition a transport error counts as uncertain. A crash before cleanup also leaves an uncertain attempt.

## Global channel pacing

A 429, 502, 503 or 504 pauses only the affected channel. Accept Retry-After seconds or an HTTP-date. A valid future deadline can extend a pause up to 60 seconds. Otherwise, including failed connections, use one Redis script to increment a channel counter and pause for 1, 2, 4, 8, 16, 32 and then 60 seconds. Late replies without a valid deadline during a pause neither extend it nor increment the counter. The counter expires after five minutes without another increment. An acceptance clears the counter without canceling an active pause.

Without a usable Retry-After, even one service rejection pauses the channel for at least one second. Occasional 503s can therefore cut throughput sharply when the provider is otherwise healthy. In an independent audit reported by the owner, four workers delivered about 116 messages per second under normal conditions and about 30 when 5% of requests returned 503. No messages were lost. We accept this throughput cost to preserve queued messages during outages.

If a graceful worker shutdown cancels a request just before connection acquisition, the worker safely returns the unsent job to the queue. It also starts a one-second pause on the first such failure and logs `provider_unreachable`. That log entry alone cannot distinguish shutdown from a provider outage.

A Redis write failure cannot prevent recording the provider result and per-job deadline in PostgreSQL. Loss of Redis state clears both pause and counter. An already dispatched request can still complete.

The availability read can go stale. A Lua script checks for cooldown and takes a permit atomically using SET NX and a ten-second expiry. A worker that loses the race releases its unsent claim and polls again. The lease token identifies the owner. The winner waits a full 10 ms outside any database transaction, even on a cold start. Workers cannot save credits or reserve future slots. Check ownership and cooldown before consent and again before sending.

If coordination fails before the POST, release the current lease and remove only its unsent authorization in one statement. A job with an earlier attempt returns to `retry_pending`. A first attempt returns to `pending`. The retry deadline stays unchanged. A failed cleanup falls back to lease recovery.

Releasing at reservation time would allow a delayed sender to bunch up with its successor. The private Go provider records arrival before its first body read. The client uses HTTP/1.1 Expect: 100-continue and releases the permit on that interim response, independent of the final processing delay. Without that signal it holds the permit through the call. A Lua compare-and-delete prevents a late release from unlocking a new owner. The expiry exceeds the eight-second work budget. A crashed holder can stall its channel until expiry.

This prioritizes spacing over saturation. Redis, consent and HTTP latency reduce throughput. The arrival signal relies on direct communication with this simulator. A proxy answering on the provider's behalf would change that assumption. A Redis check cannot atomically guard a network send against arbitrary process pauses, clock changes or loss of Redis state after the final check. Measure actual provider arrivals and distinguish observed bounds from a guarantee under every failure.

## Local execution and test scope

Separate process liveness from readiness. Compose checks `/api/live` so the UI can still start and explain a Redis outage. The badge uses `/api/health` and reports the most recent PostgreSQL and Redis checks. Parallel pings share one second to bound latency even when both fail. The response exposes only service names and boolean results. Each open tab adds two pings every ten seconds, a trade-off for automatic recovery feedback.

Use a single local entry point through Vite's API proxy. This avoids a separate development CORS setup. Rebuild the images to pick up source changes. Vite is a development server.

Run the default suite in short-lived Compose services to avoid host SDKs and browser downloads. It exercises the API, worker and mock provider together against a small audience with hand-checked recipients. Compare actual provider keys and payloads to detect misdelivery that matching totals could hide.

Keep Chromium in the optional `make test-e2e` target. Component tests cannot establish browser streaming, native dialogs or navigation through a page reload. The first browser run exposed that plain HTTP on a Docker service hostname lacked `crypto.randomUUID()`. Use loopback inside the frontend network namespace to match local use. Block approval when the browser cannot issue a key. This preserves the retry contract without exposing a host port or substituting a weak identifier.

## Delivery progress and service status

A single SQL statement reads the approved counts, job states and simulator evidence at one snapshot. Attempts and observed requests are counted separately for each job to avoid multiplying rows on retry. Reject inconsistent totals instead of reporting false completion. Only approved templates and aggregate counts leave the API. A campaign URL survives reloads without storing personalized content in the browser. This local demo has no access control.

Count terminal jobs once, including unknown outcomes. Keep worker confirmations and unique mock acceptances separate. A lost acknowledgement can leave evidence of acceptance even if consent later blocks a retry. The simulator shares PostgreSQL for this demo. A remote provider would need a separate reconciliation mechanism.

Serial polling avoids overlapping queries and persistent connections. Each active tab reads one campaign roughly once a second during dispatch. While scheduled, wait for the remaining server delay clamped to 1–30 seconds. Back off to ten seconds on errors. Stop at completion. Costs grow with audience size and active viewers. Measure query latency and consider cached summaries or push updates before increasing scale.

Keep API liveness and readiness independent of dispatch. A shared, database-timed heartbeat records the most recent worker poll about every three seconds. It expires after 15 seconds and cannot identify a single stalled replica. Probe the mock process and Redis separately. The worker logs channel, outcome and HTTP status after persisting an attempt. HTTP and worker error logs use fixed reasons and service flags. Omit request bodies, raw errors, credentials and recipient details.
