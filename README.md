# robinhood-gold-card-api

A minimal Go HTTP service that exposes the Robinhood Gold Card credit card API — balance and transactions — over a few simple endpoints.

> The API endpoints, authentication flow, and request/response structure were discovered by reverse engineering the Robinhood iOS app using a MITM proxy.

## Run

```bash
go run main.go
# PORT=9000 go run main.go  # optional, defaults to 8080
```

Docker:

```bash
docker build -t robinhood-gold-card-api .
docker run --rm -p 8080:8080 robinhood-gold-card-api
```

Or use the included [`docker-compose.yml`](docker-compose.yml) (maps host port `7342` to the container's `8080`).

## Endpoints

### `GET /health`

Liveness/readiness probe. No auth, no request body, no upstream calls — returns `200` as long as the process is serving:

```json
{ "status": "ok" }
```

### Authenticated endpoints

`POST /balance` and `POST /transactions` accept a JSON body. All fields in the **Credentials** section are required — they are sent with every request and never persisted by the server.

### Credentials (all authenticated endpoints)

| Field | Type | Description |
|---|---|---|
| `username` | string | Robinhood account email |
| `password` | string | Robinhood account password |
| `device_token` | string | Device token registered with Robinhood |
| `client_id` | string | OAuth client ID for the credit card app |
| `credit_customer_id` | string | Credit customer ID for your account |

---

### `POST /balance`

Returns the current statement balance.

```bash
curl -s http://localhost:8080/balance -H 'Content-Type: application/json' -d '{
  "username": "you@example.com",
  "password": "***",
  "device_token": "...",
  "client_id": "...",
  "credit_customer_id": "..."
}'
```

**Response**
```json
{ "balance": 148.09 }
```

---

### `POST /transactions`

Returns transactions up to the requested limit. Filtering by `status`/`visibility` is left to the caller.

**Additional fields**

| Field | Type | Default | Description |
|---|---|---|---|
| `limit` | int | `50` | Number of transactions to fetch |
| `sort_field` | string | `"TIME"` | Field to sort by |
| `sort_ascending` | bool | `false` | Sort direction |

**Response**
```json
[
  {
    "date": "2026-03-13",
    "description": "ANTHROPIC ANTHROPIC.COM CA",
    "amount": 5.53,
    "type": "withdrawal",
    "status": "POSTED",
    "visibility": "VISIBLE"
  }
]
```

## Errors

All failures return a JSON object with an `error` key:

```json
{ "error": "missing username" }
```

| Status | Meaning |
|---|---|
| `400` | Invalid or incomplete request body |
| `502` | Upstream Robinhood API failure (login or query failed) |
| `500` | Unexpected internal error (panics are recovered) |

## Configuration

| Env var | Default | Description |
|---|---|---|
| `PORT` | `8080` | Port to listen on |
| `TZ` | — | Timezone for transaction dates, e.g. `America/Los_Angeles`. The tzdata database is embedded in the binary, so this works even in the scratch-based Docker image. |

## Security notes

- **Stateless**: no credentials, tokens, or transactions are written to disk.
- Every request carries its own Robinhood credentials in the body. The only thing the server keeps is a short-lived Robinhood session token, cached in memory per username to avoid re-login on every call; it is invalidated automatically on a `401` from Robinhood.

## License

[MIT](LICENSE)