-- +goose Up
-- Türkiye's first stores, for the en-tr market (market.TR, still Pending:
-- read every day, not on the site). Checked on 3 Dec 2026 with one signed
-- /meta.json request each from the server: Shopify, based in Türkiye, TRY,
-- shipping only to Türkiye, so no other market reads them. Their shop ids
-- (7082097, 15048590, 78620164269, 9561562) match no store already here.
-- Petra also sells its bakery's bread and pastry (vendor "Mitte Brot"):
-- look at what the filters let through after the first read.
INSERT INTO roasters (slug, name, base_url) VALUES
    ('petra', 'Petra Roasting Co.', 'https://petracoffee.com'),
    ('montag', 'Montag Coffee', 'https://montagcoffee.com'),
    ('federal', 'Federal Coffee', 'https://federal.coffee'),
    ('coffee-sapiens', 'Coffee Sapiens', 'https://coffeesapiens.com');

-- +goose Down
DELETE FROM roasters WHERE slug IN ('petra', 'montag', 'federal', 'coffee-sapiens');
