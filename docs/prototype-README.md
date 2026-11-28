# ضایعات‌یار (ZayatYar) — Scrap & Recycling Marketplace MVP

خرید و فروش ضایعات و بازیافت **بدون کارمزد** برای فروشنده. Brand name is a placeholder and can be renamed.

Two native Kotlin Android apps + one Go backend:

| Part | Location |
|---|---|
| Backend (Go, stdlib-only) | `~/workspace/scrap-platform/backend` |
| Seller app (Kotlin) | `~/workspace/scrap-seller-app` → APK `~/workspace/your_files/ScrapSeller.apk` |
| Buyer app (Kotlin) | `~/workspace/scrap-buyer-app` → APK `~/workspace/your_files/ScrapBuyer.apk` |

## How it works

1. **Seller** (regular user) sets their location on the map and posts a listing: scrap type (کارتن، آهن، پلاستیک، کاغذ، مس، آلومینیوم، شیشه، باتری، ضایعات الکترونیکی، فلزات مخلوط), estimated weight (kg), description, address.
2. **Buyer** (truck driver) sees nearby open listings on a map / list, and bids a **price per kg (تومان)**. Estimated total = price_per_kg × weight is shown automatically.
3. The **highest bid wins**: the seller accepts a bid → the listing becomes `assigned` and **both phone numbers are revealed** (they are hidden before acceptance) so they can coordinate pickup. The deal is paid **offline in cash**; either party marks it `completed`.
4. **Buyer subscription: ۱٬۰۰۰٬۰۰۰ تومان / month.** Bidding is blocked (HTTP 402) without an active subscription. v1 uses a mock payment that activates 30 days. Sellers never pay commission.

## Backend

Go stdlib-only modular monolith (in-memory store; full Postgres schema in `backend/migrations/0001_init.sql`). Port **8090** (8080 is shared with other demos).

```bash
export PATH=$HOME/workspace/tools/go/bin:$PATH
cd ~/workspace/scrap-platform/backend
go build ./... && go vet ./...
PORT=8090 go run ./cmd/api      # or: go build -o scrap-api ./cmd/api && PORT=8090 ./scrap-api
```

### API (`/api/v1`, JWT Bearer auth, email+password)

- `POST /auth/register` — `{name, email, password, role: seller|buyer, phone, vehicle?}`
- `POST /auth/login`, `GET /me`
- `GET /scrap-types` — Persian catalog of 10 scrap types
- `POST /listings` (seller), `GET /listings?type=&status=&lat=&lng=&radius_km=` (haversine nearby), `GET /listings/{id}`
- `POST /listings/{id}/bids` (buyer, **subscription required**), `GET /listings/{id}/bids` (owner sees all sorted desc; buyer sees own)
- `POST /listings/{id}/accept/{bid_id}` (owner only → assigned, phones revealed)
- `POST /listings/{id}/complete`, `POST /listings/{id}/cancel`
- `GET /my/bids` (buyer)
- `GET /subscription`, `POST /subscription/pay-mock` (buyer → active +30 days, 1,000,000 تومان)

Money convention: integer تومان everywhere (price_per_kg, total_toman).

### Demo logins (all `Password1!`)

| Role | Email | Notes |
|---|---|---|
| Seller | `sara@example.com` | سارا محمدی — owns seed listings |
| Seller | `mina@example.com` | مینا رضایی |
| Buyer, subscription **active** | `buyer@example.com` | علی راننده — can bid |
| Buyer, subscription **expired** | `oldbuyer@example.com` | رضا خریدار — bids blocked (402) until pay-mock |

Seed: 6 listings around Tehran (cardboard 120kg, iron 850kg, plastic 200kg, copper 45kg, paper 300kg, battery 90kg).

## Android apps

Native Kotlin, framework-only, Persian RTL, green recycling theme (cream background, white rounded cards). Map is **OpenStreetMap via WebView + Leaflet** (no Google Maps / no API key); a full list view always works as fallback. Seller picks location by tapping the map (coordinates prefill the create form, still editable). Server URL is configurable in the Profile tab (default `http://10.0.2.2:8090` for the emulator; set it to the demo tunnel/LAN URL on a real phone).

- Seller tabs: خانه (my listings) • نقشه • ＋ ثبت ضایعات • پیشنهادها (bids, accept, buyer phone, تکمیل معامله) • پروفایل
- Buyer tabs: خانه (nearby listings + type filter + bid) • نقشه (pins) • پیشنهادهای من (won deals show seller phone) • اشتراک (status, expiry, mock pay) • پروفایل (truck info, server URL)

Rebuild (manual aapt2+kotlinc+d8 pipeline, same as the Collab app — do not use Gradle):

```bash
cd ~/workspace/scrap-seller-app && bash build.sh   # -> ScrapSeller.apk
cd ~/workspace/scrap-buyer-app && bash build.sh    # -> ScrapBuyer.apk
```

Min Android 8.0 (SDK 26), target SDK 34. Debug-signed.

## Caveats

- APKs are **not** emulator/phone tested (no KVM on the VM); install on a phone is the first live test.
- Backend store is in-memory: restarting it reseeds the demo data.
- Payments, OTP, push notifications and a real map SDK are out of scope for v1.
- Nothing is pushed to GitHub (saleh's rule: push only on his explicit tap).
