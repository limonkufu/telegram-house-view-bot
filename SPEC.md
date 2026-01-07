## Telegram Rightmove Viewing Bot — Implementation Spec (v1)

### Goal
Reduce post-call admin to: send Rightmove link → pick date/time → receive `.ics` + paste-ready note. Store viewings in SQLite so you can list upcoming and search later.

### Non-goals (v1)
- No automated Rightmove list/note updates (manual only).
- No multi-timezone support (fixed `Europe/London`).
- No agency capture if parsing fails (skip agency).

---

## 0) Tech stack & architecture

### Runtime / language
- Go `1.25` (module-based build).

### Key libraries
- Telegram Bot API client: `github.com/mymmrac/telego`
  - Use `telegohandler` (from the Telego repo) for routing updates + callback queries.
- SQLite driver (pure Go): `modernc.org/sqlite`
- HTML parsing: `github.com/PuerkitoBio/goquery`
- ICS generation: use a Go iCalendar library (candidate: `github.com/arran4/golang-ical`).

### Deployment model
- Single small Docker container running:
  - the Go bot process
  - SQLite file on a mounted volume (no separate DB container)
- Webhook mode:
  - Telegram calls your public HTTPS URL
  - HTTPS is terminated upstream (ngrok / Cloudflare Tunnel / reverse proxy)
  - container listens on plain HTTP (e.g. `:8080`) behind that proxy

### Process responsibilities
1. Open SQLite DB (WAL enabled) and run migrations.
2. Create Telego bot client with `BOT_TOKEN`.
3. Register webhook (SetWebhook) using `WEBHOOK_PUBLIC_URL + WEBHOOK_PATH` and optional `WEBHOOK_SECRET_TOKEN`.
4. Start HTTP server to receive Telegram webhook updates.
5. Dispatch updates to handlers (messages + callback queries).

---

## 1) User workflow / UX

### A. Create viewing from Rightmove link
1. User sends a Rightmove URL in chat.
2. Bot:
   - extracts `property_id` from the URL
   - fetches and parses property address (best-effort)
   - creates a **draft** viewing record in SQLite
3. Bot replies with:
   - parsed title preview (address and agency if available)
   - inline keyboard: “Pick a date” (next 14 days)
4. User taps a date.
5. Bot shows a single inline keyboard time picker (30-minute increments).
6. User taps a time.
7. Bot finalizes viewing:
   - sets `starts_at`, `ends_at` (default duration 30m)
   - marks status `booked`
   - sends:
     - `.ics` attachment
     - prefilled note text (for Rightmove paste)
     - the Rightmove URL

**Time UX constraints**
Telegram has no native OS date/time picker. Use inline keyboards:
- Date: next 14 days buttons
- Time: a single picker with 30-minute increments + “Type time” fallback (optional)

### B. Commands
- `/upcoming [n]`
  - lists booked viewings in a paginated list (page size optional), in chronological order
  - each entry includes inline actions: Details, ICS, Delete
- `/all [n]`
  - lists all viewings in a paginated list (page size optional)
- `/search <query>`
  - query can be:
    - Rightmove URL (extract `property_id`)
    - road/town fragment (text search)
  - returns top matches with inline actions (Details/ICS/Delete)

Optional but recommended:
- `/help` show usage examples
- `/cancel` cancel current draft (if you keep a single active draft per user)

---

## 2) Data model (SQLite)

### Table: `viewings`
- One row per viewing (draft or booked).

Recommended schema:

```sql
PRAGMA journal_mode = WAL;
PRAGMA foreign_keys = ON;

CREATE TABLE IF NOT EXISTS viewings (
  id INTEGER PRIMARY KEY AUTOINCREMENT,

  user_id INTEGER NOT NULL,
  chat_id INTEGER NOT NULL,

  rightmove_url TEXT NOT NULL,
  property_id TEXT,

  address TEXT,
  agency TEXT,
  price TEXT,

  starts_at_utc TEXT, -- ISO8601 UTC e.g. 2026-01-10T18:30:00Z
  ends_at_utc TEXT,   -- ISO8601 UTC

  timezone TEXT NOT NULL DEFAULT 'Europe/London',
  status TEXT NOT NULL DEFAULT 'draft', -- draft|booked|cancelled|abandoned

  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_viewings_user_starts
ON viewings (user_id, starts_at_utc);

CREATE INDEX IF NOT EXISTS idx_viewings_property
ON viewings (property_id);

CREATE INDEX IF NOT EXISTS idx_viewings_status
ON viewings (status);
```

### Draft handling rule (v1)
- Allow multiple drafts, but when a new Rightmove link arrives:
  - create a new draft
  - mark previous drafts for that user as `abandoned`
This prevents “which draft are we scheduling?” confusion.

### SQLite connection details (Go)
- Driver: `modernc.org/sqlite` (registers `database/sql` driver name `sqlite`).
- Recommended DSN pattern (example): `file:/data/bot.sqlite?_busy_timeout=5000&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)`
- Keep transactions short; use context timeouts for DB operations.

---

## 3) Parsing Rightmove link + property details

### A. Extract `property_id`
Regex (typical):
- `rightmove.co.uk/properties/<digits>`
- Use: `properties/(\d+)`

Store `property_id` if found; still accept URLs without it.

### B. Fetch + parse (best-effort)
- HTTP GET Rightmove URL
- Timeout: 10s
- Set a realistic `User-Agent`
- Follow redirects.
- If fetch fails or parsing fails:
  - set `address = NULL` (or fallback `Rightmove <property_id>`)
  - **skip agency if missing** (per requirement)

### C. Parse priority order
1. JSON-LD: `<script type="application/ld+json">`
   - attempt to parse `address` fields (street/town/postcode) and `offers.price`
2. HTML schema.org fields
   - address: `h1[itemprop="streetAddress"]` or `#mapTitleScrollAnchor`
   - price: price block near `data-testid="priceQualifier"`
3. OpenGraph: `og:title` / `og:description`
   - only if the title looks like an address
4. Fallback DOM selectors (brittle; only if needed)

### D. Title composition rules
Event title (ICS `SUMMARY`) must be:
- If `address` present and `agency` present:
  - `"<address> - <price> - <agency>"` (price optional)
- If only `address`:
  - `"<address> - <price>"` (price optional)
- If neither:
  - `"Rightmove viewing <property_id>"` (or `"Rightmove viewing"`)

---

## 4) Time handling (fixed UK time)

- All user selections are interpreted in `Europe/London`.
- Store timestamps in DB as UTC (`starts_at_utc`, `ends_at_utc`).
- Convert:
  - `local (Europe/London)` → `UTC` at booking time
  - This handles DST correctly as long as you use a real timezone library (e.g., IANA tz database).

Duration:
- Fixed 30 minutes (no prompt).

---

## 5) ICS generation spec

### Required ICS fields
- `SUMMARY`: per title composition rules
- `DTSTART` / `DTEND`: in UTC (recommended) so you avoid embedding VTIMEZONE
- `DESCRIPTION`:
  - must include Rightmove URL
  - optionally include “Created by …” or other context
- `LOCATION`: use address if available
- `UID`: stable unique ID

### UID recommendation
`rightmove-<property_id>-<starts_at_utc>@<your-domain-or-app>`
If no property_id, use viewing DB id.

### Example content intent (not exact formatting)
- Summary: `4 Loman Way, Sandbach - StephenBrowne`
- Description:
  - `Rightmove: https://www.rightmove.co.uk/properties/12345678`
- Start/end in UTC based on Europe/London selection

---

## 6) Telegram integration spec

### A. Update handling approach
Webhook:
- Telegram POSTs updates to your endpoint.
- Container serves HTTP (no TLS) because TLS is terminated upstream (tunnel / reverse proxy / load balancer).

### B. Interaction model
Because time selection is via inline keyboards, use:
- `callback_query` handlers for date/time buttons
- `message` handlers for:
  - receiving Rightmove link
  - `/upcoming`, `/all`, `/search`, `/cancel`

### C. Webhook endpoint
- Listen address: `HTTP_LISTEN_ADDR` (default `:8080`)
- Webhook path: `WEBHOOK_PATH` (e.g. `/telegram/webhook`)
- Public webhook URL: `WEBHOOK_PUBLIC_URL` (e.g. `https://<your-tunnel-domain>`)
  - The full URL registered with Telegram is: `WEBHOOK_PUBLIC_URL + WEBHOOK_PATH`

### D. Webhook verification / hardening
- Prefer Telegram’s webhook secret token:
  - set during webhook registration (SetWebhook `secret_token` parameter)
  - validate incoming header `X-Telegram-Bot-Api-Secret-Token` equals `WEBHOOK_SECRET_TOKEN`
- If the header does not match, return `401` and do not process the update.

### E. Inline keyboard: date picker (14 days)
- Build buttons for today → today+13 days
- Callback data format (example):
  - `date:<viewing_id>:YYYY-MM-DD`

### F. Inline keyboard: hour picker
Deprecated in favor of a single time picker.

### G. Inline keyboard: minute picker (10-minute increments)
Minutes: `00/30`
Callback data format:
- `time:<viewing_id>:YYYY-MM-DD:HH:MM`
- After time selection:
  - finalize booking (compute `starts_at_utc`, `ends_at_utc`)
  - generate and send ICS + note
  - mark viewing `booked`

### H. Callback data size constraint
- Telegram callback data has a small maximum length; keep formats compact.
- Avoid embedding the Rightmove URL in callback data; always key off `viewing_id`.

### I. `/upcoming [n]`
Output should include a paginated list view:
- One compact line per viewing (ID, date, summary).
- Inline actions per row: `Details`, `ICS`, `Delete`.
- Navigation buttons: `Prev` / `Next`.

### I.1 `/all [n]`
- Same list view as `/upcoming`, but includes all viewings (draft/booked/cancelled).

### J. `/search <query>`
Detection:
- If query contains `rightmove.co.uk`:
  - extract `property_id` and search by it first
Else:
- `LIKE` match on `address` and `rightmove_url` (FTS optional later)

Return top results with the same inline actions (Details/ICS/Delete).

### K. Allowlist (selected users/chats only)
- Bot must only act when:
  - `from_user.id` is in `ALLOWED_USER_IDS` OR
  - `chat.id` is in `ALLOWED_CHAT_IDS`
- If not allowed:
  - ignore silently (recommended) or respond with a generic “Not authorized”.
- Apply allowlist check early, before any network fetches or DB writes.
- If both allowlists are empty/unset, default to “deny all” to prevent accidental exposure.

---

## 7) Error handling & edge cases

- **Invalid URL**: respond with “Send a Rightmove link like …”
- **Fetch blocked / parse fails**:
  - proceed without agency
  - proceed with fallback title
- **User taps old buttons** (stale callback):
  - if viewing is already `booked`, offer to regenerate ICS
- **Concurrency**:
  - SQLite: enable WAL, keep transactions short
- **Telegram retries**:
  - keep handlers idempotent where possible (e.g., don’t double-book: if `status=booked`, regenerate artifacts rather than inserting a new row)

---

## 8) Configuration (env vars)

Minimum:
- `BOT_TOKEN` (Telegram bot token)
- `DATABASE_PATH` (e.g., `/data/bot.sqlite`)
- `HTTP_LISTEN_ADDR` (default `:8080`)
- `WEBHOOK_PUBLIC_URL` (public HTTPS base, e.g. `https://<your-domain>`)
- `WEBHOOK_PATH` (e.g., `/telegram/webhook`)
- `TIMEZONE` = `Europe/London` (constant, but keep configurable)
- `LOG_LEVEL`
- `LOG_FORMAT` (`json` default, or `text`)

Allowlist:
- `ALLOWED_USER_IDS` (comma-separated integers, e.g. `123,456`)
- `ALLOWED_CHAT_IDS` (comma-separated integers, e.g. `-100111222333,987`)

Webhook hardening (recommended):
- `WEBHOOK_SECRET_TOKEN` (validate `X-Telegram-Bot-Api-Secret-Token` header)

Optional:
- `REGISTER_WEBHOOK` (default `true`; if `false`, skip SetWebhook call and only serve the HTTP endpoint)
- `DROP_PENDING_UPDATES` (default `false`; if `true`, set `drop_pending_updates=true` during SetWebhook)
- `.env` and `.env.local` are auto-loaded if present (do not override existing env vars)

---

## 9) Project layout (recommended)

- `cmd/bot/main.go`
  - config load + validation
  - DB open + migrations
  - Telego bot init + webhook registration
  - HTTP server + handlers wiring
- `internal/config/`
  - env parsing (`ALLOWED_USER_IDS`, `ALLOWED_CHAT_IDS`, etc.)
- `internal/db/`
  - migrations + repository methods (`CreateDraftViewing`, `AbandonDrafts`, `FinalizeViewing`, `ListUpcoming`, `ListAllViewings`, `SearchViewings`, `DeleteViewing`, `DeletePropertyViewings`, ...)
- `internal/rightmove/`
  - `ExtractPropertyID(url string)`, `FetchAndParse(ctx, url) (address, agency, ...)`
- `internal/ics/`
  - `BuildViewingICS(viewing) ([]byte, filename string)`
- `internal/telegram/`
  - Telego handlers for messages, callback queries, and sending documents

---

## 10) Docker deployment (single container)

### Container assumptions
- App listens on `HTTP_LISTEN_ADDR` (default `:8080`) over plain HTTP.
- SQLite file is stored at `DATABASE_PATH` (default `/data/bot.sqlite`) and persisted via a volume mount.

### Example `docker run`
```bash
docker run --rm \
  -e BOT_TOKEN=... \
  -e WEBHOOK_PUBLIC_URL=https://<your-tunnel-domain> \
  -e WEBHOOK_PATH=/telegram/webhook \
  -e WEBHOOK_SECRET_TOKEN=... \
  -e ALLOWED_USER_IDS=123,456 \
  -e ALLOWED_CHAT_IDS=-100111222333 \
  -e DATABASE_PATH=/data/bot.sqlite \
  -v $PWD/data:/data \
  -p 8080:8080 \
  telegram-house-view-bot:latest
```

### Webhook registration lifecycle
- On startup:
  - call SetWebhook to ensure Telegram points at your current `WEBHOOK_PUBLIC_URL + WEBHOOK_PATH`
  - optional: set `drop_pending_updates=true` on first deployment (or make it configurable)
- On shutdown:
  - no special action required; Telegram will retry delivering updates

---

## 11) Acceptance criteria (v1)

1. Sending a Rightmove link creates a draft and prompts for date (next 14 days).
2. Selecting date and time books a viewing and sends:
   - `.ics` file attachment
   - pasteable note containing the Rightmove URL
3. `/upcoming` lists booked viewings in a paginated list with inline actions.
4. `/all` lists all viewings in a paginated list.
5. `/search` finds by Rightmove URL and by address substring and can return details / regenerate ICS.
### L. Delete actions
- Delete menu (from list cards):
  - `Delete viewing` (hard delete one viewing)
  - `Delete house` (hard delete all viewings for the same property)
  - `Keep` (cancel)
- Confirmation required before deletions.
