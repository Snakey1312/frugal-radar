package cost

import (
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"

	"frugal-radar/data"
	"frugal-radar/internal/store"
)

// StoreRule defines a Romanian merchant's courier-only shipping rule and metadata.
type StoreRule struct {
	ID                string   `json:"id"`
	Name              string   `json:"name"`
	Aliases           []string `json:"aliases"`
	Domains           []string `json:"domains"`
	BusinessModel     string   `json:"businessModel"` // "1p" | "marketplace_hybrid" | "marketplace_pure"
	Vertical          string   `json:"vertical"`
	CourierFee        float64  `json:"courierFee"`
	FreeThreshold     *float64 `json:"freeThreshold"`
	DynamicShipping   bool     `json:"dynamicShipping"`
	SearchURLTemplate string   `json:"searchUrlTemplate"`
	VerifiedAt        string   `json:"verifiedAt"`
}

type storesFile struct {
	Version int         `json:"version"`
	Stores  []StoreRule `json:"stores"`
}

// Offer represents a single deduplicated/size-grouped merchant listing.
type Offer struct {
	ID             string   `json:"id"`
	StoreID        string   `json:"storeId"`
	StoreName      string   `json:"storeName"`
	Domain         string   `json:"domain"`
	Title          string   `json:"title"`
	Subtitle       string   `json:"subtitle,omitempty"`
	Color          string   `json:"color,omitempty"`
	PackLabel      string   `json:"packLabel,omitempty"`
	URL            string   `json:"url"`
	LinkType       string   `json:"linkType"` // "store" | "google" | "search"
	ImageURL       string   `json:"imageUrl,omitempty"`
	ItemPrice      float64  `json:"itemPrice"`
	Currency       string   `json:"currency"`
	ShippingFee    *float64 `json:"shippingFee"`
	ShippingKnown  bool     `json:"shippingKnown"`
	ShippingHint   string   `json:"shippingHint,omitempty"` // "free" | "courier" | "marketplace" | "unknown"
	Total          float64  `json:"total"`
	TotalSuffix    string   `json:"totalSuffix"` // "" | "+" | "~"
	Breakdown      string   `json:"breakdown"`
	UnitPriceLabel string   `json:"unitPriceLabel"`
	UnitPriceVal   float64  `json:"unitPriceVal,omitempty"`
	Audience       string   `json:"audience"` // "" | "men" | "women" | "kids"
	Sizes          []string `json:"sizes"`
	InStock        *bool    `json:"inStock"`
	VariantNote    string   `json:"variantNote"`
	IsOutlier      bool     `json:"isOutlier,omitempty"`
	Source         string   `json:"source"` // "shopping" | "enriched"
}

// ProductGroup clusters offers belonging to one specific model/edition.
type ProductGroup struct {
	ID            string   `json:"id"`
	DisplayName   string   `json:"displayName"`
	ImageURL      string   `json:"imageUrl,omitempty"`
	IsPrimary     bool     `json:"isPrimary"`
	MinPrice      float64  `json:"minPrice"`
	StoreCount    int      `json:"storeCount"`
	Audiences     []string `json:"audiences"`
	Sizes         []string `json:"sizes"`
	Colors        []string `json:"colors,omitempty"`
	Packs         []string `json:"packs,omitempty"`
	Vertical      string   `json:"vertical,omitempty"`
	Offers        []Offer  `json:"offers"`
	Outliers      []Offer  `json:"outliers,omitempty"`
	HasUnitPrices bool     `json:"hasUnitPrices,omitempty"`
}

// UnpricedPDP is a direct RO store link discovered via /search when live price couldn't be fetched.
type UnpricedPDP struct {
	StoreName string `json:"storeName"`
	Domain    string `json:"domain"`
	Title     string `json:"title"`
	URL       string `json:"url"`
}

// EUOffer is an EU reference listing converted to approximate RON.
type EUOffer struct {
	Market              string   `json:"market"`
	StoreName           string   `json:"storeName"`
	Title               string   `json:"title"`
	LocalPrice          float64  `json:"localPrice"`
	LocalCurrency       string   `json:"localCurrency"`
	LocalPriceFormatted string   `json:"localPriceFormatted"`
	ApproxRON           float64  `json:"approxRon"`
	URL                 string   `json:"url"`
	LinkType            string   `json:"linkType"`
	ImageURL            string   `json:"imageUrl,omitempty"`
	Sizes               []string `json:"sizes"`
	Note                string   `json:"note"`
	ShipsToROHint       string   `json:"shipsToRoHint,omitempty"`
}

// SearchResult is the full payload returned to the Wails UI and CLI.
type SearchResult struct {
	Query          string             `json:"query"`
	CorrectedQuery string             `json:"correctedQuery,omitempty"`
	CachedAt       time.Time          `json:"cachedAt"`
	CacheHit       bool               `json:"cacheHit"`
	HiddenCount    int                `json:"hiddenCount"`
	Products       []ProductGroup     `json:"products"`
	UnpricedPDPs   []UnpricedPDP      `json:"unpricedPdps"`
	Prefs          store.Prefs        `json:"prefs"`
	PriceMemory    *store.PriceMemory `json:"priceMemory,omitempty"`
}

// EUResult holds on-demand EU comparison listings.
type EUResult struct {
	Query       string    `json:"query"`
	CachedAt    time.Time `json:"cachedAt"`
	CacheHit    bool      `json:"cacheHit"`
	Offers      []EUOffer `json:"offers"`
	HiddenCount int       `json:"hiddenCount"`
	FXNote      string    `json:"fxNote"`
}

// Catalog resolves RO store policies and computes landed costs.
type Catalog struct {
	stores []StoreRule
	byID   map[string]*StoreRule
}

// LoadCatalog parses the embedded data/stores.json.
func LoadCatalog() (*Catalog, error) {
	var parsed storesFile
	if err := json.Unmarshal(data.StoresJSON, &parsed); err != nil {
		return nil, err
	}
	byID := make(map[string]*StoreRule, len(parsed.Stores))
	for i := range parsed.Stores {
		s := &parsed.Stores[i]
		byID[s.ID] = s
	}
	return &Catalog{stores: parsed.Stores, byID: byID}, nil
}

// Stores returns a slice of all loaded store rules.
func (c *Catalog) Stores() []StoreRule {
	if c == nil {
		return nil
	}
	return c.stores
}

func Round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func normAlias(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	repl := strings.NewReplacer(
		"ă", "a", "â", "a", "î", "i", "ș", "s", "ş", "s", "ț", "t", "ţ", "t",
		"www.", "", " ", "", "-", "", "_", "", ".", "",
	)
	return repl.Replace(s)
}

func hostFromURL(rawURL string) string {
	if rawURL == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	h = strings.TrimPrefix(h, "www.")
	h = strings.TrimPrefix(h, "m.")
	return h
}

// ResolveRO resolves a Romanian store policy by direct URL host or RO store name/alias.
// Must NEVER be called for non-RO markets (prevents SK Dr.Max colliding with RO drmax.ro).
func (c *Catalog) ResolveRO(sourceName, rawURL string) *StoreRule {
	if c == nil {
		return nil
	}
	host := hostFromURL(rawURL)
	if host != "" && host != "google.com" && !strings.HasSuffix(host, ".google.com") {
		for i := range c.stores {
			s := &c.stores[i]
			for _, dom := range s.Domains {
				d := strings.ToLower(dom)
				if host == d || strings.HasSuffix(host, "."+d) {
					return s
				}
			}
		}
	}

	rawLow := strings.ToLower(strings.TrimSpace(sourceName))
	if rawLow == "" {
		return nil
	}
	if s := c.matchSourceName(rawLow); s != nil {
		return s
	}
	// Google Shopping often appends "Romania" / "România" to merchant names (e.g. "Altex Romania").
	for _, suf := range []string{" romania", " românia"} {
		if strings.HasSuffix(rawLow, suf) {
			trimmed := strings.TrimSpace(strings.TrimSuffix(rawLow, suf))
			if trimmed != "" {
				if s := c.matchSourceName(trimmed); s != nil {
					return s
				}
			}
		}
	}
	return nil
}

func (c *Catalog) matchSourceName(rawLow string) *StoreRule {
	normSrc := normAlias(rawLow)
	for i := range c.stores {
		s := &c.stores[i]
		if normSrc == normAlias(s.ID) || normSrc == normAlias(s.Name) {
			return s
		}
		for _, dom := range s.Domains {
			if rawLow == strings.ToLower(dom) || normSrc == normAlias(dom) {
				return s
			}
		}
		for _, al := range s.Aliases {
			if rawLow == strings.ToLower(al) || normSrc == normAlias(al) {
				return s
			}
		}
	}
	return nil
}

// CalculateOffer computes courier landed cost (card online innate standard) for one RO offer.
func (c *Catalog) CalculateOffer(o *Offer, prefs store.Prefs) {
	_ = prefs.Normalize()
	price := Round2(o.ItemPrice)
	o.ItemPrice = price
	if o.Currency == "" {
		o.Currency = "RON"
	}

	var rule *StoreRule
	if c != nil {
		if o.StoreID != "" {
			rule = c.byID[o.StoreID]
		}
		if rule == nil {
			rule = c.ResolveRO(o.StoreName, o.URL)
			if rule != nil {
				o.StoreID = rule.ID
				if o.Domain == "" && len(rule.Domains) > 0 {
					o.Domain = rule.Domains[0]
				}
			}
		}
	}

	// Preserve live delivery shipping fee parsed upstream (e.g. from Serper delivery string).
	if o.ShippingKnown {
		var fee float64
		if o.ShippingFee != nil {
			fee = Round2(*o.ShippingFee)
			if fee < 0 {
				fee = 0
			}
		}
		o.ShippingFee = &fee
		o.Total = Round2(price + fee)
		o.TotalSuffix = ""
		if fee == 0 {
			o.ShippingHint = "free"
			o.Breakdown = "free ship"
		} else {
			o.ShippingHint = "courier"
			o.Breakdown = fmt.Sprintf("%.2f + %.2f", price, fee)
		}
		return
	}

	// Marketplace hybrid/pure without live delivery: fail-closed (seller shipping varies).
	if rule != nil && (rule.BusinessModel == "marketplace_hybrid" || rule.BusinessModel == "marketplace_pure") {
		o.ShippingKnown = false
		o.ShippingFee = nil
		o.Total = price
		o.TotalSuffix = ""
		o.ShippingHint = "marketplace"
		o.Breakdown = "Seller shipping varies"
		return
	}

	// Unknown store or dynamic checkout shipping: never fake 0 RON free shipping.
	if rule == nil || rule.DynamicShipping {
		o.ShippingKnown = false
		o.ShippingFee = nil
		o.Total = price
		o.TotalSuffix = ""
		o.ShippingHint = "unknown"
		o.Breakdown = "+ ship ?"
		return
	}

	// 1P store with known courier rules.
	ship := Round2(rule.CourierFee)
	if ship <= 0 || (rule.FreeThreshold != nil && (*rule.FreeThreshold == 0 || price >= *rule.FreeThreshold)) {
		ship = 0
	}

	o.ShippingKnown = true
	o.ShippingFee = &ship
	o.Total = Round2(price + ship)
	o.TotalSuffix = ""
	if ship == 0 {
		o.ShippingHint = "free"
		o.Breakdown = "free ship"
	} else {
		o.ShippingHint = "courier"
		o.Breakdown = fmt.Sprintf("%.2f + %.2f", price, ship)
	}
}

// Reprice recalculates landed costs and resorts offers across all ProductGroups in <1ms.
func (c *Catalog) Reprice(res *SearchResult, prefs store.Prefs) {
	if res == nil {
		return
	}
	prefs = prefs.Normalize()
	res.Prefs = prefs

	for gi := range res.Products {
		g := &res.Products[gi]
		g.HasUnitPrices = false
		seenStores := make(map[string]struct{}, len(g.Offers))

		for oi := range g.Offers {
			o := &g.Offers[oi]
			c.CalculateOffer(o, prefs)
			if o.UnitPriceVal > 0 {
				g.HasUnitPrices = true
			}
			seenStores[strings.ToLower(o.StoreName)] = struct{}{}
		}
		for oi := range g.Outliers {
			c.CalculateOffer(&g.Outliers[oi], prefs)
		}

		sort.SliceStable(g.Offers, func(i, j int) bool {
			a, b := g.Offers[i], g.Offers[j]
			aOOS := a.InStock != nil && !*a.InStock
			bOOS := b.InStock != nil && !*b.InStock
			if aOOS != bOOS {
				return !aOOS
			}
			if math.Abs(a.Total-b.Total) > 0.005 {
				return a.Total < b.Total
			}
			if a.ShippingKnown != b.ShippingKnown {
				return a.ShippingKnown
			}
			return strings.ToLower(a.StoreName) < strings.ToLower(b.StoreName)
		})

		if len(g.Offers) > 0 {
			g.MinPrice = Round2(g.Offers[0].Total)
		} else {
			g.MinPrice = 0
		}
		g.StoreCount = len(seenStores)
	}
}

// ConvertEUOffers converts local EU prices to ApproxRON and sorts cheapest first.
func ConvertEUOffers(offers []EUOffer, fx store.FXRates) []EUOffer {
	out := make([]EUOffer, len(offers))
	copy(out, offers)
	for i := range out {
		if ron, ok := fx.ConvertToRON(out[i].LocalPrice, out[i].LocalCurrency); ok {
			out[i].ApproxRON = Round2(ron)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].ApproxRON, out[j].ApproxRON
		if (a > 0) != (b > 0) {
			return a > 0
		}
		if a != b {
			return a < b
		}
		return out[i].Market < out[j].Market
	})
	return out
}
