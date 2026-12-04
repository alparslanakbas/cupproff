-- +goose Up
-- AO Tea (aotea.store), a Japanese tea and Chinese tea shop in Portugal that
-- asked to be listed (13 Nov 2026). Checked on 4 Dec 2026 with signed requests
-- from the server: Shopify, EUR, ships to Germany and 20 other countries, shop
-- id 92997943563 (no store here has it). Its catalog read through ToOffers as
-- a tea house: 51 products, 90 offers, all teas (matcha included: the tea
-- filters don't drop it, only its whisks, scoops and bowls); the five vintage
-- chawan bowls state no weight and are skipped.
INSERT INTO roasters (slug, name, base_url, kind) VALUES
    ('ao-tea', 'AO Tea', 'https://aotea.store', 'tea');

-- +goose Down
DELETE FROM roasters WHERE slug = 'ao-tea';
