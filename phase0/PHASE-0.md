# Phase 0 — ZayatYar («ضایعات‌یار») Production Scrap & Recycling Marketplace

Design package only. No production code is written in this phase.
Language rule throughout: code, identifiers and comments in English; every user-facing string in Persian (fa-IR), stored in string resources / message catalogs, never hard-coded.

Working name: **ZayatYar / «ضایعات‌یار»** — placeholder, pending Q1.

---

## 0. How this relates to the earlier prototype

The build delivered earlier on 2026-11-28 (Go stdlib, in-memory store in `~/workspace/scrap-platform/backend`; manual aapt2/kotlinc APKs in `~/workspace/scrap-seller-app` and `~/workspace/scrap-buyer-app`) is a **throwaway validation prototype**. It proved the core loop — list scrap → bid per kg → highest wins → phones revealed → mock subscription gate (1,000,000 Toman, expired buyer blocked with HTTP 402) — and nothing more.

The production build described here is a **new monorepo** (Section 5) and does **not** reuse the prototype's shortcuts:

| Prototype shortcut | Production replacement |
|---|---|
| Email + password auth | Phone + SMS OTP, JWT + rotating refresh tokens |
| In-memory store, reseed on restart | PostgreSQL + PostGIS, golang-migrate migrations, sqlc/pgx |
| No bidding window, manual accept only | Timed windows (15/30/60/120 min), transactional ranking, award worker |
| Exact location + phone exposed in listings | Approximate location only (~300–500 m deterministic offset); exact location/phone only to the winner |
| WebView + Leaflet map, no API key | Neshan SDK or MapLibre+OSM behind a `MapProvider` interface |
| Manual Kotlin builds, single module, framework views | One multi-module Gradle project, Jetpack Compose + Material 3, MVVM/Hilt |
| Mock subscription flag | Real Iranian gateway flow, idempotent callbacks, payment history |
| No realtime, no tests, no Redis | WebSocket hub + Redis pub/sub, OTP/rate-limit in Redis, unit + integration tests |

The prototype directories are left untouched by this phase and will not be migrated; they can be deleted once Phase 1 is approved.

## 1. Restated understanding

**Product.** A two-sided marketplace for Iran for buying and selling scrap and recyclable materials — «خرید و فروش ضایعات و بازیافت بدون کارمزد».

- **Seller app** (regular users): sign in with phone + OTP, save named pickup locations pinned on a map, publish a listing: one location + one or more materials, each with an estimated weight in kg, optional photos (max 3), a note, a preferred pickup time, and a bidding window of 15/30/60/120 minutes. Watch offers arrive live (anonymous, price per kg per material + computed total, highest highlighted, countdown). When the window closes — or the seller accepts the top offer early — the highest offer wins. Only then does the seller see the winner's name, phone, vehicle/plate and rating, with a Call button. After pickup the seller marks the deal completed and rates the buyer (1–5). The seller may cancel before award; if the winner is a no-show, the seller may award the next-highest offer. With no offers, the seller may extend the window once (see A6/Q6); a listing auto-expires 24 h after publication.
- **Buyer app** (truck drivers / scrap collectors): sign in with phone + OTP, profile with vehicle type/capacity, plate and service radius (default 10 km). Browse a clustered map (and a distance-sorted list) of open listings inside the radius, filtered by material / distance / minimum weight. Listing positions are **approximate**; exact location is never shown before winning. On a listing, the buyer enters a price per kg for **every** material in it, sees the computed total estimated value, and submits one offer. Offers can be raised before close, never lowered or withdrawn. Outbid events arrive in real time. The winning buyer — and only the winner — gets the exact location and seller phone, with Navigate (external `geo:` intent) and Call actions; after pickup they record actual weights/final amount (records only) and rate the seller.
- **Backend** (Go): REST JSON under `/api/v1` + WebSocket for live offer updates, PostgreSQL + PostGIS for nearby search, Redis for OTP/rate-limit/pub-sub, background workers for window closing, expiry and reminders, provider interfaces for SMS, payment, notifications and storage.

**Business model.**

- **Zero commission.** The platform never handles money for the scrap. Settlement is per kg on the **actual** weighed amount at pickup, paid directly seller↔buyer in cash/transfer, outside the app.
- **Only revenue:** buyer subscription, **1,000,000 Toman per 30 days, admin-configurable**. Without an active subscription a buyer can browse but cannot place or raise offers. Already-won deals remain accessible after expiry. Renewal extends from the current expiry if renewed early. Payment is through an Iranian gateway with server-side verification and idempotent callbacks.

**Out of scope for the MVP** (per spec, will not be built): in-app chat, in-app payment for scrap, iOS app, web dashboard (admin is API-only). Also excluded by implication: platform logistics/transport, escrow, and price guarantees — estimated weights and market reference prices are informational only.

## 2. Assumptions

Each assumption states the **default chosen**. Defaults stand unless saleh overrides them at Phase 0 approval.

- **A1 — One phone = one account, both roles.** A phone number is one `users` row that may hold the seller role, the buyer role, or both (plus `admin`). Role is **per session/app**, not per account: the access token carries the active role chosen at login (`role` claim), and the same person can use both apps with the same OTP login. A buyer profile row exists only if the buyer role was activated.
- **A2 — A listing is one pickup location + 1..n materials.** Each material line (`listing_items`) has its own estimated kg. A listing cannot mix pickup locations. Offers must price **every** material line (spec §5); there are no partial-material offers in the MVP.
- **A3 — Photos: optional, max 3 per listing.** Stored in S3-compatible object storage (MinIO in docker-compose locally; any S3-compatible bucket in production), served via short-lived signed URLs. The DB stores object keys only (`listing_photos` table, Section 6). Upload happens before publish via a presigned-URL endpoint; image bytes never pass through the API.
- **A4 — Estimated weights are non-binding.** Ranking uses estimated totals only for ordering offers. Final settlement is per actual kg at pickup, offline. The winner's recorded actual weights/final amount are records for history and ratings, not a payment instruction.
- **A5 — Tehran-first, fa-IR only in the MVP.** All UI, errors and notifications in Persian; Jalali dates and Persian digits on clients; timestamps stored in UTC (`TIMESTAMPTZ`) and rendered Jalali client-side. String catalogs are keyed so an English locale can be added later without code changes, but no `en` UI ships in the MVP.
- **A6 — Bidding window semantics.** Window length is chosen at publish from {15, 30, 60, 120} min and stored as `bidding_ends_at` (server time only). Seller early-accept and the one-extension rule follow the default in Q6. Hard cap: a listing expires 24 h after publication regardless of extensions.
- **A7 — Approximate location.** The offset is computed **server-side per listing**, deterministic from an HMAC of the listing id with a server secret, magnitude 300–500 m. It is **identical for every viewer and every request**, so it cannot be averaged out. Distance shown to buyers is computed from the offset point. Exact coordinates live in `listings.geo_exact` and are serialized only into the winner's deal view and the owner's own views.
- **A8 — Notifications are best-effort push + reliable in-app channel.** FCM is a provider behind the `Notifier` interface and is treated as unreliable in Iran. The reliable path is the WebSocket stream while the app is foregrounded plus polling/`GET /notifications` on resume; WorkManager periodic sync on Android refreshes deal/subscription state. No user-visible event depends solely on FCM.
- **A9 — External credentials are provided by saleh, development uses mocks.** SMS, payment gateway, map SDK keys and any FCM project are saleh's accounts. Until keys exist, Phase 1+ develops against sandbox/mock adapters implementing the same interfaces (`SMSSender`, `PaymentGateway`, `Notifier`, `MapProvider`). No provider is hard-wired into domain code.
- **A10 — No free trial by default.** Buyers get browse-only access without a subscription; there is no trial period unless saleh decides otherwise in Q7. Won deals stay accessible after expiry indefinitely (spec §4.2); expiry blocks only new offers and raises.
- **A11 — Admin is API-only in the MVP.** Admin endpoints (Section 7) are called with an admin-role token via curl/Postman. Admin capabilities are limited to spec §7: verify/suspend users, edit materials, edit subscription price/config, view payments. There is no admin UI in the MVP.
- **A12 — Ratings are simple and bilateral.** One rating per party per deal, 1–5 stars + optional comment, editable until the deal is 24 h old (default). A user's displayed rating is the plain average + count; no weighting, no public text reviews in the MVP.
- **A13 — Money and time are server-authoritative.** All money is integer Toman (`BIGINT`), never floats; conversion to Rial (×10) happens only inside the payment adapter if the gateway requires it. All deadlines, rankings and tie-breaks use server timestamps (`now()` in the transaction), never client clocks.
- **A14 — Abuse controls are minimal but present in the MVP.** Caps: max **10 active (open) listings per seller** (default, admin-configurable), OTP and API rate limits via Redis, report/block endpoints from day one; a blocked user's listings/offers are hidden from the blocker, and admin suspension is global. No automated fraud scoring in the MVP.

## 3. Open questions (max 8)

Each question lists why it matters and a **proposed default**. Answering "accept all defaults" is a valid approval.

### Q1 — Final app name, brand and applicationIds?
Why it matters: store listings (Cafe Bazaar/Myket), app icons, package names and the domain in deep links are painful to change after first release.
**Proposed default:** name «ضایعات‌یار» / ZayatYar; `applicationId`s `ir.zayatyar.seller` and `ir.zayatyar.buyer` (matching the prototype, so the namespace is already consistent); shared `:core` modules under `ir.zayatyar.core`.

### Q2 — Map provider: Neshan first, or MapLibre + OSM first?
Why it matters: maps are the home screen of both apps; the choice affects SDK licensing, address search quality in Iran, and tile reliability. Both sit behind the client-side `MapProvider` interface either way, so the cost of switching later is contained — but the first implementation should target one.
**Proposed default:** **Neshan Map SDK as primary** (best Persian address search/geocoding and Iran routing data), **MapLibre + OSM tiles as the fallback provider** compiled in and selectable by remote config if the Neshan key/quota fails. Location via FusedLocationProvider with a `LocationManager` fallback; no hard Google Play Services dependency.

### Q3 — SMS provider: Kavenegar or Ghasedak?
Why it matters: OTP delivery rate and cost in Iran; both are hidden behind the backend `SMSSender` interface, so this is mainly an account/billing decision.
**Proposed default:** **Kavenegar** (mature OTP/verify-lookup API, good delivery reporting). Ghasedak adapter can be added later behind the same interface if pricing dictates.

### Q4 — Payment gateway: Zarinpal, IDPay or Zibal?
Why it matters: subscription is the only revenue; the gateway's callback/verify semantics, sandbox quality and settlement terms differ. All sit behind the `PaymentGateway` interface; amounts are converted Toman→Rial inside the adapter if required.
**Proposed default:** **Zarinpal** (widest adoption, documented verify flow, usable sandbox). Requires saleh's merchant account before Phase 4; Phases 1–3 use the mock gateway.

### Q5 — Minimum offer increment rule?
Why it matters: without an increment, buyers snipe by +1 Toman and rankings churn; too large an increment discourages bidding on small listings.
**Proposed default:** a raise (and any offer that would take the lead) must beat the current top **total** by at least the sum over materials of `min_increment_per_kg × estimated_kg`, with `min_increment_per_kg` **default 100 Toman/kg, admin-editable per material** (stored on `materials`). Simpler and more predictable than a percentage rule; the percentage alternative — max(2% of current total, the flat sum) — is rejected as harder for buyers to reason about in the UI. The first offer on a listing has no increment requirement (any positive prices).

### Q6 — Early-accept and no-offer extension: exact rules?
Why it matters: these two seller actions define the listing state machine and the award worker; ambiguous rules here create double-winner bugs.
**Proposed default:** (a) The seller may accept the current top offer at any time while the listing is `open`; acceptance is atomic with window close and produces exactly one deal — identical code path to natural close. (b) If the window closes with **zero** offers, the seller gets **one free extension** by the original window length (chosen from the same {15,30,60,120} set, default = original length), after which the listing expires; the 24 h-from-publication hard cap always applies. (c) A no-show is reported by the seller on an `awarded` deal; that deal is cancelled (`no_show`), the winning offer is marked `lost_no_show` and excluded, and the seller may award the next-highest still-active offer or re-open with a fresh window (default: award-next is offered first, re-open is the fallback).

### Q7 — Buyer trial or grace period for onboarding?
Why it matters: 1,000,000 Toman before a driver's first deal is a real adoption barrier; but free bidding invites spam offers that waste sellers' windows.
**Proposed default:** **No free trial; browse-only without subscription.** Plus a **3-day grace** after expiry during which the buyer still cannot place new offers (no change), but expiry reminders fire at −3 days and −1 day and won deals remain fully accessible (won deals in fact stay accessible **forever**, per spec — grace here only names the reminder window). Question for saleh: do you want a **one-time 7-day trial on first buyer registration** (bidding allowed, one per phone/ national account, abuse risk accepted) to seed driver onboarding? Default answer is **no** unless you say yes.

### Q8 — Hosting and store accounts: where does this run and ship?
Why it matters: latency to Iranian users, PostGIS/Redis operations, and store review timelines; developer accounts must be in saleh's name and take time to open.
**Proposed default:** one **Iranian VPS** (saleh's provider of choice) running the whole stack via docker-compose (API, worker, PostgreSQL+PostGIS, Redis, MinIO) behind a reverse proxy with HTTPS; nightly DB backups to object storage. Distribution via **Cafe Bazaar and Myket developer accounts in saleh's name** (Google Play optional later). An FCM project is optional (A8) and, if created, also in saleh's name.


## 4. Architecture

### 4.1 System diagram

```mermaid
flowchart LR
    subgraph Clients
        S[Seller app<br/>:app-seller]
        B[Buyer app<br/>:app-buyer]
    end
    subgraph Backend["Go backend (one monorepo, two binaries)"]
        API[cmd/api<br/>chi REST /api/v1 + WebSocket hub]
        W[cmd/worker<br/>window closer · expiry · reminders]
    end
    subgraph Data
        PG[(PostgreSQL + PostGIS<br/>system of record)]
        RD[(Redis<br/>OTP · rate limit · pub/sub · locks)]
        OBJ[(S3-compatible storage<br/>MinIO / bucket — photos)]
    end
    subgraph Providers["Provider interfaces → adapters"]
        SMS[SMSSender → Kavenegar*]
        PAY[PaymentGateway → Zarinpal*]
        PUSH[Notifier → FCM + in-app]
    end
    S -->|HTTPS JSON / WSS| API
    B -->|HTTPS JSON / WSS| API
    API --> PG
    API --> RD
    API --> OBJ
    API --> SMS
    API --> PAY
    API --> PUSH
    W --> PG
    W --> RD
    W --> PUSH
    RD -. pub/sub: offer & award events .-> API
    PAY -. gateway callback / verify .-> API
```
`*` = proposed default provider (Q3/Q4); the adapter is interchangeable.

ASCII fallback (same topology):

```
Seller app ─┐                          ┌─ PostgreSQL+PostGIS
            ├─ HTTPS/WSS ─► Go API ────┼─ Redis (OTP, limits, pub/sub)
Buyer app  ─┘   (chi)      (cmd/api)   ├─ Object storage (photos)
                           Go worker ──┘  └─ Providers: SMS / Payment / Push
                           (cmd/worker)
```

Both binaries share all `internal/` packages; the worker is a separate process so a slow job never blocks request handling, and the API can be scaled independently (the WebSocket hub is multi-instance-safe via Redis pub/sub, §4.3).

### 4.2 Justification of mandatory choices

| Choice | Why (and the alternative considered) |
|---|---|
| **chi** router | Built on stdlib `net/http`: handlers are plain `http.Handler`, middleware composes, no framework lock-in, trivial testing with `httptest`. **Gin is an acceptable alternative** (faster onboarding, larger ecosystem) but adds a framework context type everywhere; chi keeps domain code framework-free. Default: chi. |
| **pgx + sqlc**, no ORM | SQL is the product here: PostGIS queries, row locks (`SELECT … FOR UPDATE`), partial unique indexes. sqlc generates type-safe Go from hand-written SQL, so bidding transactions read exactly as they execute. An ORM would hide the locking semantics the bidding rules depend on. |
| **PostgreSQL + PostGIS** | `geography(Point,4326)` + GiST index + `ST_DWithin` gives correct metre-accurate radius search without a separate geo service; one transactional store for listings, offers and deals is what makes the single-winner guarantee cheap. |
| **Redis** | Three narrow jobs only: OTP codes + attempt counters (TTL keys), rate limiting (sliding window), and pub/sub fan-out for WebSocket events across API instances. Nothing authoritative lives only in Redis — Postgres is the system of record. |
| **WebSocket + Redis pub/sub** | Offers must appear live on the seller's screen and outbid events on buyers' screens. The hub keeps connections in the API process; events are published to Redis so any API instance can deliver to its connected clients. Polling fallback (`GET /listings/{id}` / `GET /notifications`) covers clients that cannot hold a socket. |
| **golang-migrate** | Plain SQL up/down files (Section 6 ships the draft `0001_init`), versioned in git, run by CI/deploy and by a `cmd/migrate` step — no Go-struct auto-migration surprises against PostGIS types. |
| **In-process worker as `cmd/worker`** | Window closing must be exactly-once; a separate binary running a `SELECT … FOR UPDATE SKIP LOCKED` sweep over due listings gives that without a job-queue dependency (no Asynq/River in the MVP — default: plain Postgres-backed sweeps + Redis reminder dedupe keys). |
| **Provider interfaces** (`SMSSender`, `PaymentGateway`, `Notifier`, `ObjectStore`, client-side `MapProvider`) | Every external dependency that needs saleh's accounts sits behind an interface with a mock/sandbox adapter, so Phases 1–3 never block on credentials and providers can be swapped per Q2–Q4. |
| **slog + env config** | Stdlib structured logging (no logrus/zap dependency), config purely from environment (`.env.example` documents every key), health endpoints + graceful shutdown (`SIGTERM` drain) are baseline operability for a single-VPS Docker deployment. |

### 4.3 Key request flows

**Publish listing.** `POST /listings` (seller token) → validate material ids + weights, location ownership → compute `geo_public` = exact + deterministic HMAC offset (A7) → insert listing (`status=open`, `bidding_ends_at = now() + window`, `expires_at = published_at + 24h`) + items + photo keys in one transaction → publish `listing.created` (internal) → 201 with the listing (owner view includes exact geo).

**Place / raise offer.** `POST /listings/{id}/offers` with `Idempotency-Key` → middleware: buyer role, rate limit → service transaction: `SELECT … FOR UPDATE` on the listing row; reject if not `open` or `now() >= bidding_ends_at`; load buyer subscription and reject `SUBSCRIPTION_REQUIRED` if `ends_at <= now()`; reject `OUT_OF_RADIUS` if `ST_Distance(listing.geo_exact, buyer base/service area) > radius` — service radius is checked against the buyer's profile point + radius (default: buyer's saved base location; if none set, the listing must appear in their nearby feed — implementation detail pinned in Phase 1 as: profile `base_geo` + `service_radius_km`); check the offer prices **every** listing item, all `> 0`; enforce the Q5 minimum increment against the current top total; upsert the buyer's single active offer (`INSERT … ON CONFLICT (listing_id, buyer_id) WHERE status='active'` semantics via the partial unique index) replacing `offer_items`; write `idempotency_keys` row in the same tx so a retry returns the original response; recompute ranking (total desc, `created_at` asc — a raise keeps the **original** `created_at` for tie-break fairness, default) → commit → publish `offer.placed` / `offer.outbid` to Redis → WebSocket fan-out + best-effort FCM. Race safety: the listing row lock serializes all offers on that listing, so ranking is never computed on stale totals.

**Window close / award (single-winner guarantee).** Worker sweep every few seconds (and a lazy check on any read of an overdue `open` listing): in one transaction, lock the listing, if still `open` and due: pick top active offer (total desc, `created_at` asc). If one exists → listing `→ awarded`, that offer `→ won`, all other active offers `→ lost`, insert `deals` row — `UNIQUE(listing_id)` on `deals` makes a second winner impossible even if two workers race; the loser transaction fails on the unique index and rolls back. If no offers → listing `→ expired` (or stays extendable per Q6 until the seller acts / 24 h cap). Seller early-accept calls the **same** service function with `reason=early_accept`. Events `listing.awarded` (to winner + seller, with exact geo/phone only in the winner's authenticated deal payload, never in the broadcast payload) and `listing.expired` are published after commit. No-show (Q6) cancels the deal, excludes that offer, and re-runs award on the remaining active offers at the seller's request.

**Subscription payment.** `POST /subscriptions/payments` (buyer token, `Idempotency-Key`) → create `payments` row (`status=created`, amount = current `app_config.subscription_price_toman`, converted to Rial inside the adapter if needed) → gateway adapter returns a pay URL → app opens it in a Custom Tab/WebView → gateway redirects the browser to `GET /payments/callback` (unauthenticated route, trust comes from server-side verify, never from callback parameters alone) → backend calls gateway **verify** with the authority → on success, one transaction: `payments.status → verified` (guarded by `UNIQUE(gateway_authority)` + idempotency key, so duplicate callbacks are no-ops returning the original result), `subscriptions.ends_at = max(now(), current ends_at) + 30 days`, payment history row finalized → redirect to an app deep link (`zayatyar://payment/result?status=ok`). On verify failure: `payments.status → failed`, no subscription change, deep link reports failure. Reminders: worker scans `subscriptions.ends_at` at −3 d / −1 d, deduped by a Redis key per (subscription, threshold).

### 4.4 Security & quality mapping (spec §7)

- **Rate limiting:** Redis sliding-window on OTP request/verify (per phone + per IP), login, offer submission and global API; OTP = 6 digits, 2 min TTL, max 5 verify attempts, single-use (defaults, all env-configurable).
- **Validation & authz:** every input validated at the handler boundary (ids, weights `> 0`, prices `> 0`, window in the allowed set, radius bounds); role checks in middleware + ownership checks in services (a seller only sees own listings' offers; a buyer only own offers). Admin role required for `/admin/*`.
- **Privacy:** exact geo and phone are separate columns/fields, excluded by construction from public serializers (dedicated `PublicListing` / `DealListing` view structs, not field-filtering of one struct). OTPs and phone numbers are **never logged** (slog redaction list); OTP codes are stored in Redis only as hashes.
- **Transport & secrets:** HTTPS only (proxy-enforced, HSTS), all secrets via env, gateway/SMS keys never in the repo; `.env.example` lists keys with empty values.
- **Caps & abuse:** max active listings per seller (A14), report/block (Section 7 endpoints), admin suspend sets `users.status=suspended` which auth middleware rejects.
- **Testing & CI:** unit tests for bidding ranking/increment/tie-break, subscription extension/idempotency and offset determinism (Phase 1 exit criteria include them); API integration tests with testcontainers (Postgres+PostGIS, Redis); Android ViewModel tests + a few Compose UI tests; golangci-lint, detekt/ktlint, GitHub Actions CI (Section 5).


## 5. Repo layout

One monorepo, `zayatyar/`. The Phase 0 package lives in `docs/phase0/` of that repo (currently delivered under `~/workspace/scrap-platform/phase0/`).

```
zayatyar/
├── backend/
│   ├── cmd/
│   │   ├── api/main.go            # HTTP + WebSocket server, graceful shutdown
│   │   ├── worker/main.go         # window closer, expiry, reminders (SKIP LOCKED sweeps)
│   │   └── migrate/main.go        # thin golang-migrate runner (up/down/status)
│   ├── internal/
│   │   ├── auth/                  # OTP (Redis), JWT issue/rotate, middleware
│   │   │   ├── handler/  service/  repository/
│   │   ├── users/                 # profiles, roles, buyer_profiles, report/block
│   │   │   ├── handler/  service/  repository/
│   │   ├── materials/             # catalog CRUD (admin write, public read)
│   │   ├── locations/             # seller_locations
│   │   ├── listings/              # listings, listing_items, photos, lifecycle
│   │   ├── offers/                # offers, offer_items, ranking, idempotency
│   │   ├── deals/                 # award result, completion, no-show / re-award
│   │   ├── subscriptions/         # current subscription, expiry logic
│   │   ├── payments/              # gateway flow, callback, verify, history
│   │   ├── ratings/               # bilateral 1–5 per deal
│   │   ├── notifications/         # device_tokens, in-app notifications, WS hub
│   │   ├── admin/                 # verify/suspend users, config, payment views
│   │   └── platform/
│   │       ├── db/                # pgx pool, tx helpers
│   │       ├── redis/             # client, OTP store, rate limiter, pub/sub
│   │       ├── httpserver/        # chi router assembly, error envelope, middleware
│   │       ├── sms/               # SMSSender interface + kavenegar* + mock adapters
│   │       ├── payment/           # PaymentGateway interface + zarinpal* + mock adapters
│   │       ├── storage/           # ObjectStore interface (S3/MinIO), presigned URLs
│   │       ├── push/              # Notifier interface + fcm + noop adapters
│   │       ├── geo/               # haversine helpers, HMAC approximate-offset
│   │       ├── config/            # env loading + validation
│   │       └── logging/           # slog setup + redaction
│   ├── migrations/                # golang-migrate SQL (0001_init from Phase 0)
│   ├── api/openapi.yaml           # contract from Phase 0, kept in sync by CI
│   ├── queries/                   # sqlc .sql sources (generated Go alongside)
│   ├── sqlc.yaml
│   ├── go.mod  go.sum  .golangci.yaml
│   ├── Dockerfile  (multi-stage, one image; api/worker/migrate are entrypoints)
│   ├── docker-compose.yaml        # api, worker, postgres(postgis), redis, minio
│   └── .env.example
├── android/
│   ├── settings.gradle.kts        # :core:common, :core:network, :core:data,
│   │                              # :core:designsystem, :core:map, :app-seller, :app-buyer
│   ├── build.gradle.kts  gradle.properties  gradle/libs.versions.toml
│   ├── build-logic/               # convention plugins (android app/library, compose, hilt)
│   ├── core/
│   │   ├── common/                # Result, dispatchers, Jalali/Persian formatting, errors
│   │   ├── network/               # Retrofit/OkHttp, kotlinx.serialization DTOs, auth
│   │   │                          # interceptor + token refresh, WS client, Idempotency-Key
│   │   ├── data/                  # repositories, Room DB (cached listings/offers/deals),
│   │   │                          # DataStore (tokens, settings), WorkManager sync workers
│   │   ├── designsystem/          # Material 3 theme, Vazirmatn font, RTL components,
│   │   │                          # Persian-digit price/weight inputs, countdown, states
│   │   └── map/                   # MapProvider interface + neshan* + maplibre adapters,
│   │                              # location (Fused + LocationManager fallback)
│   ├── app-seller/                # applicationId ir.zayatyar.seller (default, Q1)
│   │   └── src/main/…             # Compose UI + ViewModels (MVVM, StateFlow), Hilt, Nav-Compose
│   └── app-buyer/                 # applicationId ir.zayatyar.buyer (default, Q1)
│       └── src/main/…             # same architecture; subscription + payment Custom Tab flow
├── docs/
│   ├── phase0/                    # this package (PHASE-0.md, migrations draft, openapi.yaml)
│   └── runbooks/                  # (Phase 5) deploy, backup, provider setup
├── .github/workflows/
│   ├── backend-ci.yaml            # go vet, golangci-lint, unit + testcontainers integration
│   └── android-ci.yaml            # detekt/ktlint, unit + ViewModel tests, assembleDebug
├── .env.example                   # root pointer to backend/.env.example
└── README.md                      # setup for SMS / payment / map keys, run instructions
```
`*` = proposed default provider (Q2–Q4).

Per-module Android notes: **minSdk 24**, target/compileSdk = latest stable at Phase 2 start; Compose + Material 3 everywhere; Hilt DI; Coroutines/Flow; Retrofit/OkHttp + kotlinx.serialization (network), Room (offline cache), DataStore (tokens/preferences — tokens in encrypted DataStore / Keystore-backed storage, default), WorkManager (background state refresh, A8), Navigation-Compose per app. All user-facing strings in `strings.xml` (fa-IR default); code/comments in English. The two apps share everything in `:core:*` and differ only in their feature modules, applicationId, app name and icon.

## 6. DB schema summary

Full draft DDL: `migrations/0001_init.up.sql` / `0001_init.down.sql` in this package. Conventions: `id UUID PRIMARY KEY DEFAULT gen_random_uuid()` (pgcrypto), `created_at/updated_at TIMESTAMPTZ NOT NULL DEFAULT now()` with a shared `set_updated_at()` trigger, enums as `CREATE TYPE`, money `BIGINT` (Toman), all timestamps server time. Seed choice: **materials catalog + `app_config` rows are in a separate `seed_draft.sql`**, not in the migration — migrations must stay environment-neutral and re-runnable in tests/CI, while seed content (prices, catalog tweaks) is data that will change without a schema change; Phase 1 turns `seed_draft.sql` into the real seed loaded by a seed command / `INSERT … ON CONFLICT DO NOTHING`.

### 6.1 Table by table

| Table | Key columns (types) | Notes / constraints |
|---|---|---|
| `users` | `id`, `phone TEXT UNIQUE` (E.164-ish `09…`, validated in app), `display_name`, `status user_status(active,suspended)`, `is_admin BOOLEAN` — or admin as a role row; default: `roles TEXT[]` is rejected, roles are columns/relations: `is_admin BOOLEAN`, seller capability is implicit, buyer capability = existence of `buyer_profiles` row | One row per phone (A1). Suspended users rejected by auth middleware. Phone never logged. |
| `refresh_tokens` | `id`, `user_id FK`, `token_hash TEXT UNIQUE` (SHA-256, raw token never stored), `expires_at`, `revoked_at`, `replaced_by FK self` | Rotation: each refresh revokes the presented token and issues a successor; reuse of a revoked token revokes the whole family (default). Access JWT is stateless, 15 min (default). |
| `buyer_profiles` | `user_id PK/FK`, `vehicle_type`, `vehicle_capacity_kg INT`, `plate TEXT`, `base_geo geography(Point,4326)`, `service_radius_km INT DEFAULT 10 CHECK (1..100)`, `rating_avg NUMERIC(3,2)`, `rating_count INT` | Created when buyer role is activated. `base_geo` + radius drive the OUT_OF_RADIUS check (§4.3). |
| `seller_locations` | `id`, `seller_id FK`, `label` (home/shop/workshop…), `address_note`, `geo geography(Point,4326) NOT NULL` | A seller's saved exact points. Listings copy the point at publish time, so editing a saved location never moves a live listing. |
| `materials` | `id`, `slug TEXT UNIQUE`, `name_fa`, `name_en`, `icon`, `is_active`, `min_increment_per_kg BIGINT DEFAULT 100`, `sort_order` | Admin-editable catalog (12 seed rows in `seed_draft.sql`). Inactive materials cannot be used in new listings. |
| `app_config` | `key TEXT PK`, `value TEXT`, `updated_by FK`, `updated_at` | Holds `subscription_price_toman=1000000`, `subscription_period_days=30`, `max_active_listings_per_seller=10`, `listing_hard_expiry_hours=24` (defaults). Typed parsing in the config package; admin-editable (Section 7). |
| `listings` | `id`, `seller_id FK`, `location_id FK NULL` (source saved location, informational), `geo_exact geography(Point,4326) NOT NULL`, `geo_public geography(Point,4326) NOT NULL` (offset point, A7), `address_note`, `note`, `preferred_pickup_at TIMESTAMPTZ NULL`, `status listing_status`, `window_minutes INT CHECK IN (15,30,60,120)`, `published_at`, `bidding_ends_at NOT NULL`, `expires_at NOT NULL` (= published + 24 h), `extensions_used INT DEFAULT 0 CHECK (0..1)`, `awarded_offer_id FK NULL` | GiST indexes on both geo columns. `geo_exact` is never serialized publicly (A7/§4.4). Status machine in §6.2. |
| `listing_items` | `id`, `listing_id FK`, `material_id FK`, `estimated_kg NUMERIC(12,2) CHECK > 0`, `UNIQUE(listing_id, material_id)` | One line per material per listing (A2). NUMERIC (not float) for weight; money stays integer. |
| `listing_photos` | `id`, `listing_id FK`, `object_key TEXT`, `sort_order SMALLINT CHECK (0..2)` , `UNIQUE(listing_id, sort_order)` | Chosen over a `photos JSONB` column: rows enforce the max-3 rule with a CHECK/unique pair, allow per-photo delete/reorder, and keep object keys queryable for cleanup jobs. JSONB would be simpler but enforces nothing. |
| `offers` | `id`, `listing_id FK`, `buyer_id FK`, `status offer_status(active,won,lost,lost_no_show)`, `total_toman BIGINT` (denormalized Σ price×kg, recomputed in the offer tx), `created_at` (first submission; preserved across raises — tie-break), `updated_at` (last raise), `idempotency_key TEXT` | **Partial unique index: `UNIQUE(listing_id, buyer_id) WHERE status='active'`** — the database itself enforces "one active offer per buyer per listing". Raises update the same row. |
| `offer_items` | `id`, `offer_id FK`, `listing_item_id FK`, `price_per_kg_toman BIGINT CHECK > 0`, `UNIQUE(offer_id, listing_item_id)` | "Must cover every listing item" cannot be a simple FK/unique rule, so it is **enforced in the service transaction** (count + set-equality check against `listing_items` under the listing row lock) and covered by unit/integration tests — noted explicitly here per spec. |
| `deals` | `id`, `listing_id FK` + **partial unique index on `listing_id` WHERE status IN ('awarded','completed')** — **one live winner per listing, enforced** (§6.2 explains why partial), `offer_id FK UNIQUE`, `seller_id FK`, `buyer_id FK`, `agreed_total_toman BIGINT` (winning estimated total), `actual_total_toman BIGINT NULL`, `status deal_status(awarded,completed,cancelled,no_show)`, `awarded_at`, `completed_at` | Created only by the award path (§4.3). Actual weights live in `deal_items`. Exact geo/phone are read through the deal by winner/seller only. |
| `deal_items` | `id`, `deal_id FK`, `listing_item_id FK`, `actual_kg NUMERIC(12,2) CHECK >= 0`, `final_price_per_kg_toman BIGINT` (defaults to the winning offer's price; editable at pickup recording) | Records only (A4); never triggers a payment. |
| `subscriptions` | `id`, `buyer_id FK UNIQUE` (one current subscription row per buyer), `starts_at`, `ends_at`, `updated_at` | Current state is **derived**: active ⇔ `ends_at > now()`. No status column to drift out of sync. History lives in `payments`. |
| `payments` | `id`, `buyer_id FK`, `subscription_id FK NULL`, `amount_toman BIGINT CHECK > 0`, `amount_rial BIGINT NULL` (as sent to gateway), `gateway TEXT`, `gateway_authority TEXT UNIQUE NULL`, `idempotency_key TEXT UNIQUE NOT NULL`, `status payment_status(created,redirected,verified,failed,cancelled)`, `gateway_ref_id TEXT NULL`, `paid_at NULL` | Duplicate callbacks hit the unique authority + status guard and return the original result (§4.3). Full history retained. |
| `ratings` | `id`, `deal_id FK`, `rater_id FK`, `ratee_id FK`, `score SMALLINT CHECK (1..5)`, `comment TEXT NULL`, `UNIQUE(deal_id, rater_id)` | One rating per party per deal (A12). Averages denormalized onto `users`/`buyer_profiles` in the rating tx. |
| `device_tokens` | `id`, `user_id FK`, `platform TEXT` (`android`), `token TEXT UNIQUE`, `last_seen_at` | FCM tokens; multiple devices per user. Dead tokens pruned on FCM `UNREGISTERED`. |
| `notifications` | `id`, `user_id FK`, `type TEXT`, `payload JSONB`, `read_at NULL`, `created_at` | The reliable in-app channel (A8): every WS/push event also lands here; clients poll/list on resume. |
| `reports` | `id`, `reporter_id FK`, `reported_user_id FK`, `listing_id FK NULL`, `reason TEXT`, `status TEXT DEFAULT 'open'`, `created_at` | Spec §7 report flow; admin reviews via API. |
| `blocks` | `blocker_id FK`, `blocked_id FK`, `PK(blocker_id, blocked_id)`, `created_at` | Blocked users' listings/offers are filtered from the blocker's views in queries. |
| `audit_log` | `id BIGSERIAL`, `actor_id FK NULL`, `action TEXT`, `entity_type TEXT`, `entity_id UUID`, `payload JSONB`, `created_at` | Append-only record of admin actions, awards, payment verifications, suspensions. No phone numbers / OTPs in payloads (§4.4). |
| `idempotency_keys` | `key TEXT`, `user_id FK`, `endpoint TEXT`, `request_hash TEXT`, `response_status INT`, `response_body JSONB`, `created_at`, `PK(user_id, endpoint, key)` | Written in the same transaction as offer submission / payment creation; a retry with the same key + same body replays the stored response, same key + different body → `409 IDEMPOTENCY_CONFLICT`. 24 h retention (worker cleanup). |

**Not tables:** OTP codes and rate-limit counters live in **Redis** (TTL, hashed — §4.4), not Postgres; refresh tokens *are* a table because rotation/reuse-detection must survive restarts.

### 6.2 State transitions

**Listings:** `draft → open → awarded → completed`; `open → expired` (window closes with no offers and no extension left, or 24 h cap); `open → cancelled` (seller, before award only); `awarded → open` is **not** a transition — a no-show goes `awarded` deal → `no_show`, then either the listing is awarded to the next offer (stays `awarded`, new deal cannot be inserted until the old deal row is terminal — implementation note: the no-show path updates the deal to `no_show` and the award function inserts the replacement deal; the `UNIQUE(listing_id)` is therefore implemented as a **partial** unique index `WHERE status IN ('awarded','completed')` — see the migration, which encodes exactly this) or, if no offers remain, `awarded → expired`. `draft` exists so photos/details can be assembled before publish; publishing sets `published_at/bidding_ends_at/expires_at`. *(Default: drafts are created implicitly by the publish call in the MVP API — `POST /listings` publishes directly; the `draft` status is reserved for a later save-draft feature. Marked as a default.)*

**Offers:** `active → won` (award), `active → lost` (another offer won, or listing expired/cancelled), `active → lost_no_show` (this offer won, buyer no-showed; excluded from re-award), raises keep `active`. Offers are never deleted and never withdrawn by the buyer (spec §4.5).

**Deals:** `awarded → completed` (either party confirms pickup; default: seller marks completed, buyer records actuals — either order allowed, both actions idempotent), `awarded → no_show` (seller report), `awarded → cancelled` (mutual/admin only — default: admin or seller-before-pickup with reason logged to `audit_log`).

### 6.3 Indexes that carry the rules (summary)

GiST on `listings.geo_public` (nearby search uses `ST_DWithin(geo_public, buyer_point, radius)` for display consistency with the offset, while the authoritative radius gate for offers uses `geo_exact` inside the locked transaction — default, noted because the two can differ by ≤500 m at the boundary; the gate uses exact geo so a buyer is never wrongly rejected by the privacy offset) and on `listings.geo_exact`; btree on `listings(status, bidding_ends_at)` for the worker sweep; partial unique on active offers; unique on `deals(listing_id)` (partial, §6.2), `payments.gateway_authority`, `payments.idempotency_key`, `subscriptions.buyer_id`, `ratings(deal_id, rater_id)`; FK indexes on all `*_id` columns used in joins.


## 7. OpenAPI contract summary

The full contract ships in this package as `api/openapi.yaml` (OpenAPI 3.0.3) and becomes `backend/api/openapi.yaml` in the monorepo. This section is the human summary; the YAML is normative for endpoints it models.

### 7.1 Conventions

- **Base:** `/api/v1`. JSON only (except the gateway callback redirect). TLS only.
- **Auth:** `Authorization: Bearer <access JWT>` (15 min, `role` claim = active role, A1). Refresh: `POST /auth/refresh` with the rotating refresh token; the old token is revoked on use (§6.1). OTP login: `POST /auth/otp/request` → `POST /auth/otp/verify`.
- **Error envelope (every error, no exceptions):**
  ```json
  { "code": "SUBSCRIPTION_REQUIRED", "message_fa": "اشتراک شما فعال نیست.", "message_en": "An active subscription is required.", "details": {} }
  ```
  `message_en` is optional/diagnostic; clients display `message_fa`. HTTP status and `code` are both meaningful — clients switch on `code`.
- **Machine-readable codes (initial table):** `VALIDATION_ERROR` (400), `UNAUTHORIZED` (401), `OTP_EXPIRED` (401), `OTP_ATTEMPTS_EXCEEDED` (429), `FORBIDDEN` (403), `NOT_OWNER` (403), `NOT_FOUND` (404), `LISTING_NOT_OPEN` (409), `LISTING_EXPIRED` (409), `OFFER_TOO_LOW` (409, below minimum increment), `OFFER_INCOMPLETE` (422, missing a material line), `SUBSCRIPTION_REQUIRED` (402), `OUT_OF_RADIUS` (403), `ACTIVE_LISTING_LIMIT` (409), `IDEMPOTENCY_CONFLICT` (409), `PAYMENT_VERIFY_FAILED` (402), `RATE_LIMITED` (429), `INTERNAL` (500).
- **Pagination:** query `page` (1-based, default 1), `page_size` (default 20, max 50); response `{ "items": [...], "page": 1, "page_size": 20, "total": 137 }`.
- **Idempotency:** header `Idempotency-Key: <uuid>` **required** on `POST /listings/{id}/offers` and `POST /subscriptions/payments`; stored per §6.1. Safe retries must reuse the same key and identical body.
- **Tracing:** clients may send `X-Request-Id`; the server always returns one and logs it (never with phone/OTP data).
- **Privacy in schemas:** public listing responses use `approx_lat/approx_lng` (from `geo_public`) and `distance_km`; `lat/lng` exact fields exist only in owner and deal (winner/seller) schemas. Phone fields exist only in deal schemas. This is schema-level separation, not documentation promises.

### 7.2 Endpoint table

Auth: none = no token; S = seller role; B = buyer role; S/B = either; A = admin.

| Method | Path | Auth | Purpose |
|---|---|---|---|
| POST | `/auth/otp/request` | none | Request SMS OTP for a phone (rate-limited). |
| POST | `/auth/otp/verify` | none | Verify OTP → access JWT + refresh token; creates the user on first login. |
| POST | `/auth/refresh` | refresh token | Rotate refresh token, issue new access JWT. |
| POST | `/auth/logout` | S/B | Revoke the presented refresh-token family. |
| GET | `/me` | S/B | Current user + active role + rating summary. |
| PATCH | `/me` | S/B | Update display name / profile basics. |
| GET | `/me/buyer-profile` | B | Vehicle, plate, base location, service radius. |
| PUT | `/me/buyer-profile` | B | Create/update buyer profile (activates buyer role). |
| GET | `/materials` | S/B | Active material catalog (name_fa/en, icon, min increment). |
| GET | `/seller/locations` | S | List saved locations. |
| POST | `/seller/locations` | S | Save a named location (exact geo). |
| PATCH | `/seller/locations/{id}` | S | Rename / move / edit note (owner only). |
| DELETE | `/seller/locations/{id}` | S | Delete a saved location. |
| POST | `/listings/uploads` | S | Get presigned upload URLs (max 3) for listing photos. |
| POST | `/listings` | S | Create + publish a listing (location, items, window). |
| GET | `/listings/nearby` | B | Open listings within radius of a point (approx geo, filters: material, min total kg, sort=distance). |
| GET | `/listings/mine` | S | Seller's own listings (all statuses, paginated). |
| GET | `/listings/{id}` | S/B | Listing detail — public view (approx geo, top offer total anonymous); owner view adds exact geo + all offers. |
| POST | `/listings/{id}/extend` | S | One free extension after a no-offer close (Q6). |
| POST | `/listings/{id}/cancel` | S | Cancel before award. |
| POST | `/listings/{id}/accept-top` | S | Early-accept the current top offer (= award now, Q6). |
| POST | `/listings/{id}/offers` | B | Place or raise my offer (Idempotency-Key required; subscription + radius gated). |
| GET | `/listings/{id}/offers` | S (owner) | All offers on my listing, ranked (total desc, created_at asc), anonymous buyer labels. |
| GET | `/offers/mine` | B | My offers with status (active/won/lost) and listing summaries. |
| GET | `/deals/mine` | S/B | My deals (as seller or buyer). Won deals stay visible after subscription expiry. |
| GET | `/deals/{id}` | S/B (party) | Deal detail — exact geo + counterparty phone/vehicle **only here**, only for the two parties. |
| POST | `/deals/{id}/complete` | S/B (party) | Mark pickup completed. |
| POST | `/deals/{id}/actuals` | B (winner) | Record actual kg per item + final amount (records only). |
| POST | `/deals/{id}/no-show` | S | Report winner no-show → re-award path (Q6). |
| POST | `/deals/{id}/award-next` | S | Award the next-highest active offer after a no-show. |
| GET | `/subscriptions/me` | B | Current subscription: active?, ends_at (Jalali rendered client-side), price. |
| POST | `/subscriptions/payments` | B | Create payment (Idempotency-Key required) → gateway pay URL. |
| GET | `/payments/callback` | none* | Gateway redirect target; *trust = server-side verify with the gateway, not the request. Redirects to app deep link. |
| GET | `/payments/mine` | B | My payment history. |
| POST | `/deals/{id}/rating` | S/B (party) | Rate the counterparty 1–5 (+ optional comment), once per party per deal. |
| POST | `/device-tokens` | S/B | Register/refresh an FCM token for this device. |
| DELETE | `/device-tokens/{token}` | S/B | Unregister a device token (logout). |
| GET | `/notifications` | S/B | In-app notification list (the reliable channel, A8) + unread count. |
| POST | `/notifications/{id}/read` | S/B | Mark one notification read. |
| POST | `/reports` | S/B | Report a user/listing. |
| POST | `/blocks` | S/B | Block a user (hides their content from me). |
| DELETE | `/blocks/{userId}` | S/B | Unblock. |
| GET | `/admin/users` | A | Search users (phone suffix, status). |
| POST | `/admin/users/{id}/suspend` | A | Suspend a user (blocks login + hides listings). |
| POST | `/admin/users/{id}/unsuspend` | A | Reinstate a user. |
| POST | `/admin/users/{id}/verify` | A | Manually verify a user (e.g. trusted driver flag — display only in MVP, default). |
| GET/POST/PATCH | `/admin/materials` , `/admin/materials/{id}` | A | Catalog CRUD incl. min increment and active flag. |
| GET/PATCH | `/admin/config` | A | Read/update `app_config` (subscription price, caps, windows). |
| GET | `/admin/payments` | A | Payment list/filter for reconciliation. |
| GET | `/health` | none | Liveness (process up). |
| GET | `/ready` | none | Readiness (Postgres + Redis reachable). |
| GET | `/ws` | S/B | WebSocket upgrade — see §7.3. |

### 7.3 WebSocket contract

- **Connect:** `GET /api/v1/ws` upgraded to WebSocket. Auth (default): JWT passed as a subprotocol value — `Sec-WebSocket-Protocol: bearer, <access JWT>` — chosen over a query parameter so tokens never land in access logs; a short-lived one-time ticket (`POST /ws/ticket`, exchanged within 30 s) is the documented alternative if a client stack cannot set subprotocols. On access-token expiry the server closes with code `4401`; the client refreshes and reconnects with backoff.
- **Subscriptions:** after connect, the client sends `{"type":"subscribe","topic":"listing:{id}"}` / `{"type":"subscribe","topic":"buyer:me"}` (the seller equivalent `seller:me` is implicit for own listings). The server authorizes each topic (a seller can subscribe to own listings; any authenticated buyer may subscribe to an open listing's *anonymous* offer stream; `*:me` topics only for self).
- **Events (server → client):** envelope `{ "type": ..., "listing_id": ..., "occurred_at": "<server RFC3339>", "data": {...} }`.
  - `offer.placed` — a new/updated offer exists; `data` carries the new top total + offer count, **no buyer identity**.
  - `offer.outbid` — sent on `buyer:me`/listing topics to a buyer who just lost the lead; `data.top_total_toman`, `data.your_total_toman`.
  - `listing.awarded` — window closed; for the winner's `buyer:me` topic `data` includes `deal_id`; for others only the fact of award.
  - `listing.expired` — closed with no winner.
  - `subscription.expiring` — reminder mirror of the push/in-app notification (−3 d / −1 d).
- **Sample payload:**
  ```json
  {
    "type": "offer.placed",
    "listing_id": "3f6b0f62-1c2a-4b5e-9d77-2a1c0e5f8a90",
    "occurred_at": "2026-11-28T10:15:30Z",
    "data": { "top_total_toman": 1850000, "offers_count": 4, "bidding_ends_at": "2026-11-28T10:30:00Z" }
  }
  ```
- **Fallback:** every event is also written to `notifications` and is recoverable by re-`GET`ting the listing/deal; the socket is an accelerator, never the only copy (A8).


## 8. Screen lists

Navigation default for both apps: **bottom navigation with 4 tabs** + pushed detail screens; full RTL; every screen defines loading / empty / error states (listed where non-obvious). Shared design system and shared auth live in `:core:*` (Section 5).

### 8.1 Shared auth & onboarding

| # | Screen | Purpose + key actions/states |
|---|---|---|
| S1 | Phone entry | Enter mobile number → request OTP. States: invalid number, rate-limited (show retry time). |
| S2 | OTP verify | 6-digit code entry, countdown + resend, attempt errors (`OTP_EXPIRED`, attempts exceeded). |
| S3 | Basic profile | Display name (required), optional avatar skip. First-login only; editable later from Profile. |
| S4 | Role/app entry | Not a chooser screen in practice — the installed app (seller vs buyer) sets the session role (A1); a buyer-app first run continues to B2, a seller-app first run is done after S3. |

### 8.2 Seller app — bottom nav: خانه (Home) · آگهی‌های من (My listings) · پیشنهادها (Offers) · پروفایل (Profile)

| # | Screen | Purpose + key actions/states |
|---|---|---|
| L1 | Home / map | Map centered on GPS with my saved locations; primary CTA «ثبت ضایعات». States: location permission denied → manual pin/search fallback. |
| L2 | My locations | List of saved locations (label, address note); add / edit / delete; empty state with CTA to add the first. |
| L3 | Location editor | Draggable pin + address search (MapProvider geocoding), label field, address note, save. |
| L4 | Create listing — materials | Pick location (saved or one-off pin) → add materials from catalog, estimated kg per material (Persian-digit inputs). Validation: ≥1 material, kg > 0. |
| L5 | Create listing — details & publish | Photos (max 3, camera/gallery, delete/reorder), note, preferred pickup time, bidding window chips ۱۵/۳۰/۶۰/۱۲۰ دقیقه → Publish. Upload-failure and offline states. |
| L6 | My listings | Tabs/filter by status (open, awarded, completed, expired, cancelled); each row: materials summary, total kg, top offer or «بدون پیشنهاد», countdown for open ones. Empty state → CTA to L4. |
| L7 | Listing detail (owner) | Exact location, items, photos, status timeline; actions by state: cancel (open), accept top (open with offers), extend (closed, no offers, extension left). |
| L8 | Live offers | Real-time ranked offers (anonymous «خریدار ۱»), price/kg per material + total, top highlighted, countdown ring, WS reconnect banner; empty state «هنوز پیشنهادی ثبت نشده». Early-accept button. |
| L9 | Award / winner reveal | Winner name, phone, vehicle + plate, rating; Call button; states: waiting for pickup, report no-show. Shown only after award. |
| L10 | Complete & rate | Mark pickup completed → rate buyer 1–5 + optional comment; skip allowed; done state is read-only. |
| L11 | No-show / re-award | Report no-show → choose «پیشنهاد بعدی» (award next-highest) or let it expire; confirm dialogs explain the consequence. |
| L12 | Notifications | In-app list (offers, award, expiry), unread badges, mark-read; the reliable fallback for push (A8). |
| L13 | Profile & settings | Name/phone (read-only phone), my rating, saved locations shortcut, blocked users, logout, app version. Report/block entry points live on L9/user surfaces and are managed here. |

### 8.3 Buyer app — bottom nav: نقشه (Map) · آگهی‌ها (Listings) · پیشنهادهای من (My offers) · پروفایل (Profile)

| # | Screen | Purpose + key actions/states |
|---|---|---|
| B1 | (shared S1–S3 auth) | Same OTP flow; session role = buyer. |
| B2 | Buyer profile setup | Vehicle type, capacity kg, plate, base location pin, service radius slider (default 10 km). Required before the first offer, skippable for browsing. |
| B3 | Map home | Clustered pins of open listings within radius (approximate positions), my-location, radius indicator; filter sheet: material, distance, min weight. States: GPS off, no listings in radius (empty map + widen-radius hint). |
| B4 | Listing list | Same feed as B3 as cards sorted by distance: materials, total kg, approx distance, time left, current top total. Pull-to-refresh + pagination. |
| B5 | Listing detail | Materials + estimated kg each, approx distance, countdown, current top offer (anonymous total), market reference price per material if provided by the backend (informational, default: shown only when admin has set a reference — otherwise hidden). |
| B6 | Place / raise offer | Price-per-kg input for **every** material (prefilled from my previous offer when raising), live computed total, minimum-increment hint (Q5), submit with confirm. States: no-subscription → gate sheet (B9); out-of-radius and window-closed errors mapped from API codes. Never offers a lower/withdraw action. |
| B7 | My offers | My offers grouped: active (with lead/outbid status), won (→ deal), lost. Outbid rows are highlighted; tap → B5/B6 to raise. |
| B8 | Won deal detail | **Exact** location + seller name/phone (only after winning), Navigate (`geo:` external intent) + Call buttons; after pickup: record actual kg/final amount, then rate the seller 1–5. Accessible even with an expired subscription. |
| B9 | Subscription | Status card: active + expiry date (Jalali) or expired/none; price ۱٬۰۰۰٬۰۰۰ تومان / ۳۰ روز (rendered from server config, not hard-coded); «پرداخت اشتراک» → gateway Custom Tab/WebView → returns via deep link to a result state (success / failed / pending-verify). Browsing is never blocked; offering is. |
| B10 | Payment history | Past subscription payments (date Jalali, amount, status verified/failed), from `GET /payments/mine`. |
| B11 | Subscription reminders / expiry state | Not a separate screen: banner on B3/B7 at −3 d/−1 d and an expired banner linking to B9; mirrored in notifications (B13). Listed here so the state is not forgotten in design. |
| B12 | Ratings received | My average + count and recent ratings (read-only). Part of Profile (B14) in layout; listed as its own surface for completeness — default: a section inside B14, not a tab. |
| B13 | Notifications | Outbid, won, lost, subscription reminders; mark-read; WS/poll fallback surface (A8). |
| B14 | Profile & settings | Name/phone, vehicle/plate/radius editing (→ B2 form), subscription shortcut (→ B9), blocked users, logout, version. |

## 9. Phase plan recap & risks

Phases exactly as specified by saleh; each phase ends with runnable code, run/test instructions and a Done/Next summary, and **stops for approval** the same way Phase 0 does.

| Phase | Scope | Exit criteria |
|---|---|---|
| **1 — Backend** | Go backend per Sections 4–7: OTP auth + refresh rotation, materials, locations, listings, offers/bidding (all §5 rules unit-tested), realtime WS, award worker, migrations, seed, docker-compose. Mock SMS; no payments yet (subscription state settable via admin/seed for testing). | `docker compose up` runs the stack; bidding + subscription-logic unit tests pass; testcontainers integration tests pass for offer races (concurrent offers → single ranking, single winner), radius and privacy (no exact geo/phone in public payloads); OpenAPI in the repo matches the implementation. |
| **2 — Seller app** | Multi-module Android project + `:core:*`, OTP login, locations, create listing (photos, windows), live offers screen, award/reveal, complete + rate. Against the Phase 1 backend (dev environment). | Seller flow works end-to-end on a real device against the dev backend, incl. WS live offers and no-offer/extension paths; ViewModel tests pass; detekt/ktlint clean. |
| **3 — Buyer app** | `:app-buyer`: profile/vehicle/radius, map (MapProvider, clustering, approximate pins) + list, listing detail, place/raise offers, outbid realtime, won-deal reveal + navigate/call, actuals + rating. | Buyer flow works end-to-end on a real device; an outbid round-trip seller↔buyer is demonstrable live; subscription gate visible in browse-only mode (payments still mocked). |
| **4 — Subscription & payments** | Real gateway integration (Q4): create → gateway page → callback → server verify → idempotent activation, payment history, renewal extension rule, −3 d/−1 d reminders, admin price config wired to the app. | Duplicate/replayed callbacks proven harmless in tests; sandbox purchase activates exactly 30 days; early renewal extends from current expiry; failed verify changes nothing. |
| **5 — Notifications, admin, polish, release** | FCM adapter + in-app notification completeness, admin API hardening, report/block moderation flow, rate-limit tuning, backup/runbooks, store builds (Bazaar/Myket), release checklist. | Release checklist signed off: provider keys configured per README, backups restored in a drill, lint/CI green, store listings prepared; known limitations documented. |

**Risks & notes.**

- **FCM unreliability in Iran** — mitigated by design (A8): WS + in-app notifications + WorkManager sync are the reliable path; push is decoration. Do not let any phase quietly make FCM load-bearing.
- **Absence of Google Play Services** on many Iranian devices — no hard Play Services dependency anywhere: location has a `LocationManager` fallback, maps are Neshan/MapLibre (Q2), distribution is Bazaar/Myket-first (Q8). Test on a device without Play Services before release.
- **PostGIS operations** — the whole geo story depends on the PostGIS image/version in compose and on the VPS; pin versions, include the extension in the migration (done in the draft), and back up with the extension available on the restore target.
- **Gateway sandbox access** — Zarinpal (default, Q4) sandbox/merchant approval is on saleh's account and can take days; Phase 4 scheduling must start the merchant application early. Until then the mock gateway implements the identical interface and callback shape.
- **SMS delivery cost/abuse** — OTP is the login; rate limits + attempt caps (§4.4) are a billing control, not just security. Kavenegar (default, Q3) verify-lookup pricing should be confirmed by saleh before Phase 1 locks the adapter.
- **Approximate-location boundary effects** — the ≤500 m offset can push a listing across a buyer's radius edge visually; the authoritative offer gate uses exact geo (§6.3) so nobody is wrongly blocked, but the UI copy must say distances are approximate (it does, Section 8).
- **Race conditions are the product risk** — ranking, award and payment activation are all concurrency-sensitive; the schema (partial unique indexes, `deals` uniqueness, payment authority uniqueness) plus row locks are designed so the database, not application care, guarantees the invariants. The Phase 1 integration tests must attack exactly these races.

---

> ## STOP — Phase 0 ends here
>
> **No production code has been written.** This package contains only the design document, a draft SQL migration and a draft OpenAPI contract.
>
> **Approval needed on:**
> 1. The **8 open questions** in Section 3 — answer individually, or say "accept all defaults".
> 2. The **architecture** in Section 4 (chi, pgx+sqlc, Redis roles, worker model, provider defaults).
> 3. The **DB schema** in Section 6 and `migrations/0001_init.*.sql`.
> 4. The **OpenAPI contract** in Section 7 and `api/openapi.yaml`.
> 5. The **screen lists** in Section 8.
>
> On approval, Phase 1 (Go backend + tests + docker-compose) begins. Nothing in Phase 1 will silently change a default recorded here — changes come back as questions.
