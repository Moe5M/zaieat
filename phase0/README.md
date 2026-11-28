# Phase 0 — ZayatYar («ضایعات‌یار») Design Package

This folder is the **Phase 0 deliverable** for the production scrap & recycling marketplace («خرید و فروش ضایعات و بازیافت بدون کارمزد»): the design that must be approved **before** any production code is written.

It is not the earlier v1 prototype. The prototype (Go stdlib / in-memory, in `../backend` and `~/workspace/scrap-*-app`) was a same-day validation demo; this package designs its replacement — a new monorepo with a layered Go backend (chi, PostgreSQL+PostGIS, Redis), phone+OTP auth, timed bidding with a single-winner guarantee, a real subscription-payment flow, and one multi-module Kotlin/Compose Android project with separate seller and buyer apps. See `PHASE-0.md` §0 for the full prototype-vs-production comparison.

## Files

| File | What it is |
|---|---|
| `PHASE-0.md` | The complete design document: restated understanding, numbered assumptions (each with a chosen default), **8 open questions**, architecture + provider justifications + key flows, monorepo layout, DB schema summary with the indexes that enforce the bidding rules, OpenAPI summary + WebSocket contract, screen lists for both apps (~13 seller, ~14 buyer), phase plan for Phases 1–5, risks. Ends with a STOP box. |
| `migrations/0001_init.up.sql` | Draft first migration: PostGIS/pgcrypto extensions, 5 enum types, 21 tables, GiST geo indexes, the partial unique index for one active offer per buyer per listing, the partial unique deal index for one live winner per listing, payment/idempotency uniqueness, `updated_at` trigger. Validated with pglast (real PostgreSQL grammar, libpg_query): 63 statements parse clean. |
| `migrations/0001_init.down.sql` | Exact reverse of the up migration (28 statements, parse-validated). Extensions intentionally left installed. |
| `migrations/seed_draft.sql` | Draft seed kept **out** of the migration on purpose: the 12-material catalog (مقوا، کاغذ، آهن، آلومینیوم، مس، برنج، استیل، پلاستیک، شیشه، ضایعات الکترونیکی، باتری، لاستیک) and `app_config` defaults, incl. `subscription_price_toman = 1000000`. Idempotent (`ON CONFLICT DO NOTHING`); Phase 1 turns it into the real seed command. |
| `api/openapi.yaml` | OpenAPI 3.0.3 contract: 49 paths, 24 schemas (User, BuyerProfile, SellerLocation, Material, Listing public/owner views, Offer, Deal/DealDetail, Subscription, Payment, Rating, Error, Paginated…). Validated with PyYAML **and** `openapi-spec-validator` (valid). Exact location and phone exist only in the deal-detail schema, by construction. |

## How to review (suggested order)

1. **`PHASE-0.md` §1–§2** — check the restated understanding and the assumptions/defaults. Anything wrong here is cheap to fix now and expensive later.
2. **§3 — the 8 open questions.** Each has a proposed default. You can answer them one by one, or reply **"accept all defaults"** and only flag disagreements. The eight, in short:
   1. App name/brand + applicationIds (default: ضایعات‌یار / ZayatYar, `ir.zayatyar.seller` / `ir.zayatyar.buyer`)
   2. Map provider (default: Neshan primary, MapLibre+OSM fallback, behind `MapProvider`)
   3. SMS provider (default: Kavenegar)
   4. Payment gateway (default: Zarinpal)
   5. Minimum offer increment (default: per-material flat 100 Toman/kg, admin-editable)
   6. Early-accept + extension rules (default: early-accept = atomic award; one free extension, 24 h hard cap)
   7. Buyer trial/grace (default: no trial, browse-only; won deals stay accessible forever)
   8. Hosting + store accounts (default: Iranian VPS + Docker; Cafe Bazaar/Myket accounts in your name)
3. **§4 + §6** — architecture and schema, especially the bidding-rule enforcement (row locks, partial unique indexes, `deals` uniqueness) and the approximate-location design (deterministic 300–500 m HMAC offset, exact geo only to the winner).
4. **§7 + `api/openapi.yaml`** — the API surface your apps will be built against.
5. **§8** — screen lists: confirm nothing you expect is missing and nothing extra crept in.

## What approval unlocks

Saying "Phase 0 approved" (with any changes to the defaults) starts **Phase 1 only**: the Go backend (auth, materials, locations, listings, offers/bidding, realtime, award worker) with unit + integration tests and docker-compose, per the exit criteria in `PHASE-0.md` §9. Phases 2–5 (seller app, buyer app, payments, notifications/admin/release) each stop for approval in the same way.

Nothing has been pushed to GitHub, and no file outside this `phase0/` folder has been modified.
