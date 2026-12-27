# Smart Campaign Composer

## Scope

Turn a marketer's brief into a proposed audience, SMS and email with Claude. A human reviews and approves the campaign before asynchronous mock delivery and live tracking. Use synthetic recipients only. Support immediate delivery and one-time scheduling. Keep cancellation, rescheduling, recurrence, A/B variants and per-recipient language selection out of scope.

Use English for code, comments, UI, repository documentation and commits. Discuss work with the owner in Turkish, using English technical terms as needed. Support Turkish briefs and natural Turkish copy, including names and diacritics.

## Working agreement

- At session start, inspect Git status and the latest approved milestone. Read relevant decisions and setup notes when available. Preserve unrelated edits. Keep CASE.md and EVALUATION.md unchanged.
- Work on one milestone at a time. State its acceptance criteria and failure cases first. Make routine local implementation and test choices independently within the agreed scope.
- Review each milestone diff using [REVIEW.md](REVIEW.md) before requesting owner approval.
- Bring changes to architecture, significant dependencies, business rules, delivery guarantees or scope to the owner before implementing them. Explain the trade-off and how to verify it. Surface conflicting requirements for joint review.
- At the end, summarize changes and decisions, point to specific review locations, report observed test results and gaps, and provide a short manual check. Stop for owner approval before committing or starting the next milestone.

## Target architecture

The Vue UI, Go API and private mock provider run after database initialization. Redis starts independently. Approval creates pending jobs. One worker runs by default and processes due jobs through the local mock provider. PostgreSQL schedules bounded retries. Redis coordinates channel pacing. The dashboard polls campaign progress and delivery service health separately.

- Keep `/api/live` independent of external services. The UI uses `/api/health` for readiness. Check both PostgreSQL and Redis with a shared deadline and return only their availability.
- Vue 3 and TypeScript present the draft and progress. The Go API owns validation, preview and approval. Go workers share the domain rules. A separate mock HTTP provider simulates SMS and email delivery.
- Keep Go HTTP handlers limited to request parsing and response formatting. Separate business rules from database access.
- Give each major Vue screen section its own component. Keep API calls and SSE lifecycles in composables.
- PostgreSQL owns users, events, consent, approved content, recipient snapshots, durable delivery jobs, retry scheduling and results. Commit approval and job creation in one transaction.
- Redis coordinates pacing, shared cooldowns and consecutive failed probes per channel. Pause dispatch if coordination is unavailable. Keep waiting and provider I/O outside database transactions.

## Campaign rules

- Treat briefs and model output as untrusted. Validate structured JSON on the server. Never execute model-generated SQL or let the model authorize a send.
- Allow AND combinations of city equality and presence or absence of `view_product`, `add_to_cart` or `purchase` within the last N days. Explain unsupported or ambiguous targeting and block approval until resolved. Never silently drop a condition.
- Use `segment.Parse` for untrusted rule JSON. Accept integer event windows of 1–365 days. Bind SQL parameters using a single server-controlled UTC reference time truncated to microseconds. Test both inclusive boundaries.
- Show a readable segment summary, matched users, SMS reach, email reach and planned message count. A user reachable on both channels contributes two messages. Only message content is editable.
- Streamed content is provisional. Ignore stale generations. Require complete, validated content before approval. Check semantic fidelity separately from JSON validity, including invented discounts, coupons and free shipping.
- Validate edited and generated copy equally. Count NFC Unicode code points with Go as the authority. Enforce SMS 160 and subject 80 on templates and after single-pass `{{first_name}}` rendering for each reachable channel. Block approval on overflow. Never truncate silently.
- For scheduled campaigns, freeze the audience at approval and use the requested UTC instant as the earliest dispatch time. Preserve the schedule on replay even after that instant passes.
- Freeze approved content and eligible recipient-channel pairs at approval. Never add recipients later. Recheck current channel consent immediately before every attempt, including retries. On revocation, stop new sends and record `skipped_opted_out` without erasing any prior acceptance evidence.

## Delivery guarantees

- Enforce one logical delivery per (campaign_id, user_id, channel). Reuse the same Idempotency-Key and payload across provider retries. Test concurrent approvals, worker recovery and connection loss after acceptance. A timeout alone does not establish failure.
- Pace all attempts, including retries, across workers and campaigns at up to 100 per second per channel, without catch-up bursts. Measure actual requests at the provider, including after Redis recovery.
- Pause the affected channel across workers on 429, 502, 503, 504 or a transport failure before GotConn. Skip blocked channels during claim. Respect Retry-After in seconds or HTTP-date format. Otherwise double the pause from one second to 60 seconds per failed probe. Reset the counter on acceptance. Preserve the full job deadline in PostgreSQL. Redis state loss clears the shared pause and counter.
- Exclude service rejections from the three-attempt budget. A new service rejection at or after one hour from the first recorded attempt ends the job. Check this window only when recording the result. Count 408, 500, uncertain outcomes and interrupted attempts against the budget. Without a connection, return the unsent job without an attempt. It can wait indefinitely. Retrying 502 or 504 requires the provider to retain idempotency keys.
- Keep attempt counts, unique provider acceptances and unresolved outcomes distinguishable. Provider acceptance does not prove inbox delivery.

## Verification and delivery

- From the repository root, run `docker compose up` for local use or `docker compose up --build` after code changes. Run `make test` for Go tests, Vue tests, type checking and a frontend build. See README.md for the Docker-only equivalent.
- Apply schema changes through new versioned SQL migrations. Keep demo seeding repeatable without resetting consent or moving event timestamps. Run database tests only against the dedicated test database.
- Keep defaults keyless. Use synthetic data and local HTTP fixtures in tests. Select Claude automatically with a key unless Mock is explicitly selected. Never silently fall back to Mock. Keep ANTHROPIC_API_KEY out of tracked files and logs.
- Keep the default suite browser-free. Cover backend and frontend logic, integration with real PostgreSQL and Redis, deterministic AI evaluations, provider faults and API end-to-end behavior. Run the separate Docker-based Chromium suite with `make test-e2e` before delivery.
- Use independently derived expected audiences and provider observations. Separate mock results, live Claude evidence and the owner's manual review. Report only checks actually run. Identify unverified behavior and known limitations.
- Keep `make test` evaluations offline. Run paid Claude smoke cases only through the explicit `make eval-live` target. Report case IDs and fixed failure codes without raw provider responses or credentials.
- Keep setup and limitations in README.md, significant decisions and alternatives in DECISIONS.md, and working rules here. Update affected documents with behavior changes. The private review vault is optional local context and must stay out of Git.
- Use small meaningful commits. Preserve history without squash, history-rewriting rebase or force push. Preserve original AI session records through the last change, including tool purpose and applicable exports or sharing links. Mask secrets and personal data before inclusion in ai-sessions/. Document unavailable records and why. Never substitute summaries for original sessions.
