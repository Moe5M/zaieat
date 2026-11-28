-- 0001_init.up.sql — ZayatYar production schema (Phase 0 draft)
-- Target: PostgreSQL 15+ with PostGIS. Money is BIGINT Toman everywhere.
-- Seed data (materials catalog, app_config) is NOT in this migration;
-- see seed_draft.sql — migrations stay environment-neutral (PHASE-0.md §6).

CREATE EXTENSION IF NOT EXISTS postgis;
CREATE EXTENSION IF NOT EXISTS pgcrypto;

-- ---------------------------------------------------------------------------
-- Enum types
-- ---------------------------------------------------------------------------
CREATE TYPE user_status AS ENUM ('active', 'suspended');
CREATE TYPE listing_status AS ENUM ('draft', 'open', 'awarded', 'completed', 'expired', 'cancelled');
CREATE TYPE offer_status AS ENUM ('active', 'won', 'lost', 'lost_no_show');
CREATE TYPE deal_status AS ENUM ('awarded', 'completed', 'cancelled', 'no_show');
CREATE TYPE payment_status AS ENUM ('created', 'redirected', 'verified', 'failed', 'cancelled');

-- ---------------------------------------------------------------------------
-- updated_at trigger
-- ---------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- ---------------------------------------------------------------------------
-- Users & auth
-- ---------------------------------------------------------------------------
CREATE TABLE users (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    phone        TEXT NOT NULL UNIQUE,
    display_name TEXT NOT NULL DEFAULT '',
    status       user_status NOT NULL DEFAULT 'active',
    is_admin     BOOLEAN NOT NULL DEFAULT FALSE,
    rating_avg   NUMERIC(3, 2) NOT NULL DEFAULT 0,
    rating_count INT NOT NULL DEFAULT 0,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE refresh_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash   TEXT NOT NULL UNIQUE,
    expires_at   TIMESTAMPTZ NOT NULL,
    revoked_at   TIMESTAMPTZ,
    replaced_by  UUID REFERENCES refresh_tokens (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_refresh_tokens_user ON refresh_tokens (user_id);

CREATE TABLE buyer_profiles (
    user_id             UUID PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    vehicle_type        TEXT NOT NULL DEFAULT '',
    vehicle_capacity_kg INT CHECK (vehicle_capacity_kg IS NULL OR vehicle_capacity_kg > 0),
    plate               TEXT NOT NULL DEFAULT '',
    base_geo            GEOGRAPHY(Point, 4326),
    service_radius_km   INT NOT NULL DEFAULT 10 CHECK (service_radius_km BETWEEN 1 AND 100),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_buyer_profiles_base_geo ON buyer_profiles USING GIST (base_geo);

CREATE TABLE seller_locations (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    label        TEXT NOT NULL,
    address_note TEXT NOT NULL DEFAULT '',
    geo          GEOGRAPHY(Point, 4326) NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_seller_locations_seller ON seller_locations (seller_id);
CREATE INDEX idx_seller_locations_geo ON seller_locations USING GIST (geo);

-- ---------------------------------------------------------------------------
-- Catalog & config
-- ---------------------------------------------------------------------------
CREATE TABLE materials (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug                  TEXT NOT NULL UNIQUE,
    name_fa               TEXT NOT NULL,
    name_en               TEXT NOT NULL,
    icon                  TEXT NOT NULL DEFAULT '',
    is_active             BOOLEAN NOT NULL DEFAULT TRUE,
    min_increment_per_kg  BIGINT NOT NULL DEFAULT 100 CHECK (min_increment_per_kg >= 0),
    sort_order            INT NOT NULL DEFAULT 0,
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE app_config (
    key        TEXT PRIMARY KEY,
    value      TEXT NOT NULL,
    updated_by UUID REFERENCES users (id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ---------------------------------------------------------------------------
-- Listings
-- ---------------------------------------------------------------------------
CREATE TABLE listings (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    seller_id          UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    location_id        UUID REFERENCES seller_locations (id) ON DELETE SET NULL,
    geo_exact          GEOGRAPHY(Point, 4326) NOT NULL,
    geo_public         GEOGRAPHY(Point, 4326) NOT NULL,
    address_note       TEXT NOT NULL DEFAULT '',
    note               TEXT NOT NULL DEFAULT '',
    preferred_pickup_at TIMESTAMPTZ,
    status             listing_status NOT NULL DEFAULT 'draft',
    window_minutes     INT NOT NULL CHECK (window_minutes IN (15, 30, 60, 120)),
    published_at       TIMESTAMPTZ,
    bidding_ends_at    TIMESTAMPTZ,
    expires_at         TIMESTAMPTZ,
    extensions_used    INT NOT NULL DEFAULT 0 CHECK (extensions_used BETWEEN 0 AND 1),
    awarded_offer_id   UUID,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_listings_seller ON listings (seller_id);
CREATE INDEX idx_listings_status_ends ON listings (status, bidding_ends_at);
CREATE INDEX idx_listings_geo_public ON listings USING GIST (geo_public);
CREATE INDEX idx_listings_geo_exact ON listings USING GIST (geo_exact);

CREATE TABLE listing_items (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id   UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    material_id  UUID NOT NULL REFERENCES materials (id),
    estimated_kg NUMERIC(12, 2) NOT NULL CHECK (estimated_kg > 0),
    UNIQUE (listing_id, material_id)
);
CREATE INDEX idx_listing_items_listing ON listing_items (listing_id);

CREATE TABLE listing_photos (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    object_key TEXT NOT NULL,
    sort_order SMALLINT NOT NULL CHECK (sort_order BETWEEN 0 AND 2),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (listing_id, sort_order)
);

-- ---------------------------------------------------------------------------
-- Offers
-- ---------------------------------------------------------------------------
CREATE TABLE offers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id      UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    buyer_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    status          offer_status NOT NULL DEFAULT 'active',
    total_toman     BIGINT NOT NULL CHECK (total_toman > 0),
    idempotency_key TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_offers_listing ON offers (listing_id);
CREATE INDEX idx_offers_buyer ON offers (buyer_id);
CREATE INDEX idx_offers_listing_rank ON offers (listing_id, total_toman DESC, created_at ASC);
-- One ACTIVE offer per buyer per listing — enforced by the database.
CREATE UNIQUE INDEX uq_offers_active_per_buyer
    ON offers (listing_id, buyer_id) WHERE status = 'active';

ALTER TABLE listings
    ADD CONSTRAINT fk_listings_awarded_offer
    FOREIGN KEY (awarded_offer_id) REFERENCES offers (id) ON DELETE SET NULL;

CREATE TABLE offer_items (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    offer_id             UUID NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    listing_item_id      UUID NOT NULL REFERENCES listing_items (id) ON DELETE CASCADE,
    price_per_kg_toman   BIGINT NOT NULL CHECK (price_per_kg_toman > 0),
    UNIQUE (offer_id, listing_item_id)
);
CREATE INDEX idx_offer_items_offer ON offer_items (offer_id);

-- ---------------------------------------------------------------------------
-- Deals
-- ---------------------------------------------------------------------------
CREATE TABLE deals (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    listing_id          UUID NOT NULL REFERENCES listings (id) ON DELETE CASCADE,
    offer_id            UUID NOT NULL UNIQUE REFERENCES offers (id),
    seller_id           UUID NOT NULL REFERENCES users (id),
    buyer_id            UUID NOT NULL REFERENCES users (id),
    agreed_total_toman  BIGINT NOT NULL CHECK (agreed_total_toman > 0),
    actual_total_toman  BIGINT CHECK (actual_total_toman IS NULL OR actual_total_toman >= 0),
    status              deal_status NOT NULL DEFAULT 'awarded',
    awarded_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- At most one live/finished deal per listing: a second winner is impossible.
-- (A no_show/cancelled deal frees the listing for re-award — PHASE-0.md §6.2.)
CREATE UNIQUE INDEX uq_deals_live_per_listing
    ON deals (listing_id) WHERE status IN ('awarded', 'completed');
CREATE INDEX idx_deals_seller ON deals (seller_id);
CREATE INDEX idx_deals_buyer ON deals (buyer_id);

CREATE TABLE deal_items (
    id                       UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id                  UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    listing_item_id          UUID NOT NULL REFERENCES listing_items (id),
    actual_kg                NUMERIC(12, 2) CHECK (actual_kg IS NULL OR actual_kg >= 0),
    final_price_per_kg_toman BIGINT CHECK (final_price_per_kg_toman IS NULL OR final_price_per_kg_toman > 0),
    UNIQUE (deal_id, listing_item_id)
);

-- ---------------------------------------------------------------------------
-- Subscriptions & payments
-- ---------------------------------------------------------------------------
CREATE TABLE subscriptions (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    buyer_id   UUID NOT NULL UNIQUE REFERENCES users (id) ON DELETE CASCADE,
    starts_at  TIMESTAMPTZ NOT NULL,
    ends_at    TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);
-- Active state is derived: ends_at > now(). No status column to drift.

CREATE TABLE payments (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    buyer_id         UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    subscription_id  UUID REFERENCES subscriptions (id) ON DELETE SET NULL,
    amount_toman     BIGINT NOT NULL CHECK (amount_toman > 0),
    amount_rial      BIGINT CHECK (amount_rial IS NULL OR amount_rial > 0),
    gateway          TEXT NOT NULL,
    gateway_authority TEXT UNIQUE,
    gateway_ref_id   TEXT,
    idempotency_key  TEXT NOT NULL UNIQUE,
    status           payment_status NOT NULL DEFAULT 'created',
    paid_at          TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_payments_buyer ON payments (buyer_id, created_at DESC);

-- ---------------------------------------------------------------------------
-- Ratings, devices, notifications, abuse, audit, idempotency
-- ---------------------------------------------------------------------------
CREATE TABLE ratings (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    deal_id    UUID NOT NULL REFERENCES deals (id) ON DELETE CASCADE,
    rater_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    ratee_id   UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    score      SMALLINT NOT NULL CHECK (score BETWEEN 1 AND 5),
    comment    TEXT,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (deal_id, rater_id),
    CHECK (rater_id <> ratee_id)
);

CREATE TABLE device_tokens (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    platform     TEXT NOT NULL DEFAULT 'android',
    token        TEXT NOT NULL UNIQUE,
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_device_tokens_user ON device_tokens (user_id);

CREATE TABLE notifications (
    id         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id    UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    type       TEXT NOT NULL,
    payload    JSONB NOT NULL DEFAULT '{}'::jsonb,
    read_at    TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_notifications_user_unread ON notifications (user_id, created_at DESC) WHERE read_at IS NULL;

CREATE TABLE reports (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reporter_id      UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reported_user_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    listing_id       UUID REFERENCES listings (id) ON DELETE SET NULL,
    reason           TEXT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'open',
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE blocks (
    blocker_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    blocked_id UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (blocker_id, blocked_id),
    CHECK (blocker_id <> blocked_id)
);

CREATE TABLE audit_log (
    id          BIGSERIAL PRIMARY KEY,
    actor_id    UUID REFERENCES users (id) ON DELETE SET NULL,
    action      TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id   UUID,
    payload     JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_audit_log_entity ON audit_log (entity_type, entity_id);

CREATE TABLE idempotency_keys (
    user_id        UUID NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint       TEXT NOT NULL,
    key            TEXT NOT NULL,
    request_hash   TEXT NOT NULL,
    response_status INT,
    response_body  JSONB,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, endpoint, key)
);

-- ---------------------------------------------------------------------------
-- updated_at triggers
-- ---------------------------------------------------------------------------
CREATE TRIGGER trg_users_updated_at BEFORE UPDATE ON users
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_buyer_profiles_updated_at BEFORE UPDATE ON buyer_profiles
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_seller_locations_updated_at BEFORE UPDATE ON seller_locations
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_materials_updated_at BEFORE UPDATE ON materials
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_app_config_updated_at BEFORE UPDATE ON app_config
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_listings_updated_at BEFORE UPDATE ON listings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_offers_updated_at BEFORE UPDATE ON offers
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_deals_updated_at BEFORE UPDATE ON deals
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_subscriptions_updated_at BEFORE UPDATE ON subscriptions
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_payments_updated_at BEFORE UPDATE ON payments
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER trg_ratings_updated_at BEFORE UPDATE ON ratings
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();
