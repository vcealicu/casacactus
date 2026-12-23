// build-pages renders the static pages that exist in more than one language,
// plus sitemap.xml.
//
//	deploy/site/site.json          facts that appear in many places (price, email, ratings)
//	deploy/site/i18n/<lang>.json   copy, one flat key/value file per language
//	deploy/site/*.tmpl             markup (text/template)
//
// Output is plain HTML with the text already in it, so search engines and AI
// crawlers can read every language without running JavaScript.
//
//	cd deploy && go build -o bin/build-pages ./cmd/build-pages
//	./bin/build-pages -site ./site -out ../public
//
// The build stops on a missing key or placeholder, and nothing is written until
// every page has rendered. Standard library only.
package main

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"flag"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"text/template"
)

// site mirrors site.json.
type site struct {
	BaseURL        string  `json:"base_url"`
	Name           string  `json:"name"`
	Email          string  `json:"email"`
	Street         string  `json:"street"`
	Locality       string  `json:"locality"`
	Region         string  `json:"region"`
	PostalCode     string  `json:"postal_code"`
	Country        string  `json:"country"`
	Latitude       float64 `json:"latitude"`
	Longitude      float64 `json:"longitude"`
	MapsURL        string  `json:"maps_url"`
	BookingURL     string  `json:"booking_url"`
	InstagramURL   string  `json:"instagram_url"`
	CloudbedsID    string  `json:"cloudbeds_id"`
	CloudbedsPromo string  `json:"cloudbeds_promo"`
	Price          string  `json:"price"`
	CheckIn        string  `json:"checkin"`
	CheckInEnd     string  `json:"checkin_end"`
	CheckOut       string  `json:"checkout"`
	CancelDays     string  `json:"cancel_days"`
	BookingScore   string  `json:"booking_score"`
	Award          string  `json:"award"`
	GoogleScore    string  `json:"google_score"`
	GoogleCount    string  `json:"google_count"`
}

type language struct {
	Code, Label, Locale string
}

// languages in the order the toggle shows them. The first one is the default.
var languages = []language{
	{"en", "EN", "en_GB"},
	{"es", "ES", "es_MX"},
	{"fr", "FR", "fr_FR"},
	{"de", "DE", "de_DE"},
}

// pageDef is one page and the path it lives at in each language it exists in.
type pageDef struct {
	Template string
	Paths    map[string]string // language code -> URL path
}

var (
	home = pageDef{"index.tmpl", map[string]string{
		"en": "/", "es": "/es/", "fr": "/fr/", "de": "/de/",
	}}
	guide = pageDef{"guide.tmpl", map[string]string{
		"en": "/where-to-stay-buenavista", "es": "/es/donde-hospedarse-buenavista",
	}}
	// staticPaths are hand-written pages that belong in the sitemap.
	// /brand is left out on purpose, it is noindex.
	staticPaths = []string{"/gallery"}
)

var faqKeys = []string{"go", "lagoon", "times", "children", "pets", "pay", "cancel", "extras"}

type alternate struct{ Lang, Label, URL, Path string }

type faq struct{ Q, A string }

type page struct {
	Site      site
	Lang      language
	URL       string
	Home      string // home path in this language
	Guide     string // guide path in this language, empty if there is none
	Alts      []alternate
	XDefault  string
	OtherOG   []string
	FAQ       []faq
	copy      map[string]string
	missing   *[]string
	unusedKey map[string]bool
}

var placeholder = regexp.MustCompile(`\{[a-z_]+\}`)

// raw returns the copy for key with placeholders filled in.
func (p page) raw(key string) string {
	v, ok := p.copy[key]
	if !ok {
		*p.missing = append(*p.missing, p.Lang.Code+": no copy for "+key)
		return ""
	}
	delete(p.unusedKey, key)
	return placeholder.ReplaceAllStringFunc(v, func(m string) string {
		s := p.Site
		switch m {
		case "{price}":
			return s.Price
		case "{checkin}":
			return s.CheckIn
		case "{checkin_end}":
			return s.CheckInEnd
		case "{checkout}":
			return s.CheckOut
		case "{cancel_days}":
			return s.CancelDays
		case "{booking_score}":
			return s.BookingScore
		case "{google_score}":
			return s.GoogleScore
		case "{google_count}":
			return s.GoogleCount
		case "{award}":
			return s.Award
		}
		*p.missing = append(*p.missing, p.Lang.Code+": unknown placeholder "+m+" in "+key)
		return ""
	})
}

var (
	textEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	attrEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
)

// T is copy as element content. Copy that contains markup passes through as is.
func (p page) T(key string) string {
	v := p.raw(key)
	if strings.Contains(v, "<") {
		return v
	}
	return textEscaper.Replace(v)
}

// A is copy as an attribute value.
func (p page) A(key string) string { return attrEscaper.Replace(p.raw(key)) }

// Book is the Cloudbeds link in the page's language, tagged with where it was clicked.
func (p page) Book(content string) string {
	q := url.Values{
		"promo":       {p.Site.CloudbedsPromo},
		"currency":    {"mxn"},
		"utm_source":  {"web"},
		"utm_medium":  {"website"},
		"utm_content": {content},
	}
	return attrEscaper.Replace("https://us2.cloudbeds.com/" + p.Lang.Code + "/reservation/" + p.Site.CloudbedsID + "?" + q.Encode())
}

// Maps is the Google Maps profile link, safe for an attribute.
func (p page) Maps() string { return attrEscaper.Replace(p.Site.MapsURL) }

type obj map[string]any

// Schema is the JSON-LD for the page: the guesthouse, and the FAQ if withFAQ.
// Ratings stay out of it. Google does not accept ratings a business marks up
// about itself, or ratings copied from other sites.
func (p page) Schema(withFAQ bool) (string, error) {
	s := p.Site
	img := func(n string) string { return s.BaseURL + "/images/" + n + ".webp" }
	var amenities []obj
	for _, a := range []string{
		"Swimming Pool", "Free WiFi", "Free Parking", "Air Conditioning",
		"Garden", "Private Terrace or Balcony", "Kitchen (apartments)", "Breakfast (extra charge)",
	} {
		amenities = append(amenities, obj{"@type": "LocationFeatureSpecification", "name": a, "value": true})
	}
	lodging := obj{
		"@type":       "LodgingBusiness",
		"@id":         s.BaseURL + "/#lodging",
		"name":        s.Name,
		"url":         s.BaseURL + "/",
		"description": p.raw("meta.desc"),
		"email":       s.Email,
		"logo":        img("property-entrance-casa-cactus-terracotta-sign-stone-wall"),
		"image": []string{
			img("aerial-pool-freeform-spa-steps-couple-overhead"),
			img("pool-palapa-dining-terrace-freeform-garden-wide"),
			img("bungalow-bedroom-stone-wall-pendant-lights-bench-frontal"),
			img("apartment-studio-blue-bed-work-desk-balcony-hammock-wide"),
		},
		"address": obj{
			"@type":           "PostalAddress",
			"streetAddress":   s.Street,
			"addressLocality": s.Locality,
			"addressRegion":   s.Region,
			"postalCode":      s.PostalCode,
			"addressCountry":  s.Country,
		},
		"geo":                obj{"@type": "GeoCoordinates", "latitude": s.Latitude, "longitude": s.Longitude},
		"hasMap":             s.MapsURL,
		"priceRange":         "From " + s.Price + " + taxes per night",
		"currenciesAccepted": "MXN",
		"checkinTime":        s.CheckIn,
		"checkoutTime":       s.CheckOut,
		"numberOfRooms":      7,
		"petsAllowed":        false,
		"award":              s.Award,
		"availableLanguage":  []string{"en", "es", "fr", "de"},
		"amenityFeature":     amenities,
		"sameAs":             []string{s.InstagramURL, s.BookingURL, s.MapsURL},
	}
	graph := []obj{lodging}
	if withFAQ {
		var qs []obj
		for _, f := range p.FAQ {
			qs = append(qs, obj{
				"@type": "Question", "name": f.Q,
				"acceptedAnswer": obj{"@type": "Answer", "text": f.A},
			})
		}
		graph = append(graph, obj{"@type": "FAQPage", "@id": p.URL + "#faq", "inLanguage": p.Lang.Code, "mainEntity": qs})
	}
	// json escapes <, > and &, so the result cannot close the script element.
	b, err := json.MarshalIndent(obj{"@context": "https://schema.org", "@graph": graph}, "  ", "  ")
	return string(b), err
}

func main() {
	siteDir := flag.String("site", "site", "folder with site.json, i18n/ and the templates")
	outDir := flag.String("out", "../public", "public web root to write into")
	flag.Parse()
	if err := run(*siteDir, *outDir); err != nil {
		fmt.Fprintln(os.Stderr, "build-pages:", err)
		os.Exit(1)
	}
}

func run(siteDir, outDir string) error {
	var s site
	if err := readJSON(filepath.Join(siteDir, "site.json"), &s); err != nil {
		return err
	}
	tmpl, err := template.ParseGlob(filepath.Join(siteDir, "*.tmpl"))
	if err != nil {
		return err
	}

	out := map[string][]byte{} // path under outDir -> content
	var problems []string
	for _, l := range languages {
		text := map[string]string{}
		if err := readJSON(filepath.Join(siteDir, "i18n", l.Code+".json"), &text); err != nil {
			return err
		}
		unused := map[string]bool{}
		for k := range text {
			unused[k] = true
		}
		for _, def := range []pageDef{home, guide} {
			path, ok := def.Paths[l.Code]
			if !ok {
				continue
			}
			p := newPage(s, l, def, path, text, &problems, unused)
			var buf bytes.Buffer
			if err := tmpl.ExecuteTemplate(&buf, def.Template, p); err != nil {
				return err
			}
			out[outFile(path)] = buf.Bytes()
		}
		for k := range unused {
			problems = append(problems, l.Code+": copy never used: "+k)
		}
	}
	if len(problems) > 0 {
		sort.Strings(problems)
		return fmt.Errorf("copy does not match the templates\n  %s", strings.Join(problems, "\n  "))
	}

	sm, err := sitemap(s.BaseURL)
	if err != nil {
		return err
	}
	out["sitemap.xml"] = sm

	names := make([]string, 0, len(out))
	for n := range out {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		dst := filepath.Join(outDir, n)
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, out[n], 0o644); err != nil {
			return err
		}
		fmt.Println(n)
	}
	return nil
}

func newPage(s site, l language, def pageDef, path string, text map[string]string, problems *[]string, unused map[string]bool) page {
	p := page{
		Site: s, Lang: l, URL: s.BaseURL + path,
		Home: home.Paths[l.Code], Guide: guide.Paths[l.Code],
		XDefault: s.BaseURL + def.Paths[languages[0].Code],
		copy:     text, missing: problems, unusedKey: unused,
	}
	for _, o := range languages {
		op, ok := def.Paths[o.Code]
		if !ok {
			continue
		}
		p.Alts = append(p.Alts, alternate{o.Code, o.Label, s.BaseURL + op, op})
		if o.Code != l.Code {
			p.OtherOG = append(p.OtherOG, o.Locale)
		}
	}
	if def.Template == home.Template {
		for _, k := range faqKeys {
			p.FAQ = append(p.FAQ, faq{p.raw("faq." + k + ".q"), p.raw("faq." + k + ".a")})
		}
	}
	return p
}

// outFile maps a URL path to a file: "/es/" -> "es/index.html", "/x" -> "x.html".
func outFile(path string) string {
	rel := strings.TrimPrefix(path, "/")
	if rel == "" || strings.HasSuffix(rel, "/") {
		return rel + "index.html"
	}
	return rel + ".html"
}

type xmlLink struct {
	Rel      string `xml:"rel,attr"`
	Hreflang string `xml:"hreflang,attr"`
	Href     string `xml:"href,attr"`
}

type xmlURL struct {
	Loc   string    `xml:"loc"`
	Links []xmlLink `xml:"xhtml:link"`
}

type xmlSet struct {
	XMLName xml.Name `xml:"urlset"`
	NS      string   `xml:"xmlns,attr"`
	XHTML   string   `xml:"xmlns:xhtml,attr"`
	URLs    []xmlURL `xml:"url"`
}

func sitemap(base string) ([]byte, error) {
	set := xmlSet{NS: "http://www.sitemaps.org/schemas/sitemap/0.9", XHTML: "http://www.w3.org/1999/xhtml"}
	for _, def := range []pageDef{home, guide} {
		var links []xmlLink
		for _, l := range languages {
			if p, ok := def.Paths[l.Code]; ok {
				links = append(links, xmlLink{"alternate", l.Code, base + p})
			}
		}
		links = append(links, xmlLink{"alternate", "x-default", base + def.Paths[languages[0].Code]})
		for _, l := range languages {
			if p, ok := def.Paths[l.Code]; ok {
				set.URLs = append(set.URLs, xmlURL{Loc: base + p, Links: links})
			}
		}
	}
	for _, p := range staticPaths {
		set.URLs = append(set.URLs, xmlURL{Loc: base + p})
	}
	b, err := xml.MarshalIndent(set, "", "  ")
	if err != nil {
		return nil, err
	}
	return append([]byte(xml.Header), append(b, '\n')...), nil
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}
