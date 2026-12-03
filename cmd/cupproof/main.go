// Command cupproof runs the site and its database migrations.
//
//	cupproof serve     serve the site
//	cupproof migrate   apply database migrations
//	cupproof scrape [-only a,b]  read active roasters once, store the prices, refresh summaries
//	cupproof refresh   recompute the offer summaries from the price history
//
// Configuration comes from the environment (DATABASE_URL, SITE_URL, ADDR, and
// for scrape the optional WEB_BOT_AUTH_KEY); a local .env file is read when
// present, never required.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/alparslanakbas/cupproof/internal/affiliate"
	"github.com/alparslanakbas/cupproof/internal/db"
	"github.com/alparslanakbas/cupproof/internal/ingest"
	"github.com/alparslanakbas/cupproof/internal/market"
	"github.com/alparslanakbas/cupproof/internal/scrape"
	"github.com/alparslanakbas/cupproof/internal/shopify"
	"github.com/alparslanakbas/cupproof/internal/web"
	"github.com/alparslanakbas/cupproof/internal/webbotauth"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	loadDotEnv(".env")
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: cupproof serve | migrate | scrape | refresh")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "serve":
		err = serve(ctx, log)
	case "migrate":
		err = db.Migrate(ctx, mustEnv("DATABASE_URL"))
	case "scrape":
		err = runScrape(ctx, log, os.Args[2:])
	case "refresh":
		err = runRefresh(ctx, log)
	default:
		err = fmt.Errorf("unknown command %q", os.Args[1])
	}
	if err != nil {
		log.Error("failed", "err", err)
		os.Exit(1)
	}
}

func serve(ctx context.Context, log *slog.Logger) error {
	// A development machine can look at a market's pages before it opens.
	// Never set on the server: the market would have pages and no prices.
	if os.Getenv("CUPPROOF_PREVIEW") == "1" {
		market.Preview()
		log.Warn("preview: pending markets are on the site", "markets", len(market.Pending))
	}
	pool, err := pgxpool.New(ctx, mustEnv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	// Store links go through the programmes that approved us (affiliate.Rules);
	// AFFILIATE_FALLBACK is the network redirect for every other store (Sovrn,
	// once coffeeproof.org is approved there), empty until then.
	links := affiliate.New(affiliate.Rules, os.Getenv("AFFILIATE_FALLBACK"))
	log.Info("affiliate links", "stores", links.Hosts(), "fallback", links.HasFallback())
	s := &web.Server{
		Q:       db.New(pool),
		SiteURL: strings.TrimSuffix(envOr("SITE_URL", "http://localhost:8080"), "/"),
		Log:     log,
		Links:   links,
	}
	srv := &http.Server{
		Addr:              envOr("ADDR", "127.0.0.1:8080"),
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("serving", "addr", srv.Addr, "site", s.SiteURL)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	}
}

func runRefresh(ctx context.Context, log *slog.Logger) error {
	pool, err := pgxpool.New(ctx, mustEnv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	return refreshSummaries(ctx, log, db.New(pool))
}

// The scraper identifies itself; the token matches the robots.txt checks.
const userAgent = "Mozilla/5.0 (compatible; CupProofBot/0.1)"

// Web Bot Auth (see webbotauth). The Shopify registration is the sister
// site's bot, so signed requests carry its Signature-Agent and User-Agent,
// and its robots.txt name is honoured too. Signing is ON from 3 Nov 2026:
// Shopify's review (support ticket 71441774) asked for every request to carry
// the wheyproofbot User-Agent and a signature, so without the key
// (WEB_BOT_AUTH_KEY, the same seed as in WheyProof's .env) no store is read.
const (
	signRequests    = true
	webBotAgent     = "https://api.wheyproof.com"
	webBotUserAgent = "Mozilla/5.0 (compatible; wheyproofbot/1.0; +https://www.wheyproof.com/bot)"
	webBotToken     = "wheyproofbot"
)

// storeTransport is the transport store requests use, signing them when the
// key is set and signRequests is on; extra holds the robots.txt tokens that
// signing brings along. With signing on, a missing or unusable key is an
// error: no store is read unsigned.
func storeTransport(log *slog.Logger) (t http.RoundTripper, extra []string, err error) {
	t = shopify.NewTransport()
	signer, err := webbotauth.Parse(os.Getenv("WEB_BOT_AUTH_KEY"), webBotAgent, webBotUserAgent)
	switch {
	case err != nil && signRequests:
		return nil, nil, fmt.Errorf("web bot auth: the configured key is unusable: %w", err)
	case err != nil:
		log.Warn("web bot auth off: the configured key is unusable", "err", err)
	case signer != nil && signRequests:
		log.Info("web bot auth: requests signed", "agent", signer.Agent(), "keyid", signer.KeyID())
		return &webbotauth.Transport{Base: t, Signer: signer}, []string{webBotToken}, nil
	case signRequests:
		return nil, nil, errors.New("web bot auth: WEB_BOT_AUTH_KEY is not set, and every store request must be signed")
	case signer != nil:
		log.Info("web bot auth: key set, request signing off", "keyid", signer.KeyID())
	}
	return t, nil, nil
}

func runScrape(ctx context.Context, log *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("scrape", flag.ExitOnError)
	only := fs.String("only", "", "comma-separated roaster slugs to read (default: all active)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, mustEnv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer pool.Close()
	transport, extraTokens, err := storeTransport(log)
	if err != nil {
		return err
	}
	runner := &scrape.Runner{
		Q:      db.New(pool),
		Ingest: &ingest.Service{Pool: pool},
		Client: &shopify.Client{
			HTTP:      &http.Client{Transport: transport, Timeout: 60 * time.Second},
			UserAgent: userAgent,
			PageDelay: 3 * time.Second,
			// A 5xx gets one retry after this pause (14 Oct 2026: three 503s
			// in a minute, each cost a store its day).
			ServerRetryDelay: 15 * time.Second,
			// Yunnan Sourcing hit the first cap of 4 pages (1,000 products) on
			// 13 Oct 2026; 20 pages is 5,000 products, one minute at 3 s a page.
			MaxPages: 20,
		},
		Log:         log,
		Only:        splitList(*only),
		ExtraTokens: extraTokens,
	}
	// Pending markets are read too: their pages stay off the site (routes,
	// links and the sitemap come from market.All), but their prices build up
	// a history before the market opens.
	failed, err := runner.Run(ctx, slices.Concat(market.All, market.Pending))
	if err != nil {
		return err
	}
	// Even when some roasters failed: the others' new prices must reach the
	// pages, which read only the summaries.
	if err := refreshSummaries(ctx, log, db.New(pool)); err != nil {
		return err
	}
	if failed > 0 {
		return fmt.Errorf("%d roasters failed", failed)
	}
	return nil
}

func refreshSummaries(ctx context.Context, log *slog.Logger, q *db.Queries) error {
	start := time.Now()
	n, err := q.RefreshOfferSummaries(ctx)
	if err != nil {
		return fmt.Errorf("refresh summaries: %w", err)
	}
	log.Info("summaries refreshed", "offers", n, "took", time.Since(start).Round(time.Millisecond))
	// A coffee whose price has just moved for the first time gets its pages
	// indexed (see the web package's productIndexed).
	moved, err := q.RefreshCoffeeMoved(ctx)
	if err != nil {
		return fmt.Errorf("refresh moved prices: %w", err)
	}
	log.Info("price moved for the first time", "coffees", moved)
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func mustEnv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		fmt.Fprintf(os.Stderr, "%s is not set\n", key)
		os.Exit(2)
	}
	return v
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// loadDotEnv sets KEY=VALUE lines from path for keys not already set.
// Values are never logged.
func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok && os.Getenv(k) == "" {
			os.Setenv(k, v)
		}
	}
}
