# exchanger

Multi-provider caching proxy for exchange rates. Stores daily rates in SQLite, auto-backfills on schedule.

## Providers

- **CNB** (Czech National Bank) - forex rates, no auth required
- **FCS** (FCSAPI) - forex/crypto rates, requires API key

## Config (env vars)

| Variable | Required | Default | Description |
|----------|----------|---------|-------------|
| `PROVIDER_FCS_API_KEY` | no | - | FCSAPI key (only if using FCS provider) |
| `DB_PATH` | no | `/data/exchanger.db` | SQLite path |
| `BACKUP_DIR` | no | `backups/` next to DB | Backup directory |
| `SYMBOLS` | no | - | Format: `provider:symbol,...` (e.g. `fcs:EURCZK,cnb:USDCZK`) |
| `AUTO_BACKFILL_TIME` | no | `16:30` | Daily task time(s), HH:MM, comma-separated for multiple (e.g. `08:00,16:30`) |
| `AUTO_BACKFILL_DAYS` | no | `31` | Days to fetch per backfill |
| `SYMBOLS_MAX_AGE_DAYS` | no | `30` | Refresh symbols after N days |
| `PROVIDER_CNB_FETCH_DELAY` | no | `2.0` | Seconds between CNB API calls |
| `RATE_LIMIT_WAIT` | no | `65` | Seconds to wait on FCS rate limit |
| `SCHEDULER_TICK_SECONDS` | no | `5.0` | Scheduler loop interval |
| `DASHBOARD_HISTORY_DAYS` | no | `7` | Default range for dashboard sparklines |
| `LOG_LEVEL` | no | `INFO` | Log level (DEBUG, INFO, WARNING, ERROR) |
| `EXCHANGER_API_TOKEN` | no | - | Bearer token for backfill, backup and restore (see [Security](#security)); empty means no check |

## API

Interactive API docs available at:

- **Swagger UI**: <http://localhost:8000/docs>
- **ReDoc**: <http://localhost:8000/redoc>
- **OpenAPI JSON**: <http://localhost:8000/openapi.json>

| Method | Endpoint | Description |
|--------|----------|-------------|
| GET | `/api/health` | Health check |
| GET | `/api/providers` | List registered providers |
| GET | `/api/providers/status` | Provider health and symbol counts |
| GET | `/api/rates?date=&symbol=&provider=` | Get single rate |
| GET | `/api/rates/list?date=&provider=` | List all rates for date |
| GET | `/api/rates/history?symbol=&from_date=&to_date=&provider=` | Rate history for charting |
| GET | `/api/rates/coverage?year=&provider=&symbols=` | Coverage counts per date |
| POST | `/api/backfill?provider=&length=&symbols=` | Start backfill task |
| POST | `/api/populate_symbols?provider=` | Fetch symbols from provider |
| GET | `/api/symbols/list?provider=&type=&q=` | List symbols with filter |
| GET | `/api/task_status` | Background task status |
| GET | `/api/favorites` | User's favorite symbols |
| POST | `/api/favorites` | Add favorite (body: `{provider, provider_symbol}`) |
| DELETE | `/api/favorites/{provider}/{provider_symbol}` | Remove favorite |
| GET | `/api/backups` | List available backups |
| POST | `/api/backup` | Create backup |
| POST | `/api/restore?timestamp=` | Restore from backup |

## Security

Never expose exchanger via Ingress unless `EXCHANGER_API_TOKEN` is set or an auth layer sits in front.

With `EXCHANGER_API_TOKEN` set, `POST /api/backfill`, `POST /api/restore` and `POST /api/backup` need the header `Authorization: Bearer <token>` and answer 401 without it. The token covers only these three routes: all other routes stay open, including `POST /api/populate_symbols` and the favorites routes. With the variable unset or empty, there is no authentication.

The dashboard does not send the token. With the token set, its backfill, backup and restore buttons get 401.

To expose exchanger with the token:

1. Add `EXCHANGER_API_TOKEN` to the `exchanger-secrets` Secret. The token must have no surrounding whitespace (watch for a trailing newline).
2. Restart the pod. The token is read only at startup.
3. Confirm that `curl -i -X POST "http://localhost:8000/api/backup"` (through a port-forward) answers 401.
4. Only then add the Ingress.

## Backup/restore

Backup exports all user data as denormalized JSON using natural keys (not internal IDs).

**What's backed up:**
- `symbols` → `{provider, symbol, provider_symbol, type, name}`
- `rates` → `{date, provider, symbol, provider_symbol, rate}`
- `metadata` → `{key, value}` (excludes schema_version)
- `favorites` → `{symbol, created_at}`

**Excluded:** `schema_version` (auto-managed by migrations)

**ID handling:** Internal IDs and sqlite_sequence are not backed up. On restore, symbols get fresh IDs and rates are re-linked by `(provider, symbol)` lookup. Safe because backup uses natural keys as identifiers.

**Retention:** each new backup, manual or scheduled, deletes all but the newest 30 `backup_<YYYYMMDD_HHMMSS>.json.gz` files. Renamed or hand-copied files with other names stay. A pruned file can be recovered only if a Kopia snapshot was taken while the file existed, which needs the cluster that runs the snapshot policy.

**Off-volume copy:** it exists only once these manifests are applied to the cluster that runs the Kyverno snapshot policy. Elsewhere the labels do nothing. The 02:30 (backup) and 03:00 (snapshot) schedule times are the cluster clock, not the pod's `TZ`.

After the first deployment, confirm once that a Kopia snapshot contains a backup file.

### Restore after PVC loss

1. Start exchanger on an empty volume. It creates a fresh database.
2. Copy only `backups/backup_<ts>.json.gz` from the Kopia snapshot into `/data/backups`. Do not copy the SQLite file, because it may be mid-write.
3. Wait until `GET /api/task_status` shows no running task. Restore answers 409 while startup population or backfill runs.
4. Run `curl -X POST "http://localhost:8000/api/restore?timestamp=<ts>"`. When `EXCHANGER_API_TOKEN` is set, add `-H "Authorization: Bearer <token>"`.

## Local testing

```bash
cp .env.example .env
uv sync
mise run dev
```

Test endpoints:

```bash
# rate lookup (CNB, no API key needed)
curl "http://localhost:8000/api/rates?date=2025-01-15&symbol=EURCZK&provider=cnb"

# list symbols
curl "http://localhost:8000/api/symbols/list?provider=cnb&q=CZK"

# manual backfill
curl -X POST "http://localhost:8000/api/backfill?provider=cnb&length=30&symbols=EURCZK"
```

## Testing

### Backend (pytest)

```bash
uv run pytest -q
```

Tests use in-memory SQLite and mock HTTP for external providers.

### Frontend E2E (Playwright)

```bash
cd frontend
npm run test:e2e
```

Builds the frontend, starts preview server on port 4173, runs Playwright tests with mocked API responses.

### Full stack

Run both in sequence:

```bash
uv run pytest -q && (cd frontend && npm run test:e2e)
```

## Docker

```bash
docker build -t exchanger .
docker run -d \
  -v exchanger-data:/data \
  -p 8000:8000 \
  exchanger
```

Add `-e PROVIDER_FCS_API_KEY=your_key` if using FCS provider.
