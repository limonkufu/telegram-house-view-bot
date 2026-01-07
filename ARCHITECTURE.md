# Architecture

## Overview
This repository implements a Telegram webhook bot that turns Rightmove links into scheduled viewings. The code is organized around a single entrypoint and a small set of focused internal packages.

## Entry Point (`cmd/bot/main.go`)
The process starts here:
1. Load environment configuration with `internal/config`.
2. Open SQLite and run migrations via `internal/db`.
3. Initialize the Telego bot and webhook handler.
4. Register Telegram message/callback handlers with `internal/telegram`.
5. Start the HTTP server and handler loop.

This file is the orchestration layer: it wires dependencies and controls lifecycle (startup, shutdown, webhook registration).

## Configuration (`internal/config`)
`Config.Load()` reads environment variables defined in `SPEC.md`, applies defaults, validates required fields, and parses allowlists. The allowlist check is centralized with `Config.IsAllowed` and is used by handlers to block unauthorized users early.

## Storage (`internal/db`)
SQLite is the source of truth for viewings. `Migrate` creates the schema described in `SPEC.md`. The `Store` API exposes the core actions:
- create draft viewings
- abandon/cancel drafts
- finalize bookings
- list/search viewings

All timestamps are stored as UTC strings; the handlers convert to/from `Europe/London` for user interactions.

## Telegram Layer (`internal/telegram`)
`Service` is the main application layer. It registers handlers for:
- Rightmove links → draft creation and date picker
- date/hour/minute callbacks → booking flow
- `/upcoming`, `/all`, `/search`, `/help`, `/cancel`
- inline actions: details, ICS, delete viewing, delete house

List views are rendered as a single message with inline actions and Prev/Next navigation; callbacks update the list in-place.

Keyboard builders (`buildDateKeyboard`, `buildTimeKeyboard`) keep callback payloads small and consistent. Callback handling dispatches by prefix (`date`, `time`, `details`, `ics`, `delete`, `delete_confirm_viewing`, `delete_confirm_house`, `list`) and responds with messages or documents as needed.
The delete flow uses a menu step (`delete`) followed by confirmation callbacks (`delete_confirm_viewing`, `delete_confirm_house`) to avoid accidental deletes.

## Rightmove Parsing (`internal/rightmove`)
`ExtractPropertyID` pulls the property ID from URLs. `FetchAndParse` performs a best-effort HTML fetch and tries JSON-LD and OpenGraph metadata to extract an address and agency, falling back to empty fields when parsing fails.

## ICS Generation (`internal/ics`)
`BuildViewingICS` converts a booked viewing into an `.ics` payload using UTC start/end times and the summary rules in `SPEC.md`. It also generates a stable filename and UID.

## Flow Summary
1. User sends a Rightmove link.
2. Bot creates a draft and prompts for date/time.
3. User selects date → hour → minutes.
4. Bot finalizes the viewing, stores UTC times, sends `.ics` and a paste-ready note.

## Testing
Tests are focused on helpers and parsing (config, Rightmove extraction, ICS output, and command parsing). Run all tests with:
```
go test ./...
```
