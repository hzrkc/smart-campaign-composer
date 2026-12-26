# Smart Campaign Composer

The M1 scaffold runs a Vue 3 brief editor, a Go health endpoint, PostgreSQL and Redis. You can load a Turkish sample, edit it locally and check the API connection.

## Run locally

Start Docker with Linux containers and Compose v2 or later. From the repository root, run

```sh
docker compose up
```

Open [the composer](http://127.0.0.1:8080). No `.env`, API key, host Go or Node installation is required. Set `APP_PORT` if port 8080 is busy. Only the frontend binds to the host, on loopback. The database password in Compose is for local development only.

Select **Try Turkish example**, replace the brief with **Çağrı** and check that the counter reads 5. The API badge checks [GET /api/health](http://127.0.0.1:8080/api/health) on load and on click. A healthy response is `{"status":"ok"}`.

Use `docker compose ps` to inspect the services. Rebuild after source changes with `docker compose up --build`. Stop with `docker compose down`. The PostgreSQL volume survives shutdown.

## Test

With Make installed, run `make test`. Go tests, Vue component tests, TypeScript checks and the Vite build run in containers. The suite does not require a running application or a browser image.

On hosts without Make, run the same commands directly from the repository root.

```sh
docker compose run --rm --build --no-deps backend-test
docker compose run --rm --build --no-deps frontend-test
```

## Architecture and limitations

Vite serves the development UI and forwards `/api` to the Go service on the private Compose network. The health endpoint reports process liveness. PostgreSQL and Redis have independent container health checks. The API does not use them yet.

The brief stays in memory and clears on reload. This milestone has no seed data, segment evaluation, model calls, approvals, worker, mock delivery or tracking. The tests cover the current scaffold only. See [technical decisions](DECISIONS.md) for the planned boundaries.
