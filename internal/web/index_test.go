package web

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/a-h/templ"

	"github.com/alparslanakbas/cupproof/internal/market"
	"github.com/alparslanakbas/cupproof/internal/web/views"
)

// Only English pages are indexed: the translated product pages since 24 Nov,
// every other translated page since 4 Dec. A translated page is noindex,
// leaves the sitemap and isn't named in hreflang sets.
func TestOnlyEnglishPagesAreIndexed(t *testing.T) {
	for _, m := range []market.Market{market.US, market.UK, market.EU} {
		if !indexedVersion(m) || !views.Indexed(views.Page{Lang: m.Lang}) {
			t.Errorf("%s: the English version must stay indexed", m.Code)
		}
	}
	for _, lang := range []string{"de", "fr", "es", "it", "pt", "nl"} {
		v := market.EU.VersionIn(lang)
		if v.Language() != lang {
			t.Fatalf("the EU market has no %s version (got %s)", lang, v.Code)
		}
		if indexedVersion(v) || views.Indexed(views.Page{Lang: v.Lang}) {
			t.Errorf("%s: a translated page must not be indexed", v.Code)
		}
		if views.Indexed(views.Page{Lang: lang}) {
			t.Errorf("/%s/…: a translated page without a market must not be indexed", lang)
		}
	}
	if views.Indexed(views.Page{Lang: "en", NoIndex: true}) {
		t.Error("an English page that says NoIndex must not be indexed")
	}
	in := []views.Alternate{{Lang: "en-US"}, {Lang: "en-GB"}, {Lang: "en-DE"}, {Lang: "de-DE"},
		{Lang: "fr-FR"}, {Lang: "nl-NL"}, {Lang: "x-default"}}
	var langs []string
	for _, a := range views.EnglishAlternates(in) {
		langs = append(langs, a.Lang)
	}
	if got, want := strings.Join(langs, " "), "en-US en-GB en-DE x-default"; got != want {
		t.Errorf("alternates = %s, want %s", got, want)
	}
}

// A product page is indexed only when its price has moved in the store's own
// currency, it was in stock in the last 30 days and it is in English (4 Dec).
func TestProductPagesAreIndexedOnlyOnceTheirPriceHasMoved(t *testing.T) {
	cases := []struct {
		name                 string
		m                    market.Market
		moved, inStock, want bool
	}{
		{"moved, in stock, English", market.US, true, true, true},
		{"flat price", market.US, false, true, false},
		{"out of stock for 30 days", market.UK, true, false, false},
		{"translated", market.EU.VersionIn("de"), true, true, false},
	}
	for _, c := range cases {
		if got := productIndexed(c.m, c.moved, c.inStock); got != c.want {
			t.Errorf("%s: indexed %v, want %v", c.name, got, c.want)
		}
	}
}

// The layout writes what views.Indexed decides: a translated page asks not to
// be indexed and names no alternates; an English page names only its English
// alternates and x-default.
func TestTheLayoutWritesTheIndexingRule(t *testing.T) {
	render := func(p views.Page) string {
		var b bytes.Buffer
		if err := views.Layout(p, templ.NopComponent).Render(context.Background(), &b); err != nil {
			t.Fatal(err)
		}
		return b.String()
	}
	alts := []views.Alternate{{Lang: "en-US", URL: "https://x/en-us/"}, {Lang: "de-DE", URL: "https://x/de-eu/"},
		{Lang: "x-default", URL: "https://x/en-us/"}}
	de := render(views.Page{Lang: "de", Alternates: alts})
	if !strings.Contains(de, `<meta name="robots" content="noindex">`) || strings.Contains(de, `hreflang=`) {
		t.Errorf("translated page: want noindex and no hreflang")
	}
	en := render(views.Page{Lang: "en-US", Alternates: alts})
	if !strings.Contains(en, `content="max-image-preview:large"`) || strings.Contains(en, `hreflang="de-DE"`) ||
		!strings.Contains(en, `hreflang="en-US"`) || !strings.Contains(en, `hreflang="x-default"`) {
		t.Errorf("English page: want it indexed with only the English alternates and x-default")
	}
}
