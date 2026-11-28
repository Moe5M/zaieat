# ضایعات‌یار (ZayatYar) — Scrap & Recycling Marketplace

خرید و فروش ضایعات و بازیافت **بدون کارمزد** — buy and sell scrap with zero commission.

A marketplace for Iran with two Android apps and one Go backend:

- **Seller app** (`app-seller/`) — regular users pin their location on a map and list scrap
  (cardboard, iron, plastic, copper, …) with an estimated weight.
- **Buyer app** (`app-buyer/`) — truck drivers / scrap collectors see nearby listings on a map
  and offer a price per kg. The highest offer wins; the buyer collects the scrap and pays the
  seller directly (cash/transfer at pickup — the platform never handles scrap money).
- **Backend** (`backend/`) — Go REST API: listings, offers/bidding, and the buyer subscription.

**Business model:** no commission, ever. The only revenue is a monthly **buyer subscription of
1,000,000 Toman per 30 days** (admin-configurable). Without an active subscription a buyer can
browse but cannot place offers.

## Status

This repository currently contains the **working v1 prototype** (built 2026-11-28): a Go
stdlib-only backend with an in-memory store, and two native-Kotlin apps built with a manual
aapt2/kotlinc pipeline. It was smoke-tested live end-to-end (create listing → bid →
subscription gate → accept → phones revealed → complete). Demo logins and run instructions are
in [`docs/prototype-README.md`](docs/prototype-README.md).

The **production build** follows the phased spec (PostgreSQL + PostGIS, Redis, phone + SMS OTP,
Jetpack Compose multi-module Android, Neshan/MapLibre maps, Iranian payment gateway). Its
Phase 0 design package (architecture, DB schema, OpenAPI contract, screen lists) lives in
`phase0/` and is the basis for Phase 1+.

## Layout

```text
backend/     Go API (prototype: cmd/api, internal/store, internal/httpapi, migrations/)
app-seller/  Seller Android app (native Kotlin, ir.zayatyar.seller)
app-buyer/   Buyer Android app (native Kotlin, ir.zayatyar.buyer)
docs/        Prototype README with demo logins and run instructions
phase0/      Production Phase 0 design package (added on approval track)
```
