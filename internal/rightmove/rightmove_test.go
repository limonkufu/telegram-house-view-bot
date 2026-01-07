package rightmove

import (
	"strings"
	"testing"

	"github.com/PuerkitoBio/goquery"
)

func TestExtractPropertyID(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"https://www.rightmove.co.uk/properties/12345678", "12345678"},
		{"https://rightmove.co.uk/properties/98765432?foo=bar", "98765432"},
		{"https://example.com/properties/111", ""},
		{"no match here", ""},
	}

	for _, tc := range cases {
		got := ExtractPropertyID(tc.input)
		if got != tc.want {
			t.Fatalf("ExtractPropertyID(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestExtractAddressFromJSONLD(t *testing.T) {
	html := `<html><head>
<script type="application/ld+json">
{"address":{"streetAddress":"1 Main St","addressLocality":"Town","postalCode":"ZZ1 1ZZ"},"offers":{"price":530000,"priceCurrency":"GBP"}}
</script></head></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	address, price := extractDetailsFromJSONLD(doc)
	if address != "1 Main St, Town, ZZ1 1ZZ" {
		t.Fatalf("unexpected address: %q", address)
	}
	if price != "£530,000" {
		t.Fatalf("unexpected price: %q", price)
	}
}

func TestFormatAddressString(t *testing.T) {
	address := formatAddress("4 Loman Way, Sandbach")
	if address != "4 Loman Way, Sandbach" {
		t.Fatalf("unexpected formatted address: %q", address)
	}
}
