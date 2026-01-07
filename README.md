# Telegram House View Bot

This repository implements a Telegram bot that turns Rightmove links into scheduled viewings. The primary functional spec lives in `SPEC.md`.

## Requirements
- Go 1.25+
- A Telegram bot token
- A public HTTPS endpoint for webhooks (ngrok, Cloudflare Tunnel, or a reverse proxy)
- A writable path for the SQLite database file

## Configuration
Required environment variables:
- `BOT_TOKEN`
- `DATABASE_PATH` (for example, `./data/bot.sqlite`)
- `WEBHOOK_PUBLIC_URL` (for example, `https://your-tunnel.example`)
- `WEBHOOK_PATH` (for example, `/telegram/webhook`)

Tip: start from `.env.example` and load it with your preferred tooling (`direnv`, `dotenv`, etc.).
The app will also read `.env` and `.env.local` automatically (without overriding existing environment variables).

Common optional variables:
- `HTTP_LISTEN_ADDR` (default `:8080`)
- `WEBHOOK_SECRET_TOKEN`
- `ALLOWED_USER_IDS`, `ALLOWED_CHAT_IDS`
- `REGISTER_WEBHOOK` (default `true`)
- `DROP_PENDING_UPDATES` (default `false`)
- `TIMEZONE` (default `Europe/London`)
- `LOG_LEVEL` (`debug`, `info`, `warn`, `error`)
- `LOG_FORMAT` (`json` default, or `text`)

Logs are emitted to stdout with request context fields (update ID, chat ID, user ID) when available.

## Develop
```bash
go test ./...
go vet ./...
gofmt -w ./cmd ./internal
```

## Run
```bash
mkdir -p data
export BOT_TOKEN=...
export DATABASE_PATH=./data/bot.sqlite
export WEBHOOK_PUBLIC_URL=https://<your-tunnel>
export WEBHOOK_PATH=/telegram/webhook
export WEBHOOK_SECRET_TOKEN=...
export ALLOWED_USER_IDS=123

go run ./cmd/bot
```

## Docker
```bash
docker build -t telegram-house-view-bot .

docker run --rm \
  -e BOT_TOKEN=... \
  -e WEBHOOK_PUBLIC_URL=https://<your-tunnel> \
  -e WEBHOOK_PATH=/telegram/webhook \
  -e WEBHOOK_SECRET_TOKEN=... \
  -e ALLOWED_USER_IDS=123 \
  -e DATABASE_PATH=/data/bot.sqlite \
  -v "$PWD/data:/data" \
  -p 8080:8080 \
  telegram-house-view-bot
```

## Tests
```bash
go test ./...
```

## Docs
- `ARCHITECTURE.md` explains the code structure and request flow.
- `AGENTS.md` outlines contributor guidelines and workflow conventions.

## SPEC.md Gaps
| Area | What's missing | Notes |
| --- | --- | --- |
| Docker packaging | Dockerfile / container build | SPEC includes a single-container deployment example. |
| Search by URL | Extract property ID before searching | Current search uses `LIKE` on `rightmove_url`; no explicit property ID extraction. |
| Rightmove agency parsing | Parse agency from JSON-LD or DOM | Current parsing only uses OpenGraph `og:site_name`. |
| Time entry fallback | Manual time input flow | Optional in SPEC; not implemented. |
