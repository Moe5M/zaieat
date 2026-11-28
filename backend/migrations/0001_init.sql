-- ضایعات‌یار — Postgres schema (the demo runtime uses the in-memory store;
-- this schema mirrors it for production).
CREATE TABLE users (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL UNIQUE,
    phone TEXT NOT NULL DEFAULT '',
    role TEXT NOT NULL CHECK (role IN ('seller','buyer')),
    vehicle TEXT NOT NULL DEFAULT '',
    pass_hash TEXT NOT NULL,
    pass_salt TEXT NOT NULL,
    subscription_expires_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE listings (
    id TEXT PRIMARY KEY,
    seller_id TEXT NOT NULL REFERENCES users(id),
    type TEXT NOT NULL,
    title TEXT NOT NULL,
    weight_kg DOUBLE PRECISION NOT NULL CHECK (weight_kg > 0),
    description TEXT NOT NULL DEFAULT '',
    lat DOUBLE PRECISION NOT NULL DEFAULT 0,
    lng DOUBLE PRECISION NOT NULL DEFAULT 0,
    address TEXT NOT NULL DEFAULT '',
    status TEXT NOT NULL DEFAULT 'open' CHECK (status IN ('open','assigned','completed','cancelled')),
    assigned_bid_id TEXT,
    assigned_buyer_id TEXT REFERENCES users(id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX listings_status_idx ON listings(status);
CREATE INDEX listings_type_idx ON listings(type);
CREATE INDEX listings_geo_idx ON listings(lat, lng);

CREATE TABLE bids (
    id TEXT PRIMARY KEY,
    listing_id TEXT NOT NULL REFERENCES listings(id),
    buyer_id TEXT NOT NULL REFERENCES users(id),
    price_per_kg BIGINT NOT NULL CHECK (price_per_kg > 0), -- toman
    total_toman BIGINT NOT NULL,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','accepted','rejected')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX bids_listing_idx ON bids(listing_id, price_per_kg DESC);

CREATE TABLE subscription_payments (
    id TEXT PRIMARY KEY,
    buyer_id TEXT NOT NULL REFERENCES users(id),
    amount BIGINT NOT NULL, -- toman, 1000000 per month
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
