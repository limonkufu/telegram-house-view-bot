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

func TestExtractDetailsFromHTML(t *testing.T) {
	html := `<html><body>
<main>
  <article>
    <div data-testid="priceQualifier">Guide Price</div>
    <div><span>£530,000</span></div>
  </article>
  <div itemprop="address">
    <h1 itemprop="streetAddress">Langdale Road, Heaton Chapel</h1>
  </div>
  <a href="/estate-agents/agent/Foo/Bar-123.html"><img alt="Foo Agents, Bar" src="logo.png"/></a>
</main>
</body></html>`
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(html))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	address, price, agency := extractDetailsFromHTML(doc)
	if address != "Langdale Road, Heaton Chapel" {
		t.Fatalf("unexpected address: %q", address)
	}
	if price != "£530,000" {
		t.Fatalf("unexpected price: %q", price)
	}
	if agency != "Foo Agents, Bar" {
		t.Fatalf("unexpected agency: %q", agency)
	}
}

func TestCleanAddress(t *testing.T) {
	address := cleanAddress("Leamans Road, LARGE detached home, Haslington")
	if address != "Leamans Road, Haslington" {
		t.Fatalf("unexpected clean address: %q", address)
	}

	address = cleanAddress("High Street, Old Town, Haslington")
	if address != "High Street, Old Town, Haslington" {
		t.Fatalf("unexpected clean address: %q", address)
	}
}

func TestFormatAddressString(t *testing.T) {
	address := formatAddress("4 Loman Way, Sandbach")
	if address != "4 Loman Way, Sandbach" {
		t.Fatalf("unexpected formatted address: %q", address)
	}
}
