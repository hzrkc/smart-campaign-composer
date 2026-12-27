# Smart Campaign Composer

The Vue 3 composer turns a brief into a draft and previews its synthetic audience. The Go API validates targeting and personalized content. Approval stores a fixed delivery plan in PostgreSQL. One worker starts by default and sends to a private simulator. No external messages are sent.

Start with [local setup](#run-locally) and [tests](#test). See [technical decisions](DECISIONS.md) for trade-offs and [AI sessions](ai-sessions/README.md) for the development record.

## Run locally

Start Docker with Linux containers and Compose v2 or later. From the repository root, run

```sh
docker compose up
```

**Existing data** — Startup processes all due jobs in the project, including older approvals. Use `docker compose up --scale worker=0` to inspect the queue without processing it.

Open [the composer](http://127.0.0.1:8080). No `.env`, API key, host Go or Node installation is required. Set `APP_PORT` if port 8080 is busy. Only the frontend binds to the host, on loopback. The database password in Compose is for local development only.

The composer follows your system theme until you choose a mode using the moon or sun next to API status. The browser remembers your choice when local storage is available. Switching themes preserves the current brief and preview.

Use synthetic briefs. With an API key, generation sends the brief and city catalog to Anthropic and may incur charges unless you set `LLM_PROVIDER=mock` before startup.

1. Select **Try Turkish example**, then **Generate campaign**. The provider badge shows Mock or Claude once the stream starts.
2. Watch the read-only SMS, email subject and body fill in. The local API spaces Mock draft chunks by 350 ms. Once generation completes, check the targeting summary, channel counts and calculation time.
3. Edit a message. Try `{{coupon}}` to see a placeholder error, then replace it with `{{first_name}}`. Counters update immediately. The API checks the current copy against reachable recipients after 400 ms without edits.
4. **Refresh** repeats both reach and content checks. **Retry validation** checks the same copy again. Neither calls the model.
5. **Regenerate** uses the original brief. If you edited a message, confirm before replacing it or choose **Keep editing**. Failed regeneration restores the previous copy and repeats both checks. **Edit brief** lets you discard manual edits before changing the audience.
6. Choose **Approve campaign**, review all three messages and the audience. Leave **Send now** selected or choose **Schedule for later**. Check the local time zone and UTC preview before selecting **Confirm approval**. The dashboard opens and adds the campaign ID to the URL. **Back to editing** closes the review without writing anything.

7. Refresh the page or reopen its URL to resume tracking. Expand **Approved audience and messages** to check the original templates. Use **Create another campaign** to return to the composer.

In Mock mode, try `Berlin için hatırlatma gönder.` and generate again to see the city guidance.

Use `docker compose ps` to inspect the services. Rebuild after source changes with `docker compose up --build`. Stop with `docker compose down`. The PostgreSQL volume survives shutdown.

## Check service health

The API badge checks [readiness](http://127.0.0.1:8080/api/health) on load, every 10 seconds and on click. The API pings PostgreSQL and Redis in parallel with a shared one-second deadline. It returns HTTP 200 when both respond and 503 if either fails or times out.

Run `docker compose stop redis` and click the badge. Expect **API unavailable** with **Redis** and this HTTP 503 response from `GET /api/health`.

```json
{"status":"unavailable","checks":{"postgres":true,"redis":false}}
```

Run `docker compose start redis` and recheck. Both values should return to `true` with status `ok`. [GET /api/live](http://127.0.0.1:8080/api/live) reports HTTP 200 while the Go process responds, even during a dependency outage. Compose uses that endpoint to start the frontend. Initial startup still requires a successful PostgreSQL seed.

## Track a campaign

Bookmark `/?campaign=<id>` to return to an approval. The dashboard reads `GET /api/campaigns/{id}/progress` one second after each successful response during delivery. Before the scheduled start, the dashboard shows **Scheduled** and waits between 1 and 30 seconds based on the server's remaining time. The API includes `scheduled_at` for scheduled campaigns and a positive `starts_in_ms` only while they wait. A temporary failure preserves the last snapshot and slows polling. Both dashboard checks stop when all jobs finish. **Refresh** updates both on demand.

- Finished jobs include accepted, failed, opted out and unknown outcomes. A full bar means processing ended. A failed job or an uncertain outcome warrants review.
- **Accepted** counts worker confirmations. **Unique acceptances** counts keys accepted by the simulator. A lost response followed by an opt-out can leave a skipped job with a provider acceptance. Neither number proves delivery to a device.
- **Worker attempts** counts recorded attempts. **Provider requests** counts requests observed by the simulator, including replays. Connection failures can prevent an attempt from reaching it.
- [Delivery health](http://127.0.0.1:8080/api/delivery/health) returns HTTP 200 with independent worker, provider and Redis flags. The dashboard checks every five seconds. A worker heartbeat in PostgreSQL within 15 seconds means at least one worker recently polled. The provider check only probes its process.
- [Metrics](http://127.0.0.1:8080/api/metrics) returns project-wide JSON counts for campaigns, jobs, active jobs, attempts, pending retries, failures and unknown outcomes. The dashboard does not poll these totals.

## Inspect the demo audience

The one-shot `seed` service applies embedded SQL migrations and loads 3,000 synthetic users and 4,996 events. The API waits for a successful exit. A stopped seed container with exit code 0 is expected.

Run these commands while PostgreSQL is up. The second invocation of the seed leaves the original timestamp, events and any consent edits intact.

```sh
docker compose exec postgres psql -U composer -d composer -c "SELECT seeded_at, (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM user_events) AS events FROM seed_runs"
docker compose run --rm seed
docker compose exec postgres psql -U composer -d composer -c "SELECT id, first_name, city, sms_opt_in, email_opt_in, phone FROM users WHERE id <= 12 ORDER BY id"
```

Users 1–4 cover the four consent combinations. Users 5 and 6 bought after and before their cart events respectively. User 7 added an item 31 days before seeding and user 8 exactly 720 hours before seeding. User 9 has an older purchase, user 10 is in Ankara, user 11 has no events and user 12 opted in to SMS but has no phone. Use `seed_runs.seeded_at` as the reference time when checking these fixtures. They age naturally as the database persists.

## Preview an audience

The composer posts only the completed draft's segment to the read-only `POST /api/segments/preview` endpoint. To check a rule directly, run this in PowerShell.

```powershell
$rule = '{"city":"İstanbul","events":[{"type":"add_to_cart","operator":"exists","days":30},{"type":"purchase","operator":"not_exists","days":30}]}'
Invoke-RestMethod -Method Post -Uri http://127.0.0.1:8080/api/segments/preview -ContentType 'application/json; charset=utf-8' -Body $rule
```

- All conditions use AND. Provide a city, event conditions or both. City matching is exact and case-sensitive. A valid city with no matches returns zero counts.
- Use `view_product`, `add_to_cart` or `purchase`. Each allows one `exists` and one `not_exists` condition. The `days` field must be an integer from 1 through 365, inclusive. Invalid windows, contradictory conditions, unknown fields and duplicate keys return 400. The JSON body limit is 8 KiB.
- Each window includes both endpoints, from N × 24 hours ago through the server's `as_of` time in UTC, truncated to microseconds. Clients cannot set this timestamp. The sample excludes purchases anywhere in the period, including purchases before the cart event.
- The response includes a readable summary and four counts. Each user contributes once to `matched_users`. Channel reach requires consent and a nonblank destination. A missing phone or email excludes only that channel. `total_planned_messages` adds `sms_reachable` and `email_reachable`. An opaque `audience_revision` identifies the reviewed audience. No recipient details are returned. An unavailable audience counter returns 503. A valid rule with no matches returns 200.

At the seed timestamp the integration test expects 104 matches, 71 SMS recipients, 76 email recipients and 147 messages. The live endpoint uses the current time, so events on the lower boundary age out immediately. To test rejection, add `"age":25` to the rule. The API must reject the entire request.

## Validate content

`POST /api/content/validate` is read-only. Send an exact segment rule and three nonblank plain-text templates. Try this in PowerShell.

```powershell
$draft = @{
  segment = @{ city = 'Ankara' }
  sms = 'Merhaba {{first_name}} 👋'
  email_subject = 'Sepetini unutma'
  email_body = "Merhaba {{first_name}},`nSepetindeki ürünlere göz at."
}
$uri = 'http://127.0.0.1:8080/api/content/validate'
Invoke-RestMethod -Method Post -Uri $uri -ContentType 'application/json; charset=utf-8' -Body ($draft | ConvertTo-Json -Depth 6) | ConvertTo-Json -Depth 6
```

- SMS allows 160 Unicode code points and the subject allows 80 after NFC normalization. Spaces count. Both the template and every reachable recipient's rendered text must fit. Nothing is truncated. The email body has no separate character limit.
- The brief counter uses the same counting rule. `😀` counts as one, `👍🏽` as two and `👨‍👩‍👧‍👦` as seven. The Go API has final say. The 160 limit cannot predict real SMS segment counts or cost under GSM-7 or UCS-2 encoding.
- Only exact `{{first_name}}` tokens are supported. Each counts as 14 before substitution. Literal braces and unresolved tokens fail validation.
- In both templates and rendered text, CRLF (`\r\n`) and CR (`\r`) become LF (`\n`) before counting and validation. SMS and email body allow line breaks and count each as one character. The subject rejects all line breaks. All fields reject other control characters.
- HTTP 200 reports `valid`, per-channel `reachable` counts and summaries for `sms.message`, `email.subject` and `email.body`. A `template_error` skips rendering that field. Otherwise, `invalid_count` counts malformed renders. The remaining renders determine `max_rendered_length` and `overflow_count`. Empty channels have zero render metrics. Valid content can have zero reach. This check neither freezes an audience nor authorizes delivery.
- Try setting `$draft.sms = '{{coupon}}'` and repeating the request. Expect `valid: false` and `invalid_placeholder`. Invalid JSON, missing keys or an invalid segment return 400. The request limit is 64 KiB including an 8 KiB maximum for the segment (413). Use `application/json` (415 otherwise). An unavailable audience lookup returns 503.

## Approve a campaign

**Ready for approval** means the current copy and audience passed the preview checks. Check the targeting and offer yourself. Confirmation rechecks the audience and personalized content, then saves the campaign, rendered messages, destinations and pending jobs together.

`POST /api/campaigns/approve` takes the same JSON fields as validation plus `audience_revision` from the latest preview of the same segment. Send a fresh lowercase UUID in the `Idempotency-Key` header for each separate approval. The request limit is 65 KiB including the revision, with an 8 KiB segment limit.

Omit `scheduled_at` to send immediately. For a one-time schedule, include a future UTC timestamp such as `"scheduled_at": "2030-12-30T15:00:00Z"` (RFC 3339 with uppercase Z and up to six fractional digits). The scheduled time is the earliest dispatch time. Worker availability, rate limits and retries can delay delivery. The audience and personalized messages freeze at approval. Consent is checked again before every attempt.

| Result | What to do |
| --- | --- |
| 201 created or 200 replay | Keep the receipt with `campaign_id`, `approved_at`, the optional `scheduled_at` and the four approved counts. |
| 400 `invalid_request` | Check the required fields. For later delivery, convert local time to UTC and use the Z suffix. Null is invalid. |
| 422 `invalid_schedule` | The time must be later than the database approval timestamp. Choose a new time and confirm again with a fresh key. |
| 409 `audience_changed` | Select **Refresh audience**, check the updated preview and confirm again with a new key. Equal counts can hide a change. |
| 409 `idempotency_conflict` | The key was used for different input, including a changed or removed schedule. Check the original request before proceeding. |
| 422 `empty_audience` or `invalid_content` | Check reach and correct any content issues. No jobs were created. |
| 503, timeout or lost response | The transaction may have committed. Use **Retry approval** with the same key and body, even after the scheduled time. |

The editor locks during submission and while the outcome is unknown. The browser keeps the retry key and request in memory only. Stay on the page until the outcome is known. A new key can create another campaign with identical copy.

Approval uses `crypto.randomUUID()` for the idempotency key. Use a modern browser at the loopback URL above or HTTPS. If the browser cannot generate the key, approval stays locked and the editor explains why.

## Generate a draft

`POST /api/drafts/generate` accepts one JSON field, `brief`. Use up to 8 KiB of nonblank UTF-8 text in a request up to 16 KiB. The API streams a proposal without persisting a campaign or authorizing a send. An interrupted stream shows an error and leaves the audience unset.

| Configuration | Provider at startup |
| --- | --- |
| No override, no key | Mock |
| No override, `ANTHROPIC_API_KEY` supplied | Claude |
| `LLM_PROVIDER=mock` | Mock even with a key |
| `LLM_PROVIDER=claude` | Claude, requires a key |

Other provider values stop startup. Claude uses `ANTHROPIC_MODEL` or `claude-sonnet-4-6` by default. Choose a model supporting structured outputs and text streaming. Set variables in your shell or the ignored root `.env`, then run `docker compose up -d --build`. Keep keys out of logs, shared Compose output and source control.

**With a key and no override, generation sends the brief and city catalog to Anthropic and may incur charges.** Use synthetic briefs. Set `LLM_PROVIDER=mock` for offline demonstrations. A Claude error never triggers a Mock response.

For a keyless PowerShell check, run

```powershell
$uri = 'http://127.0.0.1:8080/api/drafts/generate'
$brief = "Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara %30 indirim hatırlatması gönder. Samimi ama kısa olsun."
$body = @{ brief = $brief } | ConvertTo-Json -Compress
(Invoke-WebRequest -Method Post -Uri $uri -ContentType 'application/json; charset=utf-8' -Body $body).Content
```

Mock supports the example above and simple reminders such as `IZMIR için hatırlatma gönder.` (resolved to `İzmir`). Try `Berlin için hatırlatma gönder.` for an unknown city. Other brief patterns request clarification. Mock is deterministic and cannot demonstrate Claude's language accuracy.

- Invalid requests return JSON before streaming (400, 413 or 415). After HTTP 200, read the SSE events through the terminal event. The example above prints the collected stream.
- `start` identifies the provider. Each `delta` contains provisional JSON text in `text`. Never use partial output for targeting or delivery.
- Only `complete` supplies a validated draft with `segment`, `sms`, `email_subject` and `email_body`. All three templates use NFC and LF line endings. Its JSON can be posted directly to `/api/content/validate`.
- `needs_clarification` signals ambiguous or unsupported input. `error` carries a fixed code for provider, validation or audience failures. A missing terminal event means the stream was interrupted. Discard partial output in all three cases.

## Mock delivery provider

Compose runs a private HTTP service at `http://mock-provider:8080`. It simulates acceptance only. It never contacts a carrier, reads pending jobs or sends a message. `GET /live` checks the process. The service is independent of `LLM_PROVIDER`.

`POST /messages` accepts up to 1 MiB of JSON. Send `channel` (`sms` or `email`), `destination` and rendered `body`. Include `subject` only for email, where it is required. Use NFC text, LF line endings and no placeholders. Provide one stable `Idempotency-Key` per delivery, using 1–128 ASCII letters, digits or `._:-`. A different payload under the same key returns 409, even after an initial 429 or 500.

Try the same synthetic request twice in PowerShell 7. With the defaults and a fresh key, expect 202 followed by 200 with the same `message_id`.

```powershell
$key = [guid]::NewGuid().ToString()
1..2 | ForEach-Object {
  docker compose exec -T mock-provider wget -S -O - --header 'Content-Type: application/json' --header "Idempotency-Key: $key" --post-data '{"channel":"sms","destination":"demo","body":"Merhaba"}' http://127.0.0.1:8080/messages
}
docker compose exec -T postgres psql -U composer -d composer -c "SELECT channel, received_at, outcome, message_id FROM mock_provider_attempts JOIN mock_provider_keys USING (key_hash) ORDER BY received_at DESC LIMIT 10"
```

Set `MOCK_PROVIDER_SCENARIO` in the shell or root `.env`, run `docker compose up -d mock-provider` and use a fresh key. `MOCK_PROVIDER_DELAY_MS` delays the response after the database commit (default 100, range 0–30000).

| Scenario | First request | Same payload and key |
| --- | --- | --- |
| `success` (default) | 202 accepted | 200 replay |
| `temporary` | 500 | 202, then 200 |
| `permanent` | 422 | 422 while this mode is active |
| `rate_seconds` | 429 with `Retry-After: 2` | 202, then 200 |
| `rate_date` | 429 with an HTTP-date two seconds ahead | 202, then 200 |
| `disconnect` | Accept and close before sending headers | 200 replay |

Count attempts in `mock_provider_attempts` and unique acceptances in `mock_provider_keys WHERE accepted_at IS NOT NULL`. A key can exist before acceptance. Invalid requests and rolled-back writes leave no observation. Database failures return 503. The simulator emits backoff instructions. It does not enforce a sending rate.

## Run delivery workers

To inspect pending jobs, start with zero workers. To try the flow with separate data in PowerShell, use a new project name and a free port.

```powershell
$env:APP_PORT = '18111'
$env:LLM_PROVIDER = 'mock'
docker compose -p worker-demo up -d --build --wait --scale worker=0
```

Approve a campaign at [the isolated composer](http://127.0.0.1:18111). Then run the following commands from the same shell. The dashboard should start updating as the two workers process the queue.

```powershell
docker compose -p worker-demo up -d --build --scale worker=2 worker
docker compose -p worker-demo exec -T postgres psql -U composer -d composer -c "SELECT status, count(*) FROM delivery_jobs GROUP BY status"
docker compose -p worker-demo exec -T postgres psql -U composer -d composer -c "SELECT outcome, count(*) FROM mock_provider_attempts GROUP BY outcome"
```

Repeat the counts until processing stops. Stop these workers with `docker compose -p worker-demo stop worker`. Use `docker compose -p worker-demo down` to stop the demo services. The project volume survives. Open a fresh shell to return to your usual port and model settings.

- All workers share one Redis permit per channel across campaigns, including retries. The next owner waits at least 10 ms before attempting a send. Redis errors pause dispatch. Throughput can be lower than 100 attempts per second per channel. Idle periods grant no extra capacity.
- Workers read live channel consent immediately before dispatch. Revoked consent produces `skipped_opted_out` without a new provider call. The destination and personalized text come from approval.
- A worker crash leaves a 15-second lease. Another worker can recover the job and reuse the same provider key. A replay and an initial acceptance both produce `accepted`.
- Workers skip busy or paused channels. HTTP 429, 502, 503 and 504 pause the affected channel across workers. A future `Retry-After` (seconds or HTTP-date) sets the shared pause up to 60 seconds. With a missing, invalid or expired header, consecutive failed probes pause for 1, 2, 4, 8, 16, 32 and then 60 seconds. Acceptance resets the counter. Redis state loss clears the pause and counter. Requests already in flight can still complete.
- These four service responses do not consume the three-attempt budget. A new service rejection at or after one hour from the first recorded attempt ends the job as `failed` or, with earlier uncertainty, `unknown`. The window is checked after the response. Even a longer provider deadline allows another probe. Safe retries after 502 or 504 depend on the provider retaining the idempotency key.
- HTTP 408, 500, other non-service 5xx responses, uncertain outcomes and attempts interrupted by a crash consume the three-attempt budget without pausing the channel. Other permanent 4xx responses stop retries.
- If the transport never obtains a connection, the worker logs `provider_unreachable`, pauses the channel and returns the unsent job without an attempt. A provider that stays unreachable can leave jobs waiting indefinitely, as can an ongoing Redis outage. Transport errors after connection acquisition remain uncertain.
- PostgreSQL stores the next eligible time in `available_at`. Per-job backoff doubles from one second based on all recorded authorizations, with less than 250 ms of jitter and a 60-second cap. A later valid `Retry-After` is honored in full even if the shared cooldown is shorter.
- An unresolved timeout remains `unknown` if retries run out. Definite failures end as `failed`. A valid receipt resolves a prior uncertain attempt. If consent is revoked, the job stops as `skipped_opted_out` and earlier attempt evidence remains available.
- `delivery_attempts` records authorizations and responses. Compare them with `mock_provider_attempts` to check what reached the simulator. An interrupted attempt can remain unknown even after a later attempt resolves the job.

### Check pacing at the provider

In the isolated demo, set `$env:MOCK_PROVIDER_SCENARIO = 'temporary'` before starting the provider to make each delivery fail once. Approve two campaigns. Run workers as above, optionally with `--scale worker=6`. Use `docker compose -p worker-demo stop redis` and `docker compose -p worker-demo start redis` while work is pending. Check the provider counts during the outage and again after recovery.

This PowerShell query measures all observed requests in that project, including retries and any direct provider probes. Use a fresh project for a worker-only measurement. Look for gaps of at least 10 ms and at most 100 arrivals per channel in each rolling second.

```powershell
docker compose -p worker-demo exec -T postgres psql -U composer -d composer -c "
WITH arrivals AS (
  SELECT channel,
         received_at - lag(received_at) OVER (PARTITION BY channel ORDER BY received_at) AS gap,
         count(*) OVER (PARTITION BY channel ORDER BY received_at
           RANGE BETWEEN INTERVAL '0.999999 seconds' PRECEDING AND CURRENT ROW) AS in_window
  FROM mock_provider_attempts
)
SELECT channel, count(*), min(gap), max(in_window) FROM arrivals GROUP BY channel"
```

## Test

With Make installed, run `make test`. The backend runs `go vet ./...` before the Go tests. Tests use dedicated PostgreSQL and Redis containers with temporary storage and a fresh schema per database setup test. The suite also runs Vue tests, TypeScript checks and the Vite build. Compose mounts [the shared Unicode cases](tests/fixtures/unicode.json) read-only in both test containers. No running application or browser image is required.

Claude adapter tests use a local Go `httptest` server for HTTP requests, streamed responses, authentication failures, throttling, server errors, interruptions, timeouts and cancellation. The test service receives no Anthropic credentials and makes no live Claude requests.

The [API end-to-end test](backend/internal/database/campaign_e2e_test.go) uses the HTTP router, PostgreSQL, Redis, the worker loop and an HTTP mock provider. A small, hand-checked audience exercises streaming, editing, validation, approval and progress. Another run rejects an invalid edit and a stale preview, then verifies frozen payloads, an opt-out and replay after lost responses against provider records.

On hosts without Make, run the same commands directly from the repository root.

```sh
docker compose up --build --attach backend-test --exit-code-from backend-test postgres-test redis-test backend-test
docker compose run --rm --build --no-deps frontend-test
```

### Continuous integration

The [GitHub Actions workflow](.github/workflows/ci.yml) runs two independent jobs on pushes and pull requests. Each uses a separate Ubuntu runner with read-only repository access. `make test` covers the backend and frontend. `make test-e2e` runs the Chromium suite. Both use Docker and run without API keys. CI never runs the paid `make eval-live` target.

### Browser tests (optional locally)

Run `make test-e2e` with Docker Compose v2.24.4 or newer. The first run downloads a separate Playwright image. The regular `make test` target never builds that image. No host browser, Node installation or API key is needed.

The [Chromium suite](tests/e2e/campaign.spec.js) runs the full application with Mock generation and synthetic delivery. It checks scheduling from Istanbul local time, reloads before and during dispatch, the approved edit and final channel totals, invalid placeholders, Unicode length boundaries, city clarification and regeneration. Chromium shares the frontend's network namespace to use loopback without publishing a port.

Reserve the Compose project name `smart-campaign-composer-e2e` for this target. It stops that project before and after each run and uses temporary database storage. Run one suite at a time. A failure saves a screenshot and trace under `tests/e2e/results/`, ignored by Git. The next browser run replaces these artifacts.

### Verification record

Local Docker verification passed `make test` (Go vet, backend tests with PostgreSQL and Redis, 125 frontend tests, type checking and build), Go `-race` and `make test-e2e` (4 Chromium scenarios). The scheduling scenario converts Istanbul local time to UTC, reloads while scheduled and follows automatic dispatch to completion. Tests use Mock and local HTTP fixtures. No paid Claude call was made.

The earlier clean-clone check at `3cbe67d` started without a root `.env` or Anthropic key and seeded 3,000 users and 4,996 events. With workers stopped, the Turkish example queued 140 jobs. After two workers started, the simulator recorded 68 SMS and 72 email requests with 140 distinct acceptance IDs. This is a fresh-seed observation. Relative time windows change as the seed ages.

In separate Compose projects, an external HTTP service returned 503 without Retry-After, then forwarded requests to the healthy simulator. Only the worker image changed between runs. The table shows observed rejections during the outage and unique provider acceptances after recovery. Counts depend on timing and worker concurrency.

| Jobs / workers | Outage | `ec5dfac` rejections → acceptances | Updated worker rejections → acceptances |
| --- | --- | --- | --- |
| 3 / 1 | 20 s | 9 → 0 | 10 → 3 |
| 849 / 1 | 35 s | 1,358 → 849 | 12 → 849 |
| 849 / 4 | 35 s | 2,547 → 0 | 12 → 849 |

In a separate 40-second provider shutdown, the original worker ended all three jobs as unknown. The updated worker retained zero attempts during the shutdown and completed all three jobs after restart. No operator requeue was used.

## Evaluate generated campaigns

`make test` runs all 14 [synthetic cases](backend/internal/evaluation/cases.json) offline. Eight use Mock and six replay hand-written provider responses through the generation service. The cases check targeting, matching seed users, clarification, template and recipient validation, and commercial claims. Offer checks cover Turkish thousands separators, half-price wording, multi-buy offers and common invented deadlines. They run only in evaluations. To see individual results without a host Go installation, run

```sh
docker compose run --rm --build backend-test go test -count=1 -v ./internal/database -run TestCampaignEvaluations
```

**Optional paid smoke test.** Set `ANTHROPIC_API_KEY` in your shell or ignored root `.env`, then run `make eval-live`. This Docker target explicitly selects Claude even when the application uses `LLM_PROVIDER=mock`. It sends up to six synthetic briefs and the test city catalog to Claude. It uses `ANTHROPIC_MODEL` or the default model. A missing key stops the run. No application or host Go installation is needed.

The console report includes UTC time, model, prompt hash, case names, failed checks and totals. A failed check returns a nonzero exit status. Infrastructure failures stop the smoke run early. A case such as `replay/cart-coupon` describes a test input source. Only `claude/` cases measure live model output.

Offer checks are heuristics. `sms.unexpected_amount` flags an unauthorized amount, `missing_percent` flags an omitted percentage and `email_body.review_offer` calls for human review. Review flags fail the evaluation. These checks do not change the generation endpoint or authorize delivery. See [evaluation decisions](DECISIONS.md#evaluating-campaign-proposals).

## Architecture and limitations

Vite serves the Vue UI and proxies `/api` to Go. Drafts stream over SSE. Approval writes the campaign, personalized payloads and jobs in one PostgreSQL transaction. Workers claim jobs in PostgreSQL, acquire a shared Redis permit per channel, recheck consent and call the local HTTP simulator. The dashboard compares job states with the simulator's own request and acceptance records.

- **Local demo** — Use synthetic data only. There is no authentication. Anyone with access to the app and a campaign ID can read approved templates and aggregate progress. Drafts and edits clear on reload. Save the approved URL because there is no campaign list.
- **Model evidence** — Verification used Mock, recorded test fixtures and a local Claude HTTP simulator. No live Claude result is claimed. A marketer must still check the targeting and offer before approval.
- **Delivery** — An opt-out or Redis outage cannot retract an already authorized request. Pacing relies on direct communication with the local simulator. Readiness checks connectivity and acceptance does not establish inbox delivery.
- **Scope** — Cancellation, rescheduling, recurring campaigns, A/B variants and per-recipient language selection are outside this submission.
