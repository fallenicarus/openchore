# OpenChore

Family chore-tracking PWA: Go API + React/TypeScript frontend, SQLite storage, optional AI (any OpenAI-compatible model: photo review notes, weekly summaries, description drafts) and read-aloud audio (any OpenAI-compatible speech API, e.g. Kokoro).

## Tech stack
- **Backend:** Go (stdlib + `chi/v5` router). Build with `CGO_ENABLED=0`.
- **DB:** `modernc.org/sqlite` (pure Go), WAL mode, **single-writer pool (`MaxOpenConns=1`)**.
- **Frontend:** React 18 + TypeScript + Vite. Vanilla CSS / CSS Modules. React Router v7. Functional components and hooks.
- **Migrations:** `golang-migrate` with embedded `iofs`, numbered SQL in `migrations/`.

## Directory map
- `cmd/server/` — entry point; runs migrations, seeds config, starts background workers.
- `cmd/hub/` — the separate friend-families coordination server (`internal/hub`).
- `internal/model/model.go` — **single source of truth for data structures**.
- `internal/api/` — chi handlers, middleware, auth; integration tests in `api_test.go`.
- `internal/store/` — SQLite DAO (one method per query, `context.Context`-aware).
- `internal/webhook/` — async dispatcher, HMAC-SHA256 signing, expiry/decay checkers.
- `internal/config/` — YAML loader; **seeds only when DB is empty** (except `auth:`, read every start).
- `internal/llm/` (OpenAI-compatible chat client), `internal/tts/` (speech client + per-chore audio), `internal/discord/` — optional integrations. Wiring lives in `internal/api/ai.go` and `cmd/server/main.go`.
- `migrations/` — numbered `*_up.sql` / `*_down.sql` pairs.
- `config/config.example.yaml` — dev seed data.
- `web/src/` — `pages/`, `components/`, `hooks/`, `api.ts` (typed client), `types.ts`.
- `e2e/` — Playwright suite (auto-starts API + Vite).
- `compose*.yaml`, `Containerfile` — containers; the optional `ai` (llama.cpp) and `tts` (Kokoro) profiles use upstream images.

## Common commands
- `make dev` — wipes DB, copies example config, runs API (`:8080`) + Vite concurrently.
- `make dev-ai` — same plus llama.cpp + Kokoro in Docker (`AI_BASE_URL`/`TTS_BASE_URL` set for you).
- `make api` / `make ui` — run one side.
- `make test` — Go integration tests (httptest, stdlib).
- `make test-e2e` — Playwright (fresh DB).
- `make test-all` — both.
- `make build` — Go binary + Vite bundle.
- `make install` — Go + npm deps.

## Conventions
- **Models:** add/extend types only in `internal/model/model.go`.
- **Migrations:** every schema change ships an `up` *and* `down` SQL file in `migrations/`.
- **Seed data:** edit `config/config.example.yaml`; the seeder only runs on an empty DB, so `make dev` (which wipes) is the way to re-seed.
- **Points:** every points change must write a row to `point_transactions`. Undo in the history (`POST /api/points/transactions/{id}/undo`, `internal/api/undo.go`) never adds "Undo:" rows: it unchecks the chore, refunds the redemption, or writes a reversal linked by `reverses_id`, and `ListVisiblePointTransactions` hides undone pairs. Never delete a penalty row: the daily checkers look up its idempotency key.
- **Behaviour target bonus:** paid at most once per person per family day as a `behaviour` row whose idempotency key is `behaviour_bonus:<user>:<date>` (`store.AwardBonusIfReached`; `internal/bonus` worker for chore-point targets). The family day is local midnight to midnight (`store.FamilyDay`, `time.Local`). Never delete the row: it is what stops a bonus a parent took back from being paid again. The public `GET /wallpapers` may carry only the per-person number a parent allowed (`behaviour_badges`), never names.
- **What a completion earns:** always through `pointsDue` (`internal/api/gates.go`): late rule (`late_tick`, set when first ticked late and kept), then the Must do / Every day gates. Un-ticking closes a gate and takes back what it unlocked (`closeGates`, linked reversals); ticking reopens it (`openGates`).
- **Streaks:** always recount as of the real today (`refreshStreak`), also when an earlier day changed. Milestones pay once per streak as `streak_bonus` rows keyed `streak_bonus:<user>:<start>:<days>` (`internal/store/streaks.go`); never delete them.
- **"Done" for a day:** use `ScheduledChore.IsDone()` (web: `isChoreDone`), not `Completed`, which is also true for a rejected try.
- **Holidays:** what is due on a day comes only from `store.GetScheduledChoresForUser`, which swaps in a weekend day's weekly chores on a holiday's weekdays (`internal/store/holidays.go`); don't match `day_of_week` anywhere else. A "No penalties" day marks its chores `NoPenalties`: anything new that punishes a missed or late chore must honour it. Finished days keep the holiday they had: never edit or delete a `holidays` row that has begun, close it and add a new one (`SaveHoliday`, `EndHoliday`).
- **Bonus chores:** do not award bonus points unless all `required` and `core` chores for the day are complete.
- **Optional chores:** never count toward the day (streaks, missed penalties, decay, bonus gate) — use `model.CountsTowardDay`; points, if any, pay immediately. Kids add their own via `/api/me/chores` (`internal/api/ownchores.go`): always `optional`, 0 points, `source = "self"`, and only editable by the owner while still 0 points.
- **Farm pets** (optional): read "Rules for contributors" in `docs/pets.md` before changing `internal/pet`, the pet checker or pet APIs. Always: points never buy health; check pet rules (`checkPetReward`) before `RedeemReward`; no pet dies without a night's warning.
- **Leaderboard & friend families** (optional): read "Rules for contributors" in `docs/friends.md` before changing `internal/score`, `internal/friends`, `internal/hub` or friend APIs. Always: a shared snapshot never carries chore names, photos, point values or balances, rewards, daily breakdowns or pet meters; data for anyone not picked by both sides is dropped.
- **Auth:** server-issued HMAC-signed sessions (`openchore_session` cookie or `Bearer ocs1.…`) from `POST /api/auth/login` (tap/PIN), OIDC (`internal/api/oidc.go`) or setup; API tokens (`Bearer <hex>`) act as admin. `X-User-ID` is **not** trusted. Admin is a role on a profile; every admin needs a PIN or linked identity. Middleware: `RequireSession`, `RequireUserOrToken`, `RequireAdmin`. OIDC providers come from `auth.oidc`/`OIDC_*` (read-only) plus the `oidc_providers` table (Settings UI); `OIDCService.Reload` applies changes without a restart. See `docs/authentication.md`.
- **Kid PINs:** a parent picks what a kid's PIN is asked for (`users.pin_for`, `model.PinFor*`; default: only choosing rewards). Any new route that lets a kid spend or move points, or change their animal, must call `pinGuard.allow` (`internal/api/pins.go`) before anything changes. The web client asks through `withPin`/`PinGate`.
- **Parents take part:** don't filter by `role = 'child'` for chores/points/rewards/streaks; role only gates management.
- **Errors:** respond with JSON `{"error": "..."}` via `writeError(w, status, msg)`. Log with stdlib `log.Printf`.
- **AI is advisory:** it never rejects a completion. Photo review only annotates *pending* completions and may auto-approve (through the same `approveCompletion` path as a parent). AI features are off unless a base URL is set, via `AI_BASE_URL`/`AI_MODEL` (or `TTS_BASE_URL`) or Manage → Settings (env wins). Clients are swappable at runtime: fetch them per use from `AIServices` (`internal/api/aiconfig.go`) and handle nil; see `docs/ai.md`.
- **Background work:** long-running goroutines are started from `cmd/server/main.go` and must accept a `context.Context` for shutdown.

## Testing
- Go: real DB + `httptest`, no mocks. Add cases alongside `internal/api/api_test.go`; auth/OIDC cases (with a fake IdP) live in `auth_test.go`. Use `sessionHeaders(id)` / `adminHeaders()` to mint sessions.
- E2E API calls: `authHeaders(userId)` from `e2e/tests/helpers/setup.ts` (signs in via the API); parents sign in with `loginAsAdmin(page)`.
- E2E: Playwright (Chromium). Two projects — keep the `admin-pin-change` project's dependency ordering intact.
- Frontend unit: Vitest (see `web/src/**/*.test.ts`).

## Gotchas
- Never rebuild `chores` / `chore_schedules` with DROP TABLE in a migration: foreign keys are on, so the drop cascades and deletes schedules/completions. To widen a CHECK, edit `sqlite_schema` in place (see `022_optional_category.up.sql`).
- SQLite is single-writer — long transactions block everything; keep store methods short.
- `make dev` **wipes the database**. Don't run it against data you want to keep.
- No `golangci-lint`/ESLint config in-repo; rely on `go vet`, `tsc`, and tests.
- CI (`.github/workflows/build.yml`) runs Go, frontend unit and e2e tests before building images to `ghcr.io`.
