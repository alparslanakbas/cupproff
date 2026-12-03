package db_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/alparslanakbas/cupproof/internal/db"
)

// A coffee's price has moved once an offer in the store's own currency has had
// two prices; a converted price that follows the exchange rate doesn't count,
// nor does a single price. Only moved coffees are in the sitemap; the others
// go to the temporary list of pages that turned noindex (4 Dec 2026).
func TestAPriceMovesOnlyInTheStoresOwnCurrency(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := db.New(pool)
	roaster, err := q.RoasterBySlug(ctx, "perc") // seeded by migration 00002
	if err != nil {
		t.Fatal(err)
	}
	// A euro store, also selling in the US through Shopify Markets.
	if _, err := pool.Exec(ctx, "UPDATE roasters SET currency = 'EUR' WHERE id = $1", roaster.ID); err != nil {
		t.Fatal(err)
	}
	coffee := func(handle string) int64 {
		id, err := q.UpsertCoffee(ctx, db.UpsertCoffeeParams{RoasterID: roaster.ID, Handle: handle, Slug: "perc-" + handle, Title: handle})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	offer := func(coffeeID int64, market, currency string) int64 {
		id, err := q.UpsertOffer(ctx, db.UpsertOfferParams{CoffeeID: coffeeID, Market: market, WeightGrams: 1000, SizeLabel: "1 kg", Currency: currency, VariantID: 1})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	now := time.Now().UTC().Add(-time.Minute)
	prices := func(offerID int64, minor ...int64) { // one a day, the last one today
		for i, p := range minor {
			at := pgtype.Timestamptz{Time: now.AddDate(0, 0, i-len(minor)+1), Valid: true}
			if err := q.InsertPricePoint(ctx, db.InsertPricePointParams{OfferID: offerID, SeenAt: at, PriceMinor: p, Available: true}); err != nil {
				t.Fatal(err)
			}
		}
	}
	cut := coffee("own-cut") // the store cut its euro price
	prices(offer(cut, "en-eu", "EUR"), 4000, 3600)
	rate := coffee("rate-only") // only the converted dollar price moved
	prices(offer(rate, "en-eu", "EUR"), 3940, 3940)
	prices(offer(rate, "en-us", "USD"), 4600, 4500)
	flat := coffee("flat") // one price so far
	prices(offer(flat, "en-eu", "EUR"), 3000)

	if _, err := q.RefreshOfferSummaries(ctx); err != nil {
		t.Fatal(err)
	}
	if n, err := q.RefreshCoffeeMoved(ctx); err != nil || n != 1 {
		t.Fatalf("refresh moved: %d coffees, err %v; want 1", n, err)
	}
	if n, err := q.RefreshCoffeeMoved(ctx); err != nil || n != 0 {
		t.Fatalf("second refresh: %d coffees, err %v; want 0 (a moved price stays moved)", n, err)
	}
	slugs := func(moved bool) string {
		rows, err := q.SitemapCoffees(ctx, db.SitemapCoffeesParams{Market: "en-eu", Moved: moved})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range rows {
			out = append(out, r.Slug)
		}
		return strings.Join(out, " ")
	}
	if got := slugs(true); got != "perc-own-cut" {
		t.Errorf("sitemap: %q, want only the coffee whose own price moved", got)
	}
	if got := slugs(false); got != "perc-flat perc-rate-only" {
		t.Errorf("not moved: %q, want the flat and the rate-only coffees", got)
	}
	c, err := q.CoffeeBySlug(ctx, "perc-own-cut")
	if err != nil || !c.PriceMoved {
		t.Errorf("CoffeeBySlug: price_moved %v, err %v; want true", c.PriceMoved, err)
	}
}
