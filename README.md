# URL Shortener

A lightweight, production-structured URL shortener written in Go. It creates short numeric codes backed by PostgreSQL, serves low-latency HTTP 302 redirects using a Redis cache-aside layer, and runs as a multi-container stack with Docker Compose.

## Tech Stack

- **Language & HTTP server:** Go (`net/http` standard library router & graceful shutdown)
- **Primary database:** PostgreSQL 16 (`pgx/v5` driver via `database/sql`)
- **Cache:** Redis 7 (`go-redis/v9`)
- **Containers:** Multi-stage `Dockerfile` (Alpine non-root runtime) + `docker-compose.yml`

## Quick Start

1. Create your local environment file from the example:
   ```bash
   cp .env.example .env
   ```

2. Build and start the app, PostgreSQL, and Redis:
   ```bash
   docker compose up --build
   ```
   Database migrations in `migrations/` are embedded into the Go binary and run automatically on startup after Postgres passes its healthcheck.

3. To stop containers while keeping Postgres data:
   ```bash
   docker compose down
   ```

## API Examples

### Health Check
```bash
curl -i http://localhost:8080/health
```
```http
HTTP/1.1 200 OK
Content-Type: application/json

{"status":"ok"}
```

### Shorten a URL
```bash
curl -s -X POST http://localhost:8080/shorten \
  -H "Content-Type: application/json" \
  -d '{"url":"https://example.com"}'
```
```json
{"code":"1"}
```

### Redirect
```bash
curl -i http://localhost:8080/1
```
```http
HTTP/1.1 302 Found
Location: https://example.com
```

<!-- ## Load Test (Cached Redirects)

Tested locally with `hey` against the Docker Compose stack (5,000 requests, 50 concurrent workers, `-disable-redirects` to measure the redirect service directly):

```bash
hey -n 5000 -c 50 -disable-redirects http://localhost:8080/1
```

Observed results:
- **Throughput:** `15,248.01 req/s` (all `5,000` responses returned `302 Found` in `0.3279s`)
- **Latency:** Average `2.9ms` | p50 `1.8ms` | p95 `4.7ms` | p99 `29.7ms` -->

<!-- ## Design Decisions

- **Why PostgreSQL:** URL mappings are structured, durable data where uniqueness (`UNIQUE` constraint on `code`) and atomic sequence ID generation (`nextval`) prevent collisions without retry loops.
- **Why Cache-Aside (Redis):** Redirects are read-heavy. Checking Redis first keeps hot redirects in memory (~1-2ms) while lazily populating only URLs that are actually visited. If Redis is down or times out (`1s` context deadline), the handler logs the failure and falls back to PostgreSQL so redirects stay available.
- **Why Interfaces for `URLStore` and `URLCache`:** Defining `store.URLStore` and `cache.URLCache` decouples HTTP handlers from Postgres and Redis, making it straightforward to swap implementations or inject mocks in tests. -->

<!-- ## How I'd Scale This

- **DB indexes:** The `urls.code` column has a `UNIQUE` constraint (backed by a B-tree index) for `O(log N)` lookups.
- **Read replicas:** Route `GET /{code}` cache misses to Postgres read replicas while keeping `POST /shorten` writes on the primary.
- **Horizontal scaling:** The Go server is stateless, so multiple `app` replicas can run behind a load balancer (e.g., Nginx or an ALB).
- **Bigger cache / Redis Cluster:** Increase Redis memory with an `allkeys-lru` eviction policy or shard keys across a Redis Cluster to keep the working set in RAM.
- **Async queue for analytics:** Push click events to a message queue (e.g., Kafka, RabbitMQ, or Redis Streams) so redirect latency is never slowed down by analytics writes. -->

<!-- ## Future Work

- Click analytics (async click counting and referrer/timestamp tracking)
- Per-IP rate limiting on `POST /shorten` using Redis -->
---

## License

This project is licensed under the [MIT License](LICENSE).
