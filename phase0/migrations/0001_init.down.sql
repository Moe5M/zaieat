-- 0001_init.down.sql — reverse of 0001_init.up.sql (Phase 0 draft)
-- Drops everything the up migration created, in dependency order.

DROP TABLE IF EXISTS idempotency_keys;
DROP TABLE IF EXISTS audit_log;
DROP TABLE IF EXISTS blocks;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS notifications;
DROP TABLE IF EXISTS device_tokens;
DROP TABLE IF EXISTS ratings;
DROP TABLE IF EXISTS payments;
DROP TABLE IF EXISTS subscriptions;
DROP TABLE IF EXISTS deal_items;
DROP TABLE IF EXISTS deals;
DROP TABLE IF EXISTS offer_items;
DROP TABLE IF EXISTS offers;
DROP TABLE IF EXISTS listing_photos;
DROP TABLE IF EXISTS listing_items;
DROP TABLE IF EXISTS listings;
DROP TABLE IF EXISTS app_config;
DROP TABLE IF EXISTS materials;
DROP TABLE IF EXISTS seller_locations;
DROP TABLE IF EXISTS buyer_profiles;
DROP TABLE IF EXISTS refresh_tokens;
DROP TABLE IF EXISTS users;

DROP FUNCTION IF EXISTS set_updated_at();

DROP TYPE IF EXISTS payment_status;
DROP TYPE IF EXISTS deal_status;
DROP TYPE IF EXISTS offer_status;
DROP TYPE IF EXISTS listing_status;
DROP TYPE IF EXISTS user_status;

-- Extensions are intentionally left installed: other migrations/schemas on the
-- same database may rely on postgis/pgcrypto. Remove manually if required:
-- DROP EXTENSION IF EXISTS postgis; DROP EXTENSION IF EXISTS pgcrypto;
