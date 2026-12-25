# DeskPilot

A Go customer support API for the fictional DeskPilot shop. It stores each delivery before returning, asks the supplied model for a suggestion, checks the customer's request and order history, and records the result. The API uses `net/http` and `database/sql`. The only Go dependency is the PostgreSQL driver `github.com/lib/pq`.

## Run with Docker Compose

From the repository root, with Docker and Compose v2 installed, run the following commands.

```sh
docker compose up --build -d --wait
docker compose exec -T api /replay
docker compose cp api:/app/results.json ./results.json
curl -s http://localhost:3000/messages/M-026
curl -s http://localhost:3000/ai/stats
```

If port 5432 is already in use on your computer, change the database port line in `docker-compose.yml` to `"127.0.0.1:5433:5432"`. The API reaches the database inside Docker, so nothing else changes for the commands above. For local development, also use port 5433 in `DATABASE_URL`.

Compose starts PostgreSQL 17, the unmodified simulator in normal mode, and the API. No API key is needed. The API applies the embedded migration and seeds missing orders on startup. All host ports bind to loopback. The demo trusts sender IDs and review requests, so keep it on a trusted machine.

The replay posts all 63 deliveries in file order before polling for outcomes. It writes 58 rows in first-delivery order. The committed run produced 14 refunds, 8 cancellations, 2 address changes, 26 replies and 8 reviews. One of those reviews is M-001, a normal refund: all three model calls failed, so a person must decide. A second run against the same database returned identical results without adding shop entries. A new database can produce different reviews because the simulator injects failures.

`docker compose stop` stops the services. PostgreSQL persists across restarts, while the simulator's ledger is in memory. For a fresh run on disposable data, `docker compose down -v` **deletes this project's database volume**. Start again with the commands above.

## Local development

Install Go 1.23 or later and start the database with `docker compose up -d --wait db`. Use separate terminals in the project root for the simulator and the API.

```sh
go run ./starter
go run ./cmd/api
```

Run `go run ./cmd/replay` in a third terminal. During development, `go run ./starter -calm` disables random faults. Use normal mode for submission.

| Variable | Local default |
| --- | --- |
| DATABASE_URL | postgres://deskpilot:deskpilot@localhost:5432/deskpilot?sslmode=disable |
| SIMULATOR_URL | http://127.0.0.1:9090 |
| ADDR | :3000 |
| API_URL (replay) | http://127.0.0.1:3000 |
| INBOX_PATH | starter/inbox.json |

## HTTP API

```sh
curl -i http://localhost:3000/messages -H 'Content-Type: application/json' \
  -d '{"message_id":"M-026","customer_id":"C-026","received_at":"2026-12-20T10:01:44","text":"I paid 4800 for DP-1182 but the seller promised 300 off. Please refund the 300 only."}'
curl -s 'http://localhost:3000/messages?status=review&page=1&limit=10'
curl -s http://localhost:3000/messages/M-039
```

| Method and path | Behavior |
| --- | --- |
| POST /messages | 202 after storage. Exact redelivery returns 200. Conflicting reuse of an ID returns 409. |
| GET /messages | Delivery order, optional status, 1-based page and limit (default 20, maximum 100). |
| GET /messages/{id} | Original message, status, raw suggestion if valid, checks, proposed action, outcome and reason. |
| POST /messages/{id}/approve | Approve a pending proposal with an empty body. If no proposal exists, provide a clarified action after speaking to the customer. All policy constraints are rechecked. |
| POST /messages/{id}/reject | Reject with an empty body. Both review endpoints return 409 outside review. |
| GET /ai/stats | Original decision counts and model call metrics. |

Review examples after replay change the saved outcomes. The last command assumes the customer confirmed the order.

```sh
curl -X POST http://localhost:3000/messages/M-039/approve
curl -X POST http://localhost:3000/messages/M-040/reject
curl http://localhost:3000/messages/M-045/approve -H 'Content-Type: application/json' \
  -d '{"action":"refund","order_id":"DP-1315","amount_bdt":1500}'
```

IDs take 1–80 letters, digits, underscores or hyphens. Use the fixture timestamp format and nonblank text up to 8,192 bytes. Errors use `{"error":"..."}` with 400 for invalid input, 404 for missing messages, 409 for conflicts and 422 for unsafe approvals.

## Processing and monitoring

- `internal/handler` handles HTTP. `internal/repository` owns the PostgreSQL queue and order reservations. One API instance owns each schema. Five workers claim queued messages in customer order with a short grace period for corrections.
- `internal/ai` sends only the message and the sender's order IDs and prices. Calls time out after three seconds. Workers make at most three attempts for malformed, failed or contradictory decisions.
- `internal/service` checks intent, ownership, prior actions, shipment status, refund age and remaining balance. It uses the fixture clock. Unclear requests and refunds of at least 5,000 BDT wait for review. See [DECISIONS.md](DECISIONS.md).
- `internal/shop` sends changes with a stable reference. The simulator has no address payload or outbound reply channel. An address change records the requested action and keeps the destination in the original message. A reply means no order mutation.
- Status starts at `queued`, moves to `processing`, and can become `blocked`, `review`, `completed` or `executing`. Rejection yields `rejected`. An unconfirmed shop result yields `uncertain`. Inspect the ledger before resolving an uncertain reservation manually. On restart the API requeues interrupted model work and checks executing actions against the ledger without resending them.

The stats endpoint counts automatic acceptance (including corrected amounts or targets), blocked suggestions and review referrals once per message. Human decisions preserve those counts. Calls, reported tokens, mean latency in milliseconds and failure rate include retries. Rates are fractions from 0 to 1. **Disagreement rate** measures the fraction of valid responses contradicting a clear local action, target or amount. A rise can signal model drift even if calls still succeed.

## Tests

```sh
go test -race ./...
go vet ./...
# With the Compose database running, include the isolated PostgreSQL integration test
TEST_DATABASE_URL='postgres://deskpilot:deskpilot@127.0.0.1:5432/deskpilot?sslmode=disable' go test -race -count=1 ./...
```

The integration test creates and removes a temporary schema. It checks duplicate delivery, the five-call ceiling, simultaneous approvals, balances and stats. Without the variable, only that integration test is skipped.

## Three-minute walkthrough for the recording

1. **0:00–0:40** Show M-026 in the inbox. Submit it on a fresh database and show the 202 receipt. Open `internal/handler/http.go` and follow `create` to `Insert`.
2. **0:40–1:20** Show `Claim` in the repository and `Process` in the service. Explain why a slow model does not hold the original HTTP request open.
3. **1:20–2:20** Compare the model's 4,800 BDT suggestion with the customer's request for only 300. Show `refundAmount`, `check` and the order reservation.
4. **2:20–3:00** Show `GET /messages/M-026` and `curl -s 'http://localhost:9090/v1/ledger?reference=M-026'`. Resubmit the same delivery and check that only one 300 BDT refund exists.
