package views

import "strings"

// Indexed tells whether a page asks to be indexed: it doesn't say NoIndex and
// it is in English. The translated pages (six languages) repeat the English
// pages' rows with only the interface translated. Search impressions fell
// from ~450 a day to near zero on 12 Nov 2026, three days after Google first
// read them, and stayed there; the translated product pages left the index on
// 24 Nov and every other translated page on 4 Dec. Visitors keep them and the
// language button; they come back one language at a time once the site
// recovers.
func Indexed(p Page) bool { return !p.NoIndex && English(p.Lang) }

// English tells whether a language tag is English ("en", "en-US").
func English(lang string) bool { return lang == "en" || strings.HasPrefix(lang, "en-") }

// EnglishAlternates keeps the hreflang alternates that can be indexed: the
// English versions and x-default. Naming a page that asks not to be indexed as
// an alternate would contradict it.
func EnglishAlternates(alts []Alternate) []Alternate {
	var out []Alternate
	for _, a := range alts {
		if a.Lang == "x-default" || English(a.Lang) {
			out = append(out, a)
		}
	}
	return out
}
