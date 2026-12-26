# Smart Campaign Composer

The local workspace runs a Vue 3 brief editor, a Go health endpoint, PostgreSQL and Redis. It includes a synthetic audience for testing campaign rules.

## Run locally

Start Docker with Linux containers and Compose v2 or later. From the repository root, run

```sh
docker compose up
```

Open [the composer](http://127.0.0.1:8080). No `.env`, API key, host Go or Node installation is required. Set `APP_PORT` if port 8080 is busy. Only the frontend binds to the host, on loopback. The database password in Compose is for local development only.

Select **Try Turkish example**, replace the brief with **Çağrı** and check that the counter reads 5.

Use `docker compose ps` to inspect the services. Rebuild after source changes with `docker compose up --build`. Stop with `docker compose down`. The PostgreSQL volume survives shutdown.

## Check service health

The API badge checks [readiness](http://127.0.0.1:8080/api/health) on load, every 10 seconds and on click. The API pings PostgreSQL and Redis in parallel with a shared one-second deadline. It returns HTTP 200 when both respond and 503 if either fails or times out.

Run `docker compose stop redis` and click the badge. Expect **API unavailable** with **Redis** and this HTTP 503 response from `GET /api/health`.

```json
{"status":"unavailable","checks":{"postgres":true,"redis":false}}
```

Run `docker compose start redis` and recheck. Both values should return to `true` with status `ok`. [GET /api/live](http://127.0.0.1:8080/api/live) reports HTTP 200 while the Go process responds, even during a dependency outage. Compose uses that endpoint to start the frontend. Initial startup still requires a successful PostgreSQL seed.

## Inspect the demo audience

The one-shot `seed` service applies embedded SQL migrations and loads 3,000 synthetic users and 4,996 events. The API waits for a successful exit. A stopped seed container with exit code 0 is expected.

Run these commands while PostgreSQL is up. The second invocation of the seed leaves the original timestamp, events and any consent edits intact.

```sh
docker compose exec postgres psql -U composer -d composer -c "SELECT seeded_at, (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM user_events) AS events FROM seed_runs"
docker compose run --rm seed
docker compose exec postgres psql -U composer -d composer -c "SELECT id, first_name, city, sms_opt_in, email_opt_in, phone FROM users WHERE id <= 12 ORDER BY id"
```

Users 1–4 cover the four consent combinations. Users 5 and 6 bought after and before their cart events respectively. User 7 added an item 31 days before seeding and user 8 exactly 720 hours before seeding. User 9 has an older purchase, user 10 is in Ankara, user 11 has no events and user 12 opted in to SMS but has no phone. Use `seed_runs.seeded_at` as the reference time when checking these fixtures. They age naturally as the database persists.

## Test

With Make installed, run `make test`. Go tests use dedicated PostgreSQL and Redis containers with temporary storage and a fresh schema per database setup test. The suite also runs Vue component tests, TypeScript checks and the Vite build. It needs neither a running application nor a browser image.

On hosts without Make, run the same commands directly from the repository root.

```sh
docker compose up --build --attach backend-test --exit-code-from backend-test postgres-test redis-test backend-test
docker compose run --rm --build --no-deps frontend-test
```

## Architecture and limitations

Vite serves the development UI and forwards `/api` to the Go service on the private Compose network. Readiness checks connectivity only. They do not verify campaign data or delivery behavior.

The brief stays in memory and clears on reload. Segment evaluation, model calls, approvals, worker, mock delivery and tracking are still pending. The database contains only audience data and setup metadata. See [technical decisions](DECISIONS.md) for the planned boundaries.
