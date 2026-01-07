package rightmove

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/PuerkitoBio/goquery"
)

var propertyIDRegex = regexp.MustCompile(`properties/(\d+)`)
var poundPriceRegex = regexp.MustCompile(`£\s?[\d,]+`)

type PropertyDetails struct {
	Address string
	Agency  string
	Price   string
}

func ExtractPropertyID(rawURL string) string {
	if !strings.Contains(rawURL, "rightmove.co.uk") {
		return ""
	}
	matches := propertyIDRegex.FindStringSubmatch(rawURL)
	if len(matches) < 2 {
		return ""
	}
	return matches[1]
}

func FetchAndParse(ctx context.Context, rawURL string) (PropertyDetails, error) {
	doc, err := fetchDocument(ctx, rawURL)
	if err != nil {
		return PropertyDetails{}, err
	}

	details := PropertyDetails{}
	details.Address, details.Price = extractDetailsFromJSONLD(doc)

	addrHTML, priceHTML, agencyHTML := extractDetailsFromHTML(doc)
	if details.Address == "" {
		details.Address = addrHTML
	}
	if details.Price == "" {
		details.Price = priceHTML
	}
	if details.Agency == "" {
		details.Agency = agencyHTML
	}

	ogTitle := extractFromOpenGraph(doc, "og:title")
	if details.Address == "" && isLikelyAddress(ogTitle) {
		titleAddress, titlePrice := addressPriceFromTitle(ogTitle)
		if details.Address == "" {
			details.Address = titleAddress
		}
		if details.Price == "" {
			details.Price = titlePrice
		}
	}
	if details.Price == "" {
		details.Price = priceFromText(ogTitle)
		if details.Price == "" {
			details.Price = priceFromText(extractFromOpenGraph(doc, "og:description"))
		}
	}
	if details.Agency == "" {
		details.Agency = extractFromOpenGraph(doc, "og:site_name")
		if strings.EqualFold(details.Agency, "rightmove") {
			details.Agency = ""
		}
	}
	if details.Address != "" {
		details.Address = cleanAddress(details.Address)
	}
	return details, nil
}

func fetchDocument(ctx context.Context, rawURL string) (*goquery.Document, error) {
	if strings.TrimSpace(rawURL) == "" {
		return nil, errors.New("empty url")
	}
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; telegram-house-view-bot/1.0)")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return goquery.NewDocumentFromReader(resp.Body)
}

func extractFromOpenGraph(doc *goquery.Document, property string) string {
	selection := doc.Find(`meta[property="` + property + `"]`).First()
	if selection.Length() == 0 {
		return ""
	}
	value, _ := selection.Attr("content")
	return strings.TrimSpace(value)
}

func extractAddressFromJSONLD(doc *goquery.Document) string {
	address, _ := extractDetailsFromJSONLD(doc)
	return address
}

func extractDetailsFromJSONLD(doc *goquery.Document) (string, string) {
	var address string
	var price string
	doc.Find(`script[type="application/ld+json"]`).EachWithBreak(func(_ int, s *goquery.Selection) bool {
		content := strings.TrimSpace(s.Text())
		if content == "" {
			return true
		}
		var payload interface{}
		if err := json.Unmarshal([]byte(content), &payload); err != nil {
			return true
		}
		if address == "" {
			address = findAddress(payload)
		}
		if price == "" {
			price = findPrice(payload)
		}
		return address == "" || price == ""
	})
	return address, price
}

func extractDetailsFromHTML(doc *goquery.Document) (string, string, string) {
	address := ""
	if meta := doc.Find(`meta[itemprop="streetAddress"]`).First(); meta.Length() > 0 {
		if content, ok := meta.Attr("content"); ok {
			address = strings.TrimSpace(content)
		}
	}
	if address == "" {
		address = strings.TrimSpace(doc.Find(`h1[itemprop="streetAddress"]`).First().Text())
	}
	if address == "" {
		address = strings.TrimSpace(doc.Find("#mapTitleScrollAnchor").First().Text())
	}
	if address == "" {
		address = strings.TrimSpace(doc.Find(`[itemprop="address"] [itemprop="streetAddress"]`).First().Text())
	}

	price := ""
	qualifier := doc.Find(`[data-testid="priceQualifier"]`).First()
	if qualifier.Length() > 0 {
		article := qualifier.ParentsFiltered("article").First()
		if article.Length() > 0 {
			price = firstPriceInSelection(article)
		}
	}
	if price == "" {
		main := doc.Find("main").First()
		if main.Length() > 0 {
			price = firstPriceInSelection(main)
		}
	}

	agency := ""
	agencyImg := doc.Find(`a[href*="/estate-agents/agent/"] img[alt]`).First()
	if agencyImg.Length() > 0 {
		if alt, ok := agencyImg.Attr("alt"); ok {
			agency = strings.TrimSpace(alt)
		}
	}
	return address, price, agency
}

func findAddress(payload interface{}) string {
	switch node := payload.(type) {
	case map[string]interface{}:
		if addr, ok := node["address"]; ok {
			if formatted := formatAddress(addr); formatted != "" {
				return formatted
			}
		}
		if graph, ok := node["@graph"]; ok {
			if formatted := findAddress(graph); formatted != "" {
				return formatted
			}
		}
		for _, value := range node {
			if formatted := findAddress(value); formatted != "" {
				return formatted
			}
		}
	case []interface{}:
		for _, value := range node {
			if formatted := findAddress(value); formatted != "" {
				return formatted
			}
		}
	}
	return ""
}

func findPrice(payload interface{}) string {
	switch node := payload.(type) {
	case map[string]interface{}:
		if offer, ok := node["offers"]; ok {
			if formatted := extractPriceFromOffer(offer); formatted != "" {
				return formatted
			}
		}
		if formatted := extractPriceFromOffer(node); formatted != "" {
			return formatted
		}
		for _, value := range node {
			if formatted := findPrice(value); formatted != "" {
				return formatted
			}
		}
	case []interface{}:
		for _, value := range node {
			if formatted := findPrice(value); formatted != "" {
				return formatted
			}
		}
	}
	return ""
}

func extractPriceFromOffer(raw interface{}) string {
	switch value := raw.(type) {
	case map[string]interface{}:
		price := value["price"]
		currency := stringField(value, "priceCurrency")
		if formatted := formatPrice(price, currency); formatted != "" {
			return formatted
		}
	case []interface{}:
		for _, item := range value {
			if formatted := extractPriceFromOffer(item); formatted != "" {
				return formatted
			}
		}
	}
	return ""
}

func formatAddress(raw interface{}) string {
	switch addr := raw.(type) {
	case string:
		return strings.TrimSpace(addr)
	case map[string]interface{}:
		parts := []string{
			stringField(addr, "streetAddress"),
			stringField(addr, "addressLocality"),
			stringField(addr, "addressRegion"),
			stringField(addr, "postalCode"),
		}
		compact := make([]string, 0, len(parts))
		for _, part := range parts {
			if part != "" {
				compact = append(compact, part)
			}
		}
		return strings.Join(compact, ", ")
	default:
		return ""
	}
}

func stringField(values map[string]interface{}, key string) string {
	raw, ok := values[key]
	if !ok {
		return ""
	}
	if str, ok := raw.(string); ok {
		return strings.TrimSpace(str)
	}
	return ""
}

func priceFromText(text string) string {
	if text == "" {
		return ""
	}
	match := poundPriceRegex.FindString(text)
	return strings.TrimSpace(match)
}

func addressPriceFromTitle(title string) (string, string) {
	if title == "" {
		return "", ""
	}
	if strings.Contains(title, " - £") {
		parts := strings.SplitN(title, " - £", 2)
		address := strings.TrimSpace(parts[0])
		price := priceFromText("£" + strings.TrimSpace(parts[1]))
		return address, price
	}
	return "", priceFromText(title)
}

func isLikelyAddress(title string) bool {
	if title == "" {
		return false
	}
	lower := strings.ToLower(title)
	if strings.Contains(lower, "rightmove") && !strings.Contains(title, ",") {
		return false
	}
	if strings.Contains(title, ",") {
		return true
	}
	return strings.Contains(title, "£")
}

func cleanAddress(address string) string {
	if address == "" {
		return ""
	}
	parts := strings.Split(address, ",")
	if len(parts) < 3 {
		return strings.TrimSpace(address)
	}
	clean := make([]string, 0, len(parts))
	for i, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if i > 0 && i < len(parts)-1 && isDescriptorSegment(part) {
			continue
		}
		clean = append(clean, part)
	}
	if len(clean) == 0 {
		return strings.TrimSpace(address)
	}
	return strings.Join(clean, ", ")
}

func isDescriptorSegment(segment string) bool {
	lower := strings.ToLower(segment)
	descriptors := []string{
		"detached", "semi-detached", "terraced", "apartment", "flat", "bungalow",
		"home", "house", "studio", "maisonette", "mews", "cottage", "villa",
		"barn", "farm", "plot", "land", "new build", "large", "spacious", "luxury",
	}
	for _, word := range descriptors {
		if strings.Contains(lower, word) {
			return true
		}
	}
	return false
}

func formatPrice(value interface{}, currency string) string {
	if value == nil {
		return ""
	}
	switch v := value.(type) {
	case string:
		trimmed := strings.TrimSpace(v)
		if trimmed == "" {
			return ""
		}
		if strings.Contains(trimmed, "£") {
			return trimmed
		}
		num, err := strconv.ParseFloat(strings.ReplaceAll(trimmed, ",", ""), 64)
		if err != nil {
			return ""
		}
		return formatCurrency(num, currency)
	case float64:
		return formatCurrency(v, currency)
	case int:
		return formatCurrency(float64(v), currency)
	case int64:
		return formatCurrency(float64(v), currency)
	case json.Number:
		num, err := v.Float64()
		if err != nil {
			return ""
		}
		return formatCurrency(num, currency)
	default:
		return ""
	}
}

func formatCurrency(value float64, currency string) string {
	if value == 0 {
		return ""
	}
	if currency == "" || strings.EqualFold(currency, "GBP") {
		return "£" + formatThousands(int64(value+0.5))
	}
	return formatThousands(int64(value+0.5)) + " " + strings.ToUpper(currency)
}

func formatThousands(value int64) string {
	sign := ""
	if value < 0 {
		sign = "-"
		value = -value
	}
	raw := strconv.FormatInt(value, 10)
	if len(raw) <= 3 {
		return sign + raw
	}
	var parts []string
	for len(raw) > 3 {
		parts = append([]string{raw[len(raw)-3:]}, parts...)
		raw = raw[:len(raw)-3]
	}
	parts = append([]string{raw}, parts...)
	return sign + strings.Join(parts, ",")
}

func firstPriceInSelection(selection *goquery.Selection) string {
	var price string
	selection.Find("span").EachWithBreak(func(_ int, s *goquery.Selection) bool {
		text := strings.TrimSpace(s.Text())
		if text == "" {
			return true
		}
		price = priceFromText(text)
		return price == ""
	})
	return price
}
