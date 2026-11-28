-- seed_draft.sql — Phase 0 DRAFT seed (materials catalog + app_config).
-- NOT a migration: migrations stay environment-neutral and re-runnable in
-- tests/CI, while catalog/config content changes without schema changes
-- (PHASE-0.md §6). Phase 1 turns this into the real seed, loaded by a seed
-- command. Idempotent: safe to run more than once.

INSERT INTO materials (slug, name_fa, name_en, icon, min_increment_per_kg, sort_order) VALUES
    ('cardboard',       'مقوا',            'Cardboard',       'icon_cardboard', 100, 10),
    ('paper',           'کاغذ',            'Paper',           'icon_paper',     100, 20),
    ('iron',            'آهن',             'Iron',            'icon_iron',      100, 30),
    ('aluminum',        'آلومینیوم',       'Aluminum',        'icon_aluminum',  100, 40),
    ('copper',          'مس',              'Copper',          'icon_copper',    100, 50),
    ('brass',           'برنج',            'Brass',           'icon_brass',     100, 60),
    ('stainless-steel', 'استیل',           'Stainless steel', 'icon_steel',     100, 70),
    ('plastic',         'پلاستیک',         'Plastic',         'icon_plastic',   100, 80),
    ('glass',           'شیشه',            'Glass',           'icon_glass',     100, 90),
    ('e-waste',         'ضایعات الکترونیکی', 'E-waste',       'icon_ewaste',    100, 100),
    ('batteries',       'باتری',           'Batteries',       'icon_battery',   100, 110),
    ('tires',           'لاستیک',          'Tires',           'icon_tire',      100, 120)
ON CONFLICT (slug) DO NOTHING;

INSERT INTO app_config (key, value) VALUES
    ('subscription_price_toman',        '1000000'),
    ('subscription_period_days',        '30'),
    ('max_active_listings_per_seller',  '10'),
    ('listing_hard_expiry_hours',       '24'),
    ('bidding_windows_minutes',         '15,30,60,120')
ON CONFLICT (key) DO NOTHING;
