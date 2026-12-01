package cost

import (
	"testing"

	"frugal-radar/internal/store"
)

func TestSlimCatalogSchemaAndNewStores(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	if len(cat.Stores()) != 49 {
		t.Fatalf("expected 49 stores (35 existing + 14 new), got %d", len(cat.Stores()))
	}

	dec := cat.ResolveRO("Decathlon", "https://www.decathlon.ro/p/123")
	if dec == nil || dec.BusinessModel != "marketplace_hybrid" {
		t.Fatalf("expected decathlon to be marketplace_hybrid, got %+v", dec)
	}

	ep := cat.ResolveRO("epantofi", "")
	if ep == nil || ep.SearchURLTemplate != "https://www.epantofi.ro/catalogsearch/result/?q={query}" {
		t.Fatalf("expected epantofi searchUrlTemplate populated, got %+v", ep)
	}

	sz := cat.ResolveRO("Sizeer", "")
	if sz == nil || sz.SearchURLTemplate != "https://sizeer.ro/cauta?query={query}" {
		t.Fatalf("expected sizeer searchUrlTemplate populated, got %+v", sz)
	}

	ded := cat.ResolveRO("Dedeman", "")
	if ded == nil || !ded.DynamicShipping {
		t.Fatalf("expected dedeman dynamicShipping=true, got %+v", ded)
	}

	requiredDomains := []string{
		"shopsector.ro", "itgalaxy.ro", "shop4pc.ro", "f64.ro", "avstore.ro",
		"istyle.ro", "modivo.ro", "buzzsneakers.ro", "officeshoes.ro",
		"ccc.eu", "deichmann.ro", "vitamix.ro", "vegis.ro", "mega-proteine.ro",
	}
	for _, dom := range requiredDomains {
		r := cat.ResolveRO("", "https://www."+dom+"/produs")
		if r == nil {
			t.Fatalf("expected %s to resolve in catalog", dom)
		}
		if r.VerifiedAt != "2026-11-29" {
			t.Fatalf("expected verifiedAt 2026-11-29 on %s, got %q", dom, r.VerifiedAt)
		}
	}

	ss := cat.ResolveRO("", "https://www.shopsector.ro/produs-x")
	if ss == nil || ss.Name != "ShopSector.RO" || ss.Vertical != "footwear" || ss.CourierFee != 19.90 || ss.FreeThreshold != nil {
		t.Fatalf("unexpected shopsector rule: %+v", ss)
	}
}

func TestUnknownAndDynamicShippingHonesty(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	unknown := Offer{StoreName: "OnSize Romania", ItemPrice: 879.00}
	cat.CalculateOffer(&unknown, store.DefaultPrefs())
	if unknown.ShippingKnown || unknown.ShippingFee != nil || unknown.Total != 879.00 ||
		unknown.TotalSuffix != "" || unknown.ShippingHint != "unknown" || unknown.Breakdown != "+ ship ?" {
		t.Fatalf("expected unknown shipping honesty, got %+v", unknown)
	}

	dyn := Offer{StoreName: "Dedeman", ItemPrice: 250.00}
	cat.CalculateOffer(&dyn, store.DefaultPrefs())
	if dyn.ShippingKnown || dyn.ShippingFee != nil || dyn.Total != 250.00 ||
		dyn.TotalSuffix != "" || dyn.ShippingHint != "unknown" || dyn.Breakdown != "+ ship ?" {
		t.Fatalf("expected dynamic shipping honesty, got %+v", dyn)
	}
}

func TestMarketplaceFailClosedAndLiveDeliveryPreserved(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	marketplaces := []string{"emag", "altex", "Altex Romania", "cel", "fashiondays", "zalando", "elefant", "trendyol", "decathlon", "Decathlon Romania"}
	for _, name := range marketplaces {
		o := Offer{StoreName: name, ItemPrice: 300.00}
		cat.CalculateOffer(&o, store.DefaultPrefs())
		if o.ShippingKnown || o.ShippingFee != nil || o.Total != 300.00 || o.TotalSuffix != "" ||
			o.ShippingHint != "marketplace" || o.Breakdown != "Seller shipping varies" {
			t.Fatalf("expected fail-closed marketplace shipping for %s, got %+v", name, o)
		}
	}

	// Live Serper delivery parsed upstream must be preserved even for marketplace stores.
	liveFee := 12.50
	livePaid := Offer{
		StoreName:     "eMAG",
		URL:           "https://www.emag.ro/produs/pd/123/",
		ItemPrice:     100.00,
		ShippingKnown: true,
		ShippingFee:   &liveFee,
	}
	cat.CalculateOffer(&livePaid, store.DefaultPrefs())
	if !livePaid.ShippingKnown || livePaid.ShippingFee == nil || *livePaid.ShippingFee != 12.50 ||
		livePaid.Total != 112.50 || livePaid.ShippingHint != "courier" || livePaid.Breakdown != "100.00 + 12.50" {
		t.Fatalf("expected preserved live shipping fee, got %+v", livePaid)
	}

	zeroFee := 0.0
	liveFree := Offer{
		StoreName:     "Trendyol.ro",
		ItemPrice:     100.00,
		ShippingKnown: true,
		ShippingFee:   &zeroFee,
	}
	cat.CalculateOffer(&liveFree, store.DefaultPrefs())
	if !liveFree.ShippingKnown || liveFree.Total != 100.00 || liveFree.ShippingHint != "free" || liveFree.Breakdown != "free ship" {
		t.Fatalf("expected preserved live free shipping, got %+v", liveFree)
	}
}

func Test1PCourierAndFreeThreshold(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	// GymBeam.ro below 199 free threshold -> 93.90 + 14.90 = 108.80
	gb := Offer{StoreName: "GymBeam.ro", ItemPrice: 93.90}
	cat.CalculateOffer(&gb, store.DefaultPrefs())
	if !gb.ShippingKnown || gb.Total != 108.80 || gb.ShippingHint != "courier" || gb.Breakdown != "93.90 + 14.90" {
		t.Fatalf("unexpected GymBeam below-threshold calc: %+v", gb)
	}

	// GymBeam.ro at threshold -> free ship
	gbFree := Offer{StoreName: "GymBeam.ro", ItemPrice: 199.00}
	cat.CalculateOffer(&gbFree, store.DefaultPrefs())
	if !gbFree.ShippingKnown || gbFree.ShippingFee == nil || *gbFree.ShippingFee != 0 ||
		gbFree.Total != 199.00 || gbFree.ShippingHint != "free" || gbFree.Breakdown != "free ship" {
		t.Fatalf("unexpected GymBeam free-threshold calc: %+v", gbFree)
	}

	// ShopSector.RO has no free threshold -> always 19.90
	ss := Offer{StoreName: "ShopSector.RO", URL: "https://www.shopsector.ro/ghete", ItemPrice: 500.00}
	cat.CalculateOffer(&ss, store.DefaultPrefs())
	if !ss.ShippingKnown || ss.Total != 519.90 || ss.ShippingHint != "courier" || ss.Breakdown != "500.00 + 19.90" {
		t.Fatalf("unexpected ShopSector calc: %+v", ss)
	}

	// RO Dr.Max lookup
	if r := cat.ResolveRO("Dr.Max", ""); r == nil || r.ID != "drmax" {
		t.Fatalf("expected RO Dr.Max lookup to work in RO context, got %+v", r)
	}

	// Deichmann RO PDP on deichmann.com/ro-ro must resolve to deichmann
	if r := cat.ResolveRO("Deichmann Romania", "https://www.deichmann.com/ro-ro/p/boot-123"); r == nil || r.ID != "deichmann" {
		t.Fatalf("expected deichmann.com/ro-ro to resolve to deichmann, got %+v", r)
	}
}

func TestRepriceOOSSortMinPriceTotalAndUnitPrices(t *testing.T) {
	cat, err := LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	inStockTrue := true
	inStockFalse := false

	res := &SearchResult{
		Query: "creatine",
		Products: []ProductGroup{
			{
				ID:          "p1",
				DisplayName: "Creatine 500g",
				Offers: []Offer{
					// Cheapest itemPrice, but OOS -> must sort to BOTTOM!
					{ID: "oos", StoreName: "ShopSector.RO", ItemPrice: 50.00, InStock: &inStockFalse},
					// Unknown shipping (Total 105.00), ties with eMAG (Total 105.00), both ShippingKnown=false -> StoreName order
					{ID: "unk", StoreName: "ZebraShop", ItemPrice: 105.00, InStock: nil},
					// 1P store: 90.10 + 14.90 = 105.00, ShippingKnown=true -> beats ShippingKnown=false on tie!
					{ID: "gb", StoreName: "GymBeam.ro", ItemPrice: 90.10, UnitPriceVal: 18.02, InStock: &inStockTrue},
					// Marketplace: 105.00, ShippingKnown=false
					{ID: "emag", StoreName: "eMAG", ItemPrice: 105.00, InStock: &inStockTrue},
				},
			},
		},
	}

	cat.Reprice(res, store.DefaultPrefs())
	g := res.Products[0]

	if len(g.Offers) != 4 {
		t.Fatalf("expected 4 offers, got %d", len(g.Offers))
	}
	if g.Offers[0].ID != "gb" {
		t.Fatalf("expected known-shipping GymBeam first on 105.00 tie, got %s (%+v)", g.Offers[0].ID, g.Offers[0])
	}
	if g.Offers[1].ID != "emag" || g.Offers[2].ID != "unk" {
		t.Fatalf("expected eMAG then ZebraShop after known-shipping tie, got %s, %s", g.Offers[1].ID, g.Offers[2].ID)
	}
	if g.Offers[3].ID != "oos" {
		t.Fatalf("expected OOS offer sorted to bottom, got %s last", g.Offers[3].ID)
	}
	if g.MinPrice != 105.00 {
		t.Fatalf("expected g.MinPrice == first offer Total (105.00), got %.2f", g.MinPrice)
	}
	if !g.HasUnitPrices {
		t.Fatalf("expected g.HasUnitPrices == true")
	}
	if g.StoreCount != 4 {
		t.Fatalf("expected g.StoreCount == 4, got %d", g.StoreCount)
	}
}
