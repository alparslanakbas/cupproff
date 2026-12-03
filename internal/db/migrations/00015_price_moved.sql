-- +goose Up
-- Product pages are indexed only once the coffee's price has moved (4 Dec
-- 2026). Search impressions fell from ~450 a day to near zero on 12 Nov and
-- have stayed there; on 11 Nov only 61 of the 5,376 coffee pages and 61 of
-- the 4,912 tea pages had ever shown a price change in the store's own
-- currency, so nearly every product page was a flat line beside the store's
-- own page. The Turkish sister site, whose visibility held, had 34% on 24 Oct
-- and 45% on 11 Nov. A coffee whose price moves gets its page indexed at the
-- next scrape.
ALTER TABLE coffees ADD COLUMN price_moved boolean NOT NULL DEFAULT false;

-- Filled now, so the pages change with this deploy rather than at the next
-- scrape; queries.sql RefreshCoffeeMoved keeps it after every scrape.
UPDATE coffees c SET price_moved = true
WHERE EXISTS (
    SELECT 1
    FROM offers o
    JOIN roasters r ON r.id = c.roaster_id
    WHERE o.coffee_id = c.id AND o.currency = r.currency
      AND (SELECT count(DISTINCT p.price_minor) FROM price_points p WHERE p.offer_id = o.id) > 1);

-- +goose Down
ALTER TABLE coffees DROP COLUMN price_moved;
