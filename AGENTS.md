# Repository Guidelines

## Project Structure & Module Organization
- This repo currently contains `SPEC.md`, which defines the planned Go bot architecture and directory layout.
- Follow the spec when adding code: `cmd/bot/main.go` for entrypoint and `internal/` subpackages (`config`, `db`, `rightmove`, `ics`, `telegram`).
- Keep non-code docs in the root (e.g., `SPEC.md`, `AGENTS.md`) and store local runtime data outside git (for example, `data/bot.sqlite`).

## Build, Test, and Development Commands
- `go run ./cmd/bot` runs the bot locally once the Go module and entrypoint exist.
- `go build ./cmd/bot` builds a production binary.
- `go test ./...` runs all unit tests.
- `go vet ./...` performs basic static checks.

## Coding Style & Naming Conventions
- Use `gofmt` (tabs for indentation) and keep line lengths reasonable.
- Packages are short, lower-case names; exported identifiers use `PascalCase`, unexported use `camelCase`.
- Favor clear function names for handlers (for example, `HandleRightmoveLink`, `HandleDatePick`).
- Environment variables are uppercase with underscores (for example, `BOT_TOKEN`, `WEBHOOK_PATH`).

## Testing Guidelines
- Use the standard Go testing package with files named `*_test.go`.
- Prefer table-driven tests for parsing and time conversion logic.
- For DB tests, use a temp SQLite file and clean it up in `t.Cleanup`.

## Commit & Pull Request Guidelines
- No commit history exists yet; use short, imperative messages (for example, "Add webhook handler").
- Include a brief PR description, testing performed, and any config or migration notes.
- Link related issues when applicable; no screenshots are needed unless behavior is UI-visible.

## Security & Configuration Tips
- Never commit secrets (for example, `BOT_TOKEN`, `WEBHOOK_SECRET_TOKEN`).
- Keep local configs in untracked files like `.env.local` and document new env vars in `SPEC.md`.
