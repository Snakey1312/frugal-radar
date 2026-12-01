package serper

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	DefaultBaseURL    = "https://google.serper.dev"
	DefaultSuggestURL = "https://suggestqueries.google.com/complete/search"
	suggestCacheTTL   = 5 * time.Minute
	suggestTimeout    = 1200 * time.Millisecond
	suggestMaxResults = 6
)

var defaultSuggestHTTPClient = &http.Client{Timeout: suggestTimeout}

// ShoppingItem mirrors a Google Shopping card returned by Serper /shopping.
type ShoppingItem struct {
	Title     string  `json:"title"`
	Source    string  `json:"source"`
	Price     string  `json:"price"`
	Link      string  `json:"link"`
	ImageURL  string  `json:"imageUrl"`
	Delivery  string  `json:"delivery"`
	Rating    float64 `json:"rating"`
	ProductID string  `json:"productId"`
	Position  int     `json:"position"`
}

// OrganicItem mirrors an organic Google search hit returned by Serper /search.
type OrganicItem struct {
	Title      string `json:"title"`
	Link       string `json:"link"`
	Snippet    string `json:"snippet"`
	PriceRange string `json:"priceRange"`
	Position   int    `json:"position"`
}

// RawRO holds the parallel RO /shopping and /search responses for a query.
type RawRO struct {
	Query       string         `json:"query"`
	Shopping    []ShoppingItem `json:"shopping"`
	Organic     []OrganicItem  `json:"organic"`
	FetchedAt   time.Time      `json:"fetchedAt"`
	ShoppingErr bool           `json:"-"`
}

// RawEU holds parallel EU /shopping responses keyed by market code (hu, de, sk, pl).
type RawEU struct {
	Query     string                    `json:"query"`
	Markets   map[string][]ShoppingItem `json:"markets"`
	FetchedAt time.Time                 `json:"fetchedAt"`
}

// DefaultEUMarkets defines the nearby EU hubs queried when the user checks EU prices.
var DefaultEUMarkets = []string{"hu", "de", "sk", "pl"}

type suggestCacheEntry struct {
	items     []string
	expiresAt time.Time
}

// Client calls the Serper.dev JSON API and Google Suggest.
type Client struct {
	BaseURL    string
	SuggestURL string
	HTTP       *http.Client

	suggestMu    sync.Mutex
	suggestCache map[string]suggestCacheEntry
}

// NewClient creates a Serper client with a safe default timeout.
func NewClient() *Client {
	return &Client{
		BaseURL: DefaultBaseURL,
		HTTP:    &http.Client{Timeout: 10 * time.Second},
	}
}

type serperReq struct {
	Q   string `json:"q"`
	GL  string `json:"gl"`
	HL  string `json:"hl"`
	Num int    `json:"num"`
}

type shoppingResp struct {
	Shopping []ShoppingItem `json:"shopping"`
	Message  string         `json:"message"`
}

type searchResp struct {
	Organic []OrganicItem `json:"organic"`
	Message string        `json:"message"`
}

func (c *Client) postJSON(ctx context.Context, apiKey, path string, payload serperReq, out any) error {
	key := strings.TrimSpace(apiKey)
	if key == "" {
		return errors.New("Missing Serper API key — add it in Preferences")
	}
	base := strings.TrimRight(c.BaseURL, "/")
	if base == "" {
		base = DefaultBaseURL
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-API-KEY", key)
	req.Header.Set("Content-Type", "application/json")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 10 * time.Second}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 2*1024*1024))
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return errors.New("Invalid Serper API key — check Preferences")
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		return errors.New("Serper API rate limit or quota reached")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Serper HTTP %d", resp.StatusCode)
	}
	return json.Unmarshal(raw, out)
}

// SearchRO executes /shopping and /search for Romania in parallel (2 Serper credits).
func (c *Client) SearchRO(ctx context.Context, apiKey, query string) (*RawRO, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil, errors.New("Enter at least 2 characters")
	}

	var (
		shopOut shoppingResp
		webOut  searchResp
		shopErr error
		webErr  error
		wg      sync.WaitGroup
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		shopErr = c.postJSON(ctx, apiKey, "/shopping", serperReq{Q: q, GL: "ro", HL: "ro", Num: 20}, &shopOut)
	}()
	go func() {
		defer wg.Done()
		webErr = c.postJSON(ctx, apiKey, "/search", serperReq{Q: q + " pret", GL: "ro", HL: "ro", Num: 10}, &webOut)
	}()
	wg.Wait()

	if shopErr != nil && webErr != nil {
		return nil, shopErr
	}
	return &RawRO{
		Query:       q,
		Shopping:    shopOut.Shopping,
		Organic:     webOut.Organic,
		FetchedAt:   time.Now().UTC(),
		ShoppingErr: shopErr != nil,
	}, nil
}

// SearchEU executes /shopping in parallel for the requested EU country codes.
func (c *Client) SearchEU(ctx context.Context, apiKey, query string, markets []string) (*RawEU, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil, errors.New("Enter at least 2 characters")
	}
	if len(markets) == 0 {
		markets = DefaultEUMarkets
	}

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		firstEr error
	)
	out := make(map[string][]ShoppingItem, len(markets))
	for _, m := range markets {
		gl := strings.ToLower(strings.TrimSpace(m))
		if gl == "" {
			continue
		}
		wg.Add(1)
		go func(country string) {
			defer wg.Done()
			var resp shoppingResp
			err := c.postJSON(ctx, apiKey, "/shopping", serperReq{Q: q, GL: country, HL: country, Num: 10}, &resp)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				if firstEr == nil {
					firstEr = err
				}
				return
			}
			out[country] = resp.Shopping
		}(gl)
	}
	wg.Wait()

	if len(out) == 0 && firstEr != nil {
		return nil, firstEr
	}
	return &RawEU{
		Query:     q,
		Markets:   out,
		FetchedAt: time.Now().UTC(),
	}, nil
}

// Suggest fetches up to 6 Romanian Google Suggest autocomplete queries using 0 Serper credits.
// Always fails open (returns nil on short prefixes, errors, or non-200 responses).
func (c *Client) Suggest(ctx context.Context, prefix string) []string {
	q := strings.TrimSpace(prefix)
	if len(q) < 3 {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	key := strings.ToLower(q)
	now := time.Now()

	c.suggestMu.Lock()
	if entry, ok := c.suggestCache[key]; ok && now.Before(entry.expiresAt) {
		out := make([]string, len(entry.items))
		copy(out, entry.items)
		c.suggestMu.Unlock()
		return out
	}
	c.suggestMu.Unlock()

	base := strings.TrimSpace(c.SuggestURL)
	if base == "" {
		base = DefaultSuggestURL
	}
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	targetURL := base + sep + "client=firefox&hl=ro&gl=ro&ie=utf-8&oe=utf-8&q=" + url.QueryEscape(q)

	sctx, cancel := context.WithTimeout(ctx, suggestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(sctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36")

	httpClient := c.HTTP
	if httpClient == nil {
		httpClient = defaultSuggestHTTPClient
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if err != nil {
		return nil
	}

	var tuple []json.RawMessage
	if err := json.Unmarshal(raw, &tuple); err != nil || len(tuple) < 2 {
		return nil
	}
	var suggestions []string
	if err := json.Unmarshal(tuple[1], &suggestions); err != nil {
		return nil
	}

	seen := make(map[string]struct{}, suggestMaxResults)
	out := make([]string, 0, suggestMaxResults)
	for _, s := range suggestions {
		clean := strings.TrimSpace(s)
		if clean == "" {
			continue
		}
		low := strings.ToLower(clean)
		if _, dup := seen[low]; dup {
			continue
		}
		seen[low] = struct{}{}
		out = append(out, clean)
		if len(out) >= suggestMaxResults {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}

	cached := make([]string, len(out))
	copy(cached, out)
	c.suggestMu.Lock()
	if c.suggestCache == nil {
		c.suggestCache = make(map[string]suggestCacheEntry)
	} else if len(c.suggestCache) > 256 {
		for k, v := range c.suggestCache {
			if !now.Before(v.expiresAt) {
				delete(c.suggestCache, k)
			}
		}
	}
	c.suggestCache[key] = suggestCacheEntry{
		items:     cached,
		expiresAt: time.Now().Add(suggestCacheTTL),
	}
	c.suggestMu.Unlock()

	return out
}
