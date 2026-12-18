<div align="center">

<img src="banner.png" alt="Robinhood Gold Card API — a teal mascot peeking over a glowing black credit card with gold accents on a dark dotted grid" width="100%">

# Robinhood Gold Card API

**A minimal, stateless Go service that turns the Robinhood Gold Card's private credit-card API into a clean JSON HTTP interface — balance, transactions, health.**

[![Publish to GHCR](https://github.com/rajkumaar23/robinhood-gold-card-api/actions/workflows/publish.yml/badge.svg)](https://github.com/rajkumaar23/robinhood-gold-card-api/actions/workflows/publish.yml)
![Go 1.22](https://img.shields.io/badge/Go-1.22-00ADD8?logo=go&logoColor=white)
![Platforms](https://img.shields.io/badge/platforms-amd64%20%26%20arm64-2496ED?logo=docker&logoColor=white)
![Runtime](https://img.shields.io/badge/image-scratch-181717?logo=docker&logoColor=white)
![License: MIT](https://img.shields.io/badge/License-MIT-F5A623.svg)

</div>

> [!IMPORTANT]
> **Unofficial — reverse-engineered.** The endpoints, authentication flow, and request/response structures were discovered by MITM-proxying the Robinhood iOS app. This project is not affiliated with, endorsed by, or supported by Robinhood. It runs entirely on your own infrastructure with your own credentials.

---

## Why?

Robinhood exposes no public API for the Gold Card credit account. This service replays the mobile app's own calls — `auth/login` plus a GraphQL `creditAccount` / `transactionSearch` query — and re-exposes them as three boring, predictable HTTP endpoints you can point any script, dashboard, or monitor at.

- **One file, one dependency.** A single `main.go`; the only module is `golang-jwt/jwt/v5`, used solely to read a token's `exp` claim.
- **Scratch-based image.** The runtime container is [`scratch`](Dockerfile) — CA certs and one static binary. No shell, no package manager, no patch surface.
- **Stateless.** Nothing is written to disk. Credentials ride in each request; the server keeps only a short-lived session token in memory.
- **Multi-arch.** `linux/amd64` and `linux/arm64` are published to GHCR on every push to `main` and every `v*` tag.

## How it works

```mermaid
sequenceDiagram
    participant C as Client
    participant S as robinhood-gold-card-api
    participant RH as api.robinhood.com

    C->>S: POST /balance (credentials in body)
    S->>S: session token cached for this username?
    alt cache miss or expired
        S->>RH: POST /creditcard/auth/login
        RH-->>S: access_token (+ exp claim)
    end
    S->>RH: POST /creditcard/graphql (Bearer token)
    RH-->>S: balances.currentMicro
    S-->>C: { "balance": 148.09 }
```

Every request runs through the same middleware chain: **request logging → panic recovery → CORS** (CORS wraps only the two data routes; `/health` skips it).

## Quick start

### Prerequisites

- Go 1.22+ to run from source, or Docker for the image
- A Robinhood Gold Card account and the five credentials listed [below](#credentials-all-authenticated-endpoints)

### From source

```bash
git clone https://github.com/rajkumaar23/robinhood-gold-card-api.git
cd robinhood-gold-card-api
go run main.go
# → robinhood-api listening on :8080
```

### With Docker

```bash
docker build -t robinhood-gold-card-api .
docker run --rm -p 8080:8080 robinhood-gold-card-api
```

### With Docker Compose

```bash
docker compose up -d    # maps host 7342 → container 8080
```

### Prebuilt image

```bash
docker pull ghcr.io/rajkumaar23/robinhood-gold-card-api:main
```

## API reference

All endpoints speak plain JSON over HTTP. The two data routes require your credentials on **every** call.

| Method | Path | Auth | Purpose |
|---|---|---|---|
| `GET` | `/health` | — | Liveness probe; always `200` while the process serves |
| `POST` | `/balance` | credentials | Current statement balance |
| `POST` | `/transactions` | credentials | Recent transactions, sorted and limited as requested |

### Credentials (all authenticated endpoints)

| Field | Type | Description |
|---|---|---|
| `username` | string | Robinhood account email |
| `password` | string | Robinhood account password |
| `device_token` | string | Device token registered with Robinhood |
| `client_id` | string | OAuth client ID for the credit card app |
| `credit_customer_id` | string | Credit customer ID for your account |

---

### `GET /health`

No auth, no request body, no upstream calls — returns `200` as long as the process is serving. Made for liveness/readiness probes and uptime monitors.

```bash
curl -s http://localhost:8080/health
# { "status": "ok" }
```

---

### `POST /balance`

Returns the current statement balance in dollars.

```bash
curl -s http://localhost:8080/balance \
  -H 'Content-Type: application/json' \
  -d '{
    "username": "you@example.com",
    "password": "***",
    "device_token": "***",
    "client_id": "...",
    "credit_customer_id": "..."
  }'
```

```json
{ "balance": 148.09 }
```

---

### `POST /transactions`

Returns transactions up to the requested limit, newest first by default. Filtering by `status`/`visibility` is left to the caller.

**Additional fields**

| Field | Type | Default | Description |
|---|---|---|---|
| `limit` | int | `50` | Number of transactions to fetch |
| `sort_field` | string | `"TIME"` | Field to sort by |
| `sort_ascending` | bool | `false` | Sort direction |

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

`description` is assembled from the merchant's raw name, locality, and subdivision. `type` is `withdrawal` for outbound flows, `deposit` otherwise.

---

### Errors

All failures return a JSON object with an `error` key:

```json
{ "error": "missing username" }
```

| Status | Meaning |
|---|---|
| `400` | Invalid or incomplete request body |
| `502` | Upstream Robinhood API failure (login or query failed) |
| `500` | Unexpected internal error (panics are recovered, never crash the process) |

## Configuration

Everything is configured through environment variables — there are no config files, CLI flags, or mounted volumes.

| Variable | Default | Purpose |
|---|---|---|
| `PORT` | `8080` | Port the HTTP server binds to |
| `TZ` | system timezone | Timezone used to render transaction dates |

### How the env parameters are fetched

**`PORT`** is read with a plain `os.Getenv` and an explicit fallback — no config library, no magic. An unset *or empty* `PORT` both land on `8080`:

```go
port := os.Getenv("PORT")
if port == "" {
    port = "8080"
}
// ...
log.Fatal(http.ListenAndServe(":"+port, nil))
```

**`TZ`** is never read by this codebase directly. Transaction dates are rendered with Go's `time` package, which consults the `TZ` environment variable itself — and the binary embeds the full timezone database via a blank import, so `TZ` works even inside the shell-less `scratch` image (which has no system zoneinfo):

```go
import _ "time/tzdata" // embed timezone database for scratch containers
// ...
Date: time.UnixMilli(item.TransactionAt).Local().Format("2006-01-02"),
```

That's why [`docker-compose.yml`](docker-compose.yml) can set `TZ=America/Los_Angeles` and have dates render in Pacific time.

## Security model

- **Your credentials never touch disk.** They are carried in each request body and used only for the lifetime of that call.
- **The only server-side state** is a short-lived Robinhood session token, cached in memory per username to avoid re-login on every call. It expires with the token's own `exp` claim and is invalidated automatically on any `401` from Robinhood.
- **Plain HTTP, wide-open CORS.** The service does no TLS and answers `Access-Control-Allow-Origin: *` — it's designed for scripts and monitors on a trusted network. Put it behind a reverse proxy if it needs to leave one.
- **Least-privilege container.** The Docker image runs as a non-root user with a read-only root filesystem and no capabilities.

## Project structure

```
.
├── main.go                       # the whole API: routes, handlers, Robinhood client, middleware
├── go.mod / go.sum               # single dependency: golang-jwt/jwt/v5
├── Dockerfile                    # multi-stage: golang:1.22-alpine builder → scratch runtime
├── docker-compose.yml            # local run, host port 7342 → 8080
└── .github/workflows/publish.yml # multi-arch build → GHCR on main pushes and v* tags
```

## License

[MIT](LICENSE)