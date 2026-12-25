# DeskPilot

A Go backend that handles customer support messages for an online shop. It reads each message, asks an AI model for a suggestion, checks the shop's policy, and then refunds, cancels, changes an address, replies, or asks a person.

The AI only suggests. Go code makes the final decision.

**Built with:** Go, PostgreSQL and Docker Compose.

## Architecture

The API saves each message and answers at once. Five background workers process the messages, so a slow model never blocks a request.

```mermaid
flowchart TB
    client["Clients<br/>message sender, replay command, support reviewer"]

    subgraph api["DeskPilot API (one Go process)"]
        handler["handler<br/>HTTP endpoints"]
        worker["worker<br/>5 workers"]
        service["service<br/>intent and policy rules"]
        repository["repository<br/>queue and order reservations"]
        aiClient["ai<br/>model client"]
        shopClient["shop<br/>shop client"]
    end

    db[("PostgreSQL")]

    subgraph sim["Simulator (starter kit, unmodified)"]
        model["AI model<br/>/v1/decide"]
        shop["Shop<br/>/v1/execute and /v1/ledger"]
    end

    client -->|"send, view, approve or reject"| handler
    handler -->|"save and read"| repository
    handler -->|"review"| service
    worker -->|"claim next message"| repository
    worker -->|"process"| service
    service --> repository
    service --> aiClient
    service --> shopClient
    repository --> db
    aiClient --> model
    shopClient --> shop
```

## Use cases

```mermaid
flowchart LR
    customer(["Customer<br/>(through a client)"])
    reviewer(["Support reviewer"])
    operator(["Operator"])

    subgraph system["DeskPilot"]
        send(("Send a<br/>message"))
        view(("View messages<br/>and results"))
        approve(("Approve a<br/>message"))
        reject(("Reject a<br/>message"))
        stats(("Check AI<br/>statistics"))
        suggest(("Get AI<br/>suggestion"))
        policy(("Check<br/>policy"))
        act(("Refund, cancel or<br/>change address"))
    end

    model(["AI model"])
    shop(["Shop"])

    customer --- send
    reviewer --- view
    reviewer --- approve
    reviewer --- reject
    operator --- stats
    send -.->|"includes"| suggest
    send -.->|"includes"| policy
    approve -.->|"includes"| policy
    policy -.->|"if allowed"| act
    suggest --- model
    act --- shop
```

## Policy rules

| Action | Allowed when |
| --- | --- |
| Refund | The order was delivered in the last 14 days, and the amount fits the remaining balance. |
| Cancel or change address | The order is still `processing`. |
| Any action | The order belongs to the sender, and the request is not a duplicate. |

Unclear messages, legal threats, prompt injection and refunds of 5,000 BDT or more go to a person. [DECISIONS.md](DECISIONS.md) explains the main design choices.

## Run

You need Docker with Compose v2. No API key is needed.

```sh
docker compose up --build -d --wait
docker compose exec -T api /replay
docker compose cp api:/app/results.json ./results.json
```

The API runs at `http://localhost:3000`. The replay command sends the full inbox and writes `results.json`. If port 5432 is busy, change the database port in `docker-compose.yml` to `"127.0.0.1:5433:5432"`.

To start again with an empty database, run `docker compose down -v`. This deletes the saved data.

## API

| Method and path | Purpose |
| --- | --- |
| `POST /messages` | Save a message. Returns 202, or 200 if it was already received. |
| `GET /messages` | List messages. Supports `status`, `page` and `limit`. |
| `GET /messages/{id}` | Show one message with its checks, outcome and reason. |
| `POST /messages/{id}/approve` | Approve a message in review. The policy is checked again. |
| `POST /messages/{id}/reject` | Reject a message in review. |
| `GET /ai/stats` | Show decision counts, model calls, tokens, latency and failure rate. |

If a message in review has no proposed action, the approve request must include one:

```json
{"action": "refund", "order_id": "DP-1315", "amount_bdt": 1500}
```

`/ai/stats` also reports a **disagreement rate**: how often a valid model answer contradicts a clear customer request. A rise is an early warning that the model is getting worse, even when its calls succeed.

## Known limits

- There is no login, so run this demo only on a trusted machine.
- The supplied shop API has no field for a new address. DeskPilot records the address change, and the new address stays in the original message.
- If the shop's result stays unknown, the message becomes `uncertain` and a person must check the shop's ledger.

## Tests

```sh
go test -race ./...
```

To include the PostgreSQL integration test, start the database and set its address:

```sh
docker compose up -d --wait db
TEST_DATABASE_URL='postgres://deskpilot:deskpilot@127.0.0.1:5432/deskpilot?sslmode=disable' go test -race -count=1 ./...
```
