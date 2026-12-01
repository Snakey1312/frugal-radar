package enrich

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"html"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultTimeout       = 2200 * time.Millisecond
	maxBodyBytes         = 1024 * 1024
	heroBatchTimeout     = 800 * time.Millisecond
	heroReqTimeout       = 650 * time.Millisecond
	heroMaxBytes         = 65536
	heroMinContentLength = 4096
	heroMinReadBytes     = 512
	heroMinDim           = 200
	heroMinAspect        = 0.45
	heroMaxAspect        = 2.2
)

var (
	jsonLDRe     = regexp.MustCompile(`(?is)<script[^>]+type=["']application/ld\+json["'][^>]*>([\s\S]*?)</script>`)
	metaPriceRe  = regexp.MustCompile(`(?is)<meta[^>]+(?:property=["'](?:product|og):price:amount["']|itemprop=["']price["'])[^>]+content=["']([^"']+)["']`)
	metaCurrRe   = regexp.MustCompile(`(?is)<meta[^>]+(?:property=["'](?:product|og):price:currency["']|itemprop=["']priceCurrency["'])[^>]+content=["']([^"']+)["']`)
	metaOGSec1Re = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']og:image:secure_url["'][^>]+content=["']([^"']+)["']`)
	metaOGSec2Re = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']og:image:secure_url["']`)
	metaOGImg1Re = regexp.MustCompile(`(?is)<meta[^>]+(?:property|name)=["']og:image["'][^>]+content=["']([^"']+)["']`)
	metaOGImg2Re = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']+)["'][^>]+(?:property|name)=["']og:image["']`)
)

// Result holds an extracted JSON-LD / meta price and image from a direct product page.
type Result struct {
	Price    float64
	InStock  *bool
	Title    string
	ImageURL string
}

// HeroImageInfo describes decoded hero image dimensions and suitability.
type HeroImageInfo struct {
	Width  int
	Height int
	Valid  bool
}

// Fetcher performs fail-open, SSRF-safe JSON-LD price extraction.
type Fetcher struct {
	Timeout            time.Duration
	AllowPrivateForTest bool // only used in unit tests with httptest.Server
}

// NewFetcher creates a production SSRF-safe Fetcher.
func NewFetcher() *Fetcher {
	return &Fetcher{Timeout: defaultTimeout}
}

var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("100::/64"),
	netip.MustParsePrefix("64:ff9b::/96"),
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	addr = addr.Unmap()
	if !addr.IsGlobalUnicast() || addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsMulticast() || addr.IsUnspecified() {
		return false
	}
	for _, pfx := range nonPublicPrefixes {
		if pfx.Contains(addr) {
			return false
		}
	}
	return true
}

func validateHostIPs(ctx context.Context, host string) ([]string, error) {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if h == "" {
		return nil, errors.New("empty host")
	}
	if ip := net.ParseIP(h); ip != nil {
		if !isPublicIP(ip) {
			return nil, errors.New("non-public IP")
		}
		return []string{ip.String()}, nil
	}
	parts := strings.Split(h, ".")
	if len(parts) < 2 {
		return nil, errors.New("single-label host")
	}
	tld := parts[len(parts)-1]
	switch tld {
	case "local", "internal", "lan", "arpa", "localhost", "localdomain", "home", "corp", "intranet":
		return nil, errors.New("blocked TLD")
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", h)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("DNS lookup failed")
	}
	addrs := make([]string, 0, len(ips))
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return nil, errors.New("resolved to non-public IP")
		}
		addrs = append(addrs, ip.String())
	}
	return addrs, nil
}

// ValidatePublicURL verifies http/https, rejects userinfo/single-label/internal TLDs,
// and resolves DNS to ensure every target IP is global unicast.
func ValidatePublicURL(rawURL string, allowPrivate bool) (*url.URL, []string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, nil, errors.New("unsafe URL")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "" {
		return nil, nil, errors.New("empty host")
	}
	if !allowPrivate {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		defer cancel()
		addrs, err := validateHostIPs(ctx, host)
		if err != nil {
			return nil, nil, err
		}
		return u, addrs, nil
	}
	return u, nil, nil
}

func isAntiBotResponse(status int, hdr http.Header, bodyLower string) bool {
	if hdr.Get("cf-mitigated") != "" || status == 403 || status == 429 || status == 503 || status == 511 {
		return true
	}
	for _, needle := range []string{
		"just a moment",
		"cf-turnstile",
		"_cf_chl",
		"geo.captcha-delivery.com",
		"se verifica browserul",
		"verify you are human",
		"access denied",
	} {
		if strings.Contains(bodyLower, needle) {
			return true
		}
	}
	return false
}

// EnrichBatch fetches up to maxURLs direct PDPs concurrently with a strict timeout.
func (f *Fetcher) EnrichBatch(ctx context.Context, urls []string, maxURLs int) map[string]*Result {
	out := make(map[string]*Result)
	if len(urls) == 0 {
		return out
	}
	if maxURLs <= 0 {
		maxURLs = 5
	}
	if len(urls) > maxURLs {
		urls = urls[:maxURLs]
	}

	timeout := f.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	batchCtx, cancel := context.WithTimeout(ctx, timeout+250*time.Millisecond)
	defer cancel()

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for _, raw := range urls {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			if res := f.EnrichURL(batchCtx, target); res != nil {
				mu.Lock()
				out[target] = res
				mu.Unlock()
			}
		}(raw)
	}
	wg.Wait()
	return out
}

func (f *Fetcher) newSafeClient(timeout time.Duration) (*http.Client, *http.Transport) {
	dialer := &net.Dialer{Timeout: timeout}
	transport := &http.Transport{
		DialContext: func(dctx context.Context, network, addr string) (net.Conn, error) {
			if f.AllowPrivateForTest {
				return dialer.DialContext(dctx, network, addr)
			}
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				host = addr
			}
			if port == "" {
				port = "443"
			}
			lookupCtx, cancel := context.WithTimeout(dctx, 1200*time.Millisecond)
			defer cancel()
			ips, verr := validateHostIPs(lookupCtx, host)
			if verr != nil {
				return nil, verr
			}
			var lastErr error
			for _, ip := range ips {
				conn, derr := dialer.DialContext(dctx, network, net.JoinHostPort(ip, port))
				if derr == nil {
					return conn, nil
				}
				lastErr = derr
			}
			if lastErr == nil {
				lastErr = errors.New("no public IPs available")
			}
			return nil, lastErr
		},
	}
	client := &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("too many redirects")
			}
			_, _, verr := ValidatePublicURL(req.URL.String(), f.AllowPrivateForTest)
			return verr
		},
	}
	return client, transport
}

// EnrichURL extracts a RON price and stock hint from a direct PDP, returning nil on any block/error.
func (f *Fetcher) EnrichURL(ctx context.Context, rawURL string) *Result {
	u, _, err := ValidatePublicURL(rawURL, f.AllowPrivateForTest)
	if err != nil {
		return nil
	}
	timeout := f.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client, transport := f.newSafeClient(timeout)
	defer transport.CloseIdleConnections()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "ro-RO,ro;q=0.9,en;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil || len(body) == 0 {
		return nil
	}
	doc := string(body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 || isAntiBotResponse(resp.StatusCode, resp.Header, strings.ToLower(doc)) {
		return nil
	}

	finalURL := u
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL
	}
	return extractPriceFromHTML(doc, finalURL.Hostname(), finalURL)
}

// ExtractPriceFromHTML parses JSON-LD Product offers, meta price tags, and high-res hero images from HTML.
func ExtractPriceFromHTML(rawHTML string, hostname string) *Result {
	var baseURL *url.URL
	if host := strings.TrimSpace(hostname); host != "" {
		scheme := "https"
		if host == "127.0.0.1" || host == "localhost" {
			scheme = "http"
		}
		baseURL = &url.URL{Scheme: scheme, Host: host}
	}
	return extractPriceFromHTML(rawHTML, hostname, baseURL)
}

func extractPriceFromHTML(rawHTML string, hostname string, baseURL *url.URL) *Result {
	ogImg := extractOGImage(rawHTML, hostname, baseURL)
	var foreignCurrency bool
	var jsonLDImg string

	for _, m := range jsonLDRe.FindAllStringSubmatch(rawHTML, -1) {
		raw := strings.TrimSpace(m[1])
		if raw == "" {
			continue
		}
		var node any
		if err := json.Unmarshal([]byte(raw), &node); err != nil {
			continue
		}
		if res := findProductInJSONLD(node, hostname, baseURL); res != nil {
			if res.ImageURL == "" || isGenericLogoImage(res.ImageURL) {
				res.ImageURL = ogImg
			}
			return res
		}
		if hasForeignCurrencyInJSONLD(node) {
			foreignCurrency = true
		}
		if jsonLDImg == "" {
			jsonLDImg = findProductImageInJSONLD(node, baseURL)
		}
	}

	if foreignCurrency {
		return nil
	}

	if currMatch := metaCurrRe.FindStringSubmatch(rawHTML); len(currMatch) == 2 {
		c := strings.ToUpper(strings.TrimSpace(currMatch[1]))
		if c != "" && c != "RON" && c != "LEI" {
			return nil
		}
	}
	if pm := metaPriceRe.FindStringSubmatch(rawHTML); len(pm) == 2 {
		if p, ok := parseSimpleNumber(pm[1]); ok && p > 0 {
			img := jsonLDImg
			if img == "" {
				img = ogImg
			}
			return &Result{Price: p, ImageURL: img}
		}
	}

	if jsonLDImg != "" {
		return &Result{ImageURL: jsonLDImg}
	}
	if ogImg != "" {
		return &Result{ImageURL: ogImg}
	}
	return nil
}

func isGenericLogoImage(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	low := strings.ToLower(rawURL)
	if u, err := url.Parse(low); err == nil {
		if strings.HasSuffix(u.Path, ".svg") {
			return true
		}
	}
	for _, bad := range []string{
		"logo", "favicon", "placeholder", "default-share", "og-default", "sprite",
		"android-icon", "apple-touch-icon", "touch-icon", "site-icon",
		"fara-poza", "fara_poza", "farapoza",
		"produs-nou", "produs_nou",
		"no-image", "no_image", "noimage",
		"nophoto", "no-photo", "no_photo",
		"no-img", "noimg",
		"indisponibil", "coming-soon", "missing", "not-found",
		"default-product", "default_product", "blank", "dummy",
	} {
		if strings.Contains(low, bad) {
			return true
		}
	}
	return false
}

func validImageURL(raw string, baseURL *url.URL) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "//") {
		if baseURL != nil && baseURL.Scheme != "" {
			s = baseURL.Scheme + ":" + s
		} else {
			s = "https:" + s
		}
	}
	u, err := url.Parse(s)
	if err != nil {
		return ""
	}
	if !u.IsAbs() && baseURL != nil {
		u = baseURL.ResolveReference(u)
		s = u.String()
	}
	if (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	if isGenericLogoImage(s) {
		return ""
	}
	return s
}

func extractOGImage(rawHTML string, hostname string, baseURL *url.URL) string {
	for _, re := range []*regexp.Regexp{metaOGSec1Re, metaOGSec2Re, metaOGImg1Re, metaOGImg2Re} {
		for _, m := range re.FindAllStringSubmatch(rawHTML, -1) {
			if len(m) != 2 {
				continue
			}
			unescaped := html.UnescapeString(m[1])
			if img := validImageURL(unescaped, baseURL); img != "" {
				if strings.HasPrefix(strings.ToLower(img), "http://") && hostname != "" && hostname != "127.0.0.1" && hostname != "localhost" {
					img = "https://" + img[len("http://"):]
				}
				return img
			}
		}
	}
	return ""
}

func hasForeignCurrencyInJSONLD(node any) bool {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if hasForeignCurrencyInJSONLD(item) {
				return true
			}
		}
	case map[string]any:
		if curr, ok := v["priceCurrency"].(string); ok {
			c := strings.ToUpper(strings.TrimSpace(curr))
			if c != "" && c != "RON" && c != "LEI" {
				return true
			}
		}
		for _, k := range []string{"@graph", "offers", "hasVariant", "itemListElement", "item"} {
			if child, ok := v[k]; ok && hasForeignCurrencyInJSONLD(child) {
				return true
			}
		}
	}
	return false
}

func findProductImageInJSONLD(node any, baseURL *url.URL) string {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if img := findProductImageInJSONLD(item, baseURL); img != "" {
				return img
			}
		}
	case map[string]any:
		if isProductType(v["@type"]) {
			if img := extractJSONLDImage(v["image"], baseURL); img != "" {
				return img
			}
		}
		for _, k := range []string{"@graph", "item"} {
			if child, ok := v[k]; ok {
				if img := findProductImageInJSONLD(child, baseURL); img != "" {
					return img
				}
			}
		}
	}
	return ""
}

func extractJSONLDImage(raw any, baseURL *url.URL) string {
	switch img := raw.(type) {
	case string:
		return validImageURL(html.UnescapeString(img), baseURL)
	case []any:
		for _, el := range img {
			if s := extractJSONLDImage(el, baseURL); s != "" {
				return s
			}
		}
	case map[string]any:
		for _, k := range []string{"url", "contentUrl"} {
			if s, ok := img[k].(string); ok {
				if v := validImageURL(html.UnescapeString(s), baseURL); v != "" {
					return v
				}
			}
		}
	}
	return ""
}

func findProductInJSONLD(node any, hostname string, baseURL *url.URL) *Result {
	switch v := node.(type) {
	case []any:
		for _, item := range v {
			if r := findProductInJSONLD(item, hostname, baseURL); r != nil {
				return r
			}
		}
	case map[string]any:
		if graph, ok := v["@graph"]; ok {
			if r := findProductInJSONLD(graph, hostname, baseURL); r != nil {
				return r
			}
		}
		if isProductType(v["@type"]) {
			name, _ := v["name"].(string)
			cleanTitle := strings.TrimSpace(html.UnescapeString(name))
			prodImg := extractJSONLDImage(v["image"], baseURL)
			if res := parseOffersNode(v["offers"], hostname); res != nil {
				res.Title = cleanTitle
				res.ImageURL = prodImg
				return res
			}
			if variants, ok := v["hasVariant"].([]any); ok {
				for _, vr := range variants {
					if vm, ok := vr.(map[string]any); ok {
						if res := parseOffersNode(vm["offers"], hostname); res != nil {
							res.Title = cleanTitle
							if vImg := extractJSONLDImage(vm["image"], baseURL); vImg != "" {
								res.ImageURL = vImg
							} else {
								res.ImageURL = prodImg
							}
							return res
						}
					}
				}
			}
		}
		if item, ok := v["item"]; ok {
			if r := findProductInJSONLD(item, hostname, baseURL); r != nil {
				return r
			}
		}
	}
	return nil
}

func isProductType(raw any) bool {
	switch t := raw.(type) {
	case string:
		return t == "Product" || t == "ProductGroup"
	case []any:
		for _, el := range t {
			if s, ok := el.(string); ok && (s == "Product" || s == "ProductGroup") {
				return true
			}
		}
	}
	return false
}

func parseOffersNode(offers any, hostname string) *Result {
	switch o := offers.(type) {
	case []any:
		for _, el := range o {
			if r := parseOffersNode(el, hostname); r != nil {
				return r
			}
		}
	case map[string]any:
		if nested, ok := o["offers"]; ok {
			if r := parseOffersNode(nested, hostname); r != nil {
				return r
			}
		}
		curr, _ := o["priceCurrency"].(string)
		curr = strings.ToUpper(strings.TrimSpace(curr))
		if curr != "" && curr != "RON" && curr != "LEI" {
			return nil
		}
		if curr == "" && !strings.HasSuffix(strings.ToLower(hostname), ".ro") {
			return nil
		}
		var price float64
		for _, key := range []string{"price", "lowPrice", "highPrice"} {
			if p, ok := parseAnyNumber(o[key]); ok && p > 0 {
				price = p
				break
			}
		}
		if price <= 0 {
			return nil
		}
		var inStock *bool
		if avail, ok := o["availability"].(string); ok {
			low := strings.ToLower(avail)
			if strings.Contains(low, "outofstock") || strings.Contains(low, "soldout") || strings.Contains(low, "discontinued") {
				f := false
				inStock = &f
			} else if strings.Contains(low, "instock") || strings.Contains(low, "limitedavailability") || strings.Contains(low, "preorder") {
				t := true
				inStock = &t
			}
		}
		return &Result{Price: price, InStock: inStock}
	}
	return nil
}

func parseAnyNumber(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, n > 0
	case string:
		return parseSimpleNumber(n)
	}
	return 0, false
}

func parseSimpleNumber(s string) (float64, bool) {
	clean := strings.TrimSpace(strings.ReplaceAll(s, "\u00a0", ""))
	clean = strings.ReplaceAll(clean, " ", "")
	if clean == "" {
		return 0, false
	}
	if strings.Contains(clean, ",") && strings.Contains(clean, ".") {
		if strings.LastIndex(clean, ",") > strings.LastIndex(clean, ".") {
			clean = strings.ReplaceAll(clean, ".", "")
			clean = strings.ReplaceAll(clean, ",", ".")
		} else {
			clean = strings.ReplaceAll(clean, ",", "")
		}
	} else if strings.Contains(clean, ",") {
		parts := strings.Split(clean, ",")
		if len(parts) == 2 && len(parts[1]) == 3 && len(parts[0]) <= 3 && parts[0] != "0" {
			clean = parts[0] + parts[1]
		} else {
			clean = strings.ReplaceAll(clean, ",", ".")
		}
	}
	v, err := strconv.ParseFloat(clean, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// ValidateHeroBatch validates up to maxURLs hero image candidates concurrently with a bounded timeout.
func (f *Fetcher) ValidateHeroBatch(ctx context.Context, urls []string, maxURLs int) map[string]HeroImageInfo {
	out := make(map[string]HeroImageInfo)
	if len(urls) == 0 {
		return out
	}
	if maxURLs <= 0 {
		maxURLs = 4
	}
	if len(urls) > maxURLs {
		urls = urls[:maxURLs]
	}
	batchCtx, cancel := context.WithTimeout(ctx, heroBatchTimeout)
	defer cancel()

	var (
		mu sync.Mutex
		wg sync.WaitGroup
	)
	for _, raw := range urls {
		wg.Add(1)
		go func(target string) {
			defer wg.Done()
			info := f.ValidateHeroImage(batchCtx, target)
			mu.Lock()
			out[target] = info
			mu.Unlock()
		}(raw)
	}
	wg.Wait()
	return out
}

// ValidateHeroImage performs a bounded SSRF-safe range GET and verifies image MIME, size, dimensions, and aspect ratio.
func (f *Fetcher) ValidateHeroImage(ctx context.Context, rawURL string) HeroImageInfo {
	u, _, err := ValidatePublicURL(rawURL, f.AllowPrivateForTest)
	if err != nil {
		return HeroImageInfo{}
	}
	reqCtx, cancel := context.WithTimeout(ctx, heroReqTimeout)
	defer cancel()

	client, transport := f.newSafeClient(heroReqTimeout)
	defer transport.CloseIdleConnections()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return HeroImageInfo{}
	}
	req.Header.Set("Range", "bytes=0-65535")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/webp,image/png,image/jpeg,image/gif,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return HeroImageInfo{}
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return HeroImageInfo{}
	}
	ct := strings.ToLower(strings.TrimSpace(strings.Split(resp.Header.Get("Content-Type"), ";")[0]))
	switch ct {
	case "image/jpeg", "image/png", "image/webp", "image/gif":
	default:
		return HeroImageInfo{}
	}
	if resp.ContentLength >= 0 && resp.ContentLength < heroMinContentLength {
		return HeroImageInfo{}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, heroMaxBytes))
	if err != nil || len(body) < heroMinReadBytes {
		return HeroImageInfo{}
	}

	w, h, ok := decodeImageDimensions(ct, body)
	if !ok || w <= 0 || h <= 0 {
		return HeroImageInfo{}
	}
	info := HeroImageInfo{Width: w, Height: h}
	if w >= heroMinDim && h >= heroMinDim {
		aspect := float64(w) / float64(h)
		if aspect >= heroMinAspect && aspect <= heroMaxAspect {
			info.Valid = true
		}
	}
	return info
}

func decodeImageDimensions(mime string, data []byte) (int, int, bool) {
	if mime == "image/webp" {
		return decodeWebPDimensions(data)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}

func decodeWebPDimensions(b []byte) (int, int, bool) {
	if len(b) < 20 || string(b[0:4]) != "RIFF" || string(b[8:12]) != "WEBP" {
		return 0, 0, false
	}
	switch string(b[12:16]) {
	case "VP8 ":
		if len(b) < 30 || b[23] != 0x9d || b[24] != 0x01 || b[25] != 0x2a {
			return 0, 0, false
		}
		w := int(binary.LittleEndian.Uint16(b[26:28]) & 0x3fff)
		h := int(binary.LittleEndian.Uint16(b[28:30]) & 0x3fff)
		return w, h, w > 0 && h > 0
	case "VP8L":
		if len(b) < 25 || b[20] != 0x2f {
			return 0, 0, false
		}
		bits := binary.LittleEndian.Uint32(b[21:25])
		w := int(bits&0x3fff) + 1
		h := int((bits>>14)&0x3fff) + 1
		return w, h, w > 0 && h > 0
	case "VP8X":
		if len(b) < 30 {
			return 0, 0, false
		}
		w := (int(b[24]) | int(b[25])<<8 | int(b[26])<<16) + 1
		h := (int(b[27]) | int(b[28])<<8 | int(b[29])<<16) + 1
		return w, h, w > 0 && h > 0
	}
	return 0, 0, false
}
