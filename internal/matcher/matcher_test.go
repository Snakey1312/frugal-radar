package matcher

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"frugal-radar/internal/cost"
	"frugal-radar/internal/enrich"
	"frugal-radar/internal/serper"
	"frugal-radar/internal/store"
)

func TestPriceParsingProbeCases(t *testing.T) {
	cases := []struct {
		raw  string
		want float64
		cur  string
	}{
		{"93,90\u00a0RON", 93.90, "RON"},
		{"1.442,01\u00a0RON", 1442.01, "RON"},
		{"25\u00a0350\u00a0Ft", 25350, "HUF"},
		{"4990\u00a0Ft", 4990, "HUF"},
		{"19,95\u00a0€", 19.95, "EUR"},
		{"145.54 RON", 145.54, "RON"},
		{"129.00 CHF", 129.00, "CHF"},
		{"499 SEK", 499, "SEK"},
		{"350 NOK", 350, "NOK"},
		{"249 DKK", 249, "DKK"},
		{"5990 RSD", 5990, "RSD"},
		{"450 MDL", 450, "MDL"},
		{"1200 UAH", 1200, "UAH"},
		{"890 TRY", 890, "TRY"},
		{"200 CAD", 200, "CAD"},
		{"soft 100", 100, "RON"},
	}
	for _, tc := range cases {
		got, cur, ok := ParsePrice(tc.raw)
		if !ok || got != tc.want || cur != tc.cur {
			t.Fatalf("ParsePrice(%q) = (%v, %q, %v), want (%v, %q, true)", tc.raw, got, cur, ok, tc.want, tc.cur)
		}
	}
}

func TestGymBeamVeinzROProbeRegression(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	raw := &serper.RawRO{
		Query:     "GymBeam Veinz",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "GymBeam Veinz Pre-workout 500 g", Source: "GymBeam.ro", Price: "93,90\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=veinz1"},
			{Title: "GymBeam Veinz Pre-workout 500 g", Source: "GymBeam.ro", Price: "93,90\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=veinz2"},
			{Title: "GymBeam Veinz Pre-workout 500 g", Source: "GymBeam.ro", Price: "93,90\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=veinz3"},
			{Title: "GymBeam Thor 210 g", Source: "Notino.ro", Price: "68,00\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=thor"},
			{Title: "GymBeam Seu de vită", Source: "GymBeam.ro", Price: "30,90\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=seu"},
			{Title: "GymBeam Vișine liofilizate 100 g", Source: "GymBeam.ro", Price: "43,90\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=visine"},
		},
		Organic: []serper.OrganicItem{
			{Title: "Veinz Pre-workout", Link: "https://gymbeam.ro/veinz-pre-workout-gymbeam.html"},
			{Title: "Stimulente", Link: "https://gymbeam.ro/anabolizanti-si-stimulente"},
			{Title: "Veinz Pre-antrenament - GymBeam - Lemon Cola - 500 g", Link: "https://www.planta-medicinala.ro/gymbeam/22296-veinz.html"},
			{Title: "Veinz Pre-workout, GymBeam, 500 g, wild cherry", Link: "https://www.emag.ro/veinz-pre-workout/pd/D3Q53R3BM/"},
			{Title: "GymBeam Veinz Pre-workout", Link: "https://gymbeam.hu/veinz-pre-workout-gymbeam.html"},
			{Title: "GymBeam Veinz Facebook", Link: "https://www.facebook.com/GymBeamHr/videos/123"},
		},
	}

	res := BuildSearchResult(context.Background(), "GymBeam Veinz", raw, cat, nil, store.DefaultPrefs(), false)
	if res.HiddenCount != 3 {
		t.Fatalf("expected 3 noise items hidden, got %d", res.HiddenCount)
	}
	if len(res.Products) != 1 {
		t.Fatalf("expected 1 product group (auto-skip picker), got %d: %+v", len(res.Products), res.Products)
	}
	if len(res.Products[0].Offers) != 1 {
		t.Fatalf("expected 3 GymBeam clones collapsed to 1, got %d", len(res.Products[0].Offers))
	}
	off := res.Products[0].Offers[0]
	if off.LinkType != "store" || off.URL != "https://gymbeam.ro/veinz-pre-workout-gymbeam.html" {
		t.Fatalf("expected GymBeam link upgraded to direct PDP, got %s (%s)", off.LinkType, off.URL)
	}
	if off.Total != 108.80 {
		t.Fatalf("expected landed total 108.80, got %v", off.Total)
	}
	if len(res.UnpricedPDPs) != 2 {
		t.Fatalf("expected 2 unpriced RO PDPs (planta-medicinala + emag), got %+v", res.UnpricedPDPs)
	}
}

func TestNikeAirMaxPlusSubmodelsSizesAndNullLinks(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	raw := &serper.RawRO{
		Query:     "Nike Air Max Plus Black",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Nike Air Max Plus Triple Black, 45", Source: "OnSize Romania", Price: "879,00\u00a0RON", Link: ""},
			{Title: "Nike Air Max Plus Triple Black, 45.5", Source: "OnSize Romania", Price: "879,00\u00a0RON", Link: ""},
			{Title: "Nike Air Max Plus Triple Black, 41", Source: "OnSize Romania", Price: "888,00\u00a0RON", Link: ""},
			{Title: "Nike Air Max Plus Triple Black, 41", Source: "OnSize Romania", Price: "879,00\u00a0RON", Link: ""},
			{Title: "NIKE AIR MAX PLUS Triple Black 40,5", Source: "balazskicks.com", Price: "880,00\u00a0RON", Link: ""},
			{Title: "Nike Air Max Plus Triple Black TN - Outsole 36.5 - GS", Source: "Outsole", Price: "999,00\u00a0RON", Link: ""},
			{Title: "Nike Air Max Plus Triple Black Bărbați - 42", Source: "trendyol", Price: "899,40\u00a0RON", Link: ""},
			{Title: "Nike Bărbați Air Max Plus", Source: "Skroutz.ro", Price: "844,06\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=sk"},
			{Title: "Sneakers Nike Air Max Plus TN SE Black", Source: "Footshop.ro", Price: "720,00\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=fs1"},
			{Title: "Nike Air Max Plus SE Women's Shoes", Source: "Footshop.ro", Price: "720,00\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=fs2"},
			{Title: "NIKE Air MAX PLUS III men Lowtop", Source: "Coproom", Price: "1.442,01\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=iii"},
			{Title: "Nike Air Max Plus TN VII EUR", Source: "Coproom", Price: "1.121,56\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=vii"},
			{Title: "A-COLD-WALL Men's x Nike Air Max Plus Black", Source: "Coproom", Price: "1.148,27\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=acw"},
			{Title: "Nike Bărbați Air Max Plus Drift Shoes", Source: "MTHOR", Price: "3.247,20\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=drift"},
			{Title: "bărbați Nike Air Max Plus Utility Shoes", Source: "Coproom", Price: "1.869,27\u00a0RON", Link: "https://www.google.com/search?ibp=oshop&q=util"},
		},
	}

	res := BuildSearchResult(context.Background(), "Nike Air Max Plus Black", raw, cat, nil, store.DefaultPrefs(), false)
	if len(res.Products) != 8 {
		t.Fatalf("expected 8 model groups (Primary, Kids, SE, III, VII, ACW, Drift, Utility), got %d", len(res.Products))
	}
	primary := res.Products[0]
	if !primary.IsPrimary {
		t.Fatalf("expected primary Air Max Plus group first, got %+v", primary)
	}
	// OnSize 4 rows should collapse into 1 offer with 3 sizes (41, 45, 45.5) at 879, without dead google ibp=oshop links.
	var onSizeCount int
	for _, o := range primary.Offers {
		if strings.Contains(o.URL, "ibp=oshop") || strings.Contains(o.URL, "/shopping/product/") {
			t.Fatalf("dead Google Shopping drawer link emitted: %s", o.URL)
		}
		if o.StoreName == "OnSize Romania" {
			onSizeCount++
			if len(o.Sizes) != 3 || o.ItemPrice != 879 || o.LinkType != "search" || o.URL == "" || o.ShippingHint != "unknown" {
				t.Fatalf("unexpected OnSize grouped offer: %+v", o)
			}
		}
	}
	if onSizeCount != 1 {
		t.Fatalf("expected OnSize collapsed to 1 row, got %d", onSizeCount)
	}
	var kidsGroup *cost.ProductGroup
	for i := range res.Products {
		if strings.Contains(res.Products[i].DisplayName, "(Kids)") {
			kidsGroup = &res.Products[i]
			break
		}
	}
	if kidsGroup == nil || kidsGroup.IsPrimary || len(kidsGroup.Offers) != 1 || kidsGroup.Offers[0].Audience != "kids" {
		t.Fatalf("expected Outsole GS split into non-primary Kids group, got %+v", kidsGroup)
	}
}

func TestAccessoryGateAndEUMultipack(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query: "iPhone 15",
		Shopping: []serper.ShoppingItem{
			{Title: "Telefon APPLE iPhone 15 5G, 128GB", Source: "Altex", Price: "3.749,99 RON"},
			{Title: "Husa telefon APPLE iPhone 15 Plus Silicone Case", Source: "Altex", Price: "25,19 RON"},
		},
	}
	res := BuildSearchResult(context.Background(), "iPhone 15", raw, cat, nil, store.DefaultPrefs(), false)
	if len(res.Products) != 1 || len(res.Products[0].Offers) != 1 || res.HiddenCount != 1 {
		t.Fatalf("expected iPhone case rejected, got products=%+v hidden=%d", res.Products, res.HiddenCount)
	}
	if res.Products[0].Offers[0].UnitPriceLabel != "" || res.Products[0].Offers[0].UnitPriceVal != 0 {
		t.Fatalf("expected no GB unit price on iPhone 15, got %+v", res.Products[0].Offers[0])
	}

	euRaw := &serper.RawEU{
		Query: "GymBeam Veinz",
		Markets: map[string][]serper.ShoppingItem{
			"hu": {
				{Title: "GymBeam Veinz Pre-workout 500 g", Source: "GymBeam.hu", Price: "4990\u00a0Ft", Link: "https://www.google.com/search?ibp=oshop&q=hu1"},
				{Title: "Gymbeam - veinz pre-workout - 3 x 500 g", Source: "gymstore.hu", Price: "25\u00a0350\u00a0Ft"},
				{Title: "GymBeam Thor 210 g", Source: "GymBeam.hu", Price: "3990\u00a0Ft"},
			},
			"sk": {
				{Title: "GymBeam Veinz Pre-workout", Source: "Dr.Max", Price: "20,95\u00a0€"},
			},
			"de": {
				{Title: "GymBeam Veinz Pre-workout 3 x 500 g", Source: "Amazon.de", Price: "52,00\u00a0€", Link: "https://www.amazon.de/dp/B00123"},
			},
		},
	}
	eu := BuildEUResult("GymBeam Veinz", euRaw, store.DefaultFXRates(), false)
	if len(eu.Offers) != 4 || eu.HiddenCount != 1 {
		t.Fatalf("unexpected EU result: offers=%d hidden=%d", len(eu.Offers), eu.HiddenCount)
	}
	if eu.Offers[0].Market != "HU" || eu.Offers[0].ApproxRON < 60 || eu.Offers[0].ApproxRON > 65 {
		t.Fatalf("unexpected EU #1 offer: %+v", eu.Offers[0])
	}
	if eu.Offers[0].ShipsToROHint != "Ships to RO" || strings.Contains(eu.Offers[0].URL, "ibp=oshop") {
		t.Fatalf("unexpected GymBeam.hu EU hint/URL: %+v", eu.Offers[0])
	}
	var foundAmazon bool
	for _, o := range eu.Offers {
		if o.StoreName == "Amazon.de" {
			foundAmazon = true
			if o.ShipsToROHint != "Ships to RO (free >€49)" {
				t.Fatalf("expected Amazon.de >€49 free shipping hint, got %q", o.ShipsToROHint)
			}
		}
	}
	if !foundAmazon {
		t.Fatalf("expected Amazon.de EU offer")
	}
}

func TestTimberlandsPluralAndBroadModelClustering(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query:     "Timberlands",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Ghete Timberland 6 Inch Premium Galben 42", Source: "epantofi.ro", Price: "799,00\u00a0RON"},
			{Title: "Timberland 6-Inch Premium Waterproof Boot", Source: "Answear.ro", Price: "849,00\u00a0RON"},
			{Title: "Ghete Timberland Euro Sprint Hiker Barbati 43", Source: "Fashion Days", Price: "499,00\u00a0RON"},
			{Title: "Timberland Field Trekker Low", Source: "Sizeer.ro", Price: "449,00\u00a0RON"},
		},
	}
	res := BuildSearchResult(context.Background(), "Timberlands", raw, cat, nil, store.DefaultPrefs(), false)
	if len(res.Products) != 3 {
		t.Fatalf("expected 3 Timberland model groups (6 Inch Premium, Euro Sprint, Field Trekker), got %d: %+v", len(res.Products), res.Products)
	}
	found6Inch := false
	for _, g := range res.Products {
		if g.DisplayName == "Timberland 6 Inch Premium" {
			found6Inch = true
			if g.StoreCount != 2 || len(g.Sizes) != 1 || g.Sizes[0] != "42" {
				t.Fatalf("unexpected 6 Inch group: %+v", g)
			}
		}
	}
	if !found6Inch {
		t.Fatalf("expected 'Timberland 6 Inch Premium' group, got %+v", res.Products)
	}

	raw2 := &serper.RawRO{
		Query:     "Air Force 1s",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Nike Air Force 1 '07 White", Source: "Sizeer.ro", Price: "549,00 RON"},
		},
	}
	res2 := BuildSearchResult(context.Background(), "Air Force 1s", raw2, cat, nil, store.DefaultPrefs(), false)
	if len(res2.Products) != 1 || len(res2.Products[0].Offers) != 1 {
		t.Fatalf("expected Air Force 1s to match Air Force 1 '07, got %+v", res2.Products)
	}

	raw3 := &serper.RawRO{
		Query:     "One Blade 360",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Aparat Philips OneBlade 360 QP2724/20", Source: "Altex", Price: "199,90 RON"},
		},
	}
	res3 := BuildSearchResult(context.Background(), "One Blade 360", raw3, cat, nil, store.DefaultPrefs(), false)
	if len(res3.Products) != 1 || len(res3.Products[0].Offers) != 1 {
		t.Fatalf("expected One Blade 360 to match OneBlade 360, got %+v", res3.Products)
	}
}

func TestTimberland6InchNormalizationAndDedupe(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query:     "Timberland 6 inch premium",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: `Timberland 6" Boot Black Nubuck Premium, 39.5`, Source: "Outsole", Price: "1.199,00\u00a0RON", ImageURL: "https://cdn.example.ro/black.jpg"},
			{Title: "Timberland 6 Premium Boot Bărbați", Source: "ZAZA 3 oü", Price: "1.162,36\u00a0RON", ImageURL: "https://cdn.example.ro/wheat.jpg"},
			{Title: `Timberland 6" Boot Black Nubuck Premium`, Source: "MTHOR", Price: "2.021,50\u00a0RON", ImageURL: "https://cdn.example.ro/mthor1.jpg"},
			{Title: `Timberland 6" Boot Black Nubuck Premium`, Source: "MTHOR", Price: "8.519,16\u00a0RON", ImageURL: "https://cdn.example.ro/mthor2.jpg"},
			{Title: `Timberland 6" Boot Black Nubuck Premium`, Source: "MTHOR", Price: "1.925,23\u00a0RON", ImageURL: "https://cdn.example.ro/mthor3.jpg"},
			{Title: `Timberland 6" Premium Waterproof Boot Supreme Black`, Source: "MTHOR", Price: "3.914,64\u00a0RON", ImageURL: "https://cdn.example.ro/supreme.jpg"},
			{Title: "Timberland Stone Street Ghete Femei", Source: "Sneaker Industry", Price: "1.019,00\u00a0RON", ImageURL: "https://cdn.example.ro/stone.jpg"},
		},
	}

	res := BuildSearchResult(context.Background(), "Timberland 6 inch premium", raw, cat, nil, store.DefaultPrefs(), false)
	if res.HiddenCount != 1 {
		t.Fatalf("expected Timberland Stone Street hidden (HiddenCount=1), got %d", res.HiddenCount)
	}
	if len(res.Products) != 2 {
		t.Fatalf("expected 2 model groups (Standard + Supreme), got %d: %+v", len(res.Products), res.Products)
	}
	primary := res.Products[0]
	if !primary.IsPrimary || primary.ImageURL == "" {
		t.Fatalf("expected primary group with ImageURL, got %+v", primary)
	}
	if primary.StoreCount != 3 || len(primary.Offers) != 3 {
		t.Fatalf("expected 3 stores (ZAZA, Outsole, 1 collapsed MTHOR) in primary group, got storeCount=%d offers=%d", primary.StoreCount, len(primary.Offers))
	}
	for _, o := range primary.Offers {
		if o.StoreName == "MTHOR" && o.ItemPrice != 1925.23 {
			t.Fatalf("expected MTHOR collapsed to cheapest 1925.23, got %v", o.ItemPrice)
		}
		if o.ImageURL == "" {
			t.Fatalf("expected ImageURL propagated onto offer %+v", o)
		}
	}
	supreme := res.Products[1]
	if supreme.DisplayName != "Timberland 6 Inch Premium Supreme" || supreme.ImageURL != "https://cdn.example.ro/supreme.jpg" {
		t.Fatalf("unexpected Supreme group: %+v", supreme)
	}
}

func TestHeroImagePrefersHighResAdultOverCheapKidsOrPatent(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query:     "Timberland 6 inch premium",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Timberland copii 6 Inch Premium", Source: "Sneaker Industry", Price: "653,65\u00a0RON", Position: 8, ImageURL: "https://encrypted-tbn1.gstatic.com/kids.jpg"},
			{Title: `Timberland 6" Premium Waterproof Patent Boots`, Source: "OnSize Romania", Price: "850,00\u00a0RON", Position: 12, ImageURL: "https://encrypted-tbn1.gstatic.com/patent.jpg"},
			{Title: "Bărbați Timberland 6 Inch Premium Boot Wheat", Source: "Footshop.ro", Price: "1.179,00\u00a0RON", Position: 2, ImageURL: "https://encrypted-tbn1.gstatic.com/wheat-adult.jpg"},
		},
	}

	res := BuildSearchResult(context.Background(), "Timberland 6 inch premium", raw, cat, nil, store.DefaultPrefs(), false)
	if len(res.Products) != 2 {
		t.Fatalf("expected 2 product groups (Adult + Kids), got %d", len(res.Products))
	}
	if got := res.Products[0].ImageURL; got != "https://encrypted-tbn1.gstatic.com/wheat-adult.jpg" {
		t.Fatalf("expected canonical adult wheat hero image, got %q", got)
	}

	raw2 := &serper.RawRO{
		Query:     "Timberland 6 inch premium",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Timberland 6 Inch Premium Boot Wheat", Source: "Footshop.ro", Price: "1.179,00\u00a0RON", Position: 1, ImageURL: "https://encrypted-tbn1.gstatic.com/thumb.jpg"},
			{Title: "Timberland 6 Inch Premium Boot Wheat", Source: "officeshoes.ro", Price: "1.249,00\u00a0RON", Position: 6, ImageURL: "https://www.officeshoes.ro/product_images/2024fw/big/10061-713.jpg"},
		},
	}
	res2 := BuildSearchResult(context.Background(), "Timberland 6 inch premium", raw2, cat, nil, store.DefaultPrefs(), false)
	if got := res2.Products[0].ImageURL; got != "https://www.officeshoes.ro/product_images/2024fw/big/10061-713.jpg" {
		t.Fatalf("expected high-res merchant image to beat gstatic thumb, got %q", got)
	}
}

func TestCollonOilTypoRecoveryAndPackSplitting(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query:     "CollonOil Carbon pro",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Collonil Carbon Pro Spray impermeabilizare 300 ml", Source: "Notino.ro", Price: "49,00 RON", Delivery: "Livrare 18,00 RON"},
			{Title: "Collonil Carbon Pro 300 ml", Source: "epantofi.ro", Price: "54,00 RON", Delivery: "Livrare gratuită"},
			{Title: "Collonil Carbon Pro Spray 400 ml", Source: "epantofi.ro", Price: "69,00 RON"},
			{Title: "Collonil Carbon Pro 400 ml", Source: "MODIVO.ro", Price: "65,00 RON"},
		},
		Organic: []serper.OrganicItem{
			{Title: "Collonil Carbon Pro Spray 300 ml - Notino.ro", Link: "https://www.notino.ro/collonil/carbon-pro-300ml/p/12345/"},
		},
	}

	res := BuildSearchResult(context.Background(), "CollonOil Carbon pro", raw, cat, nil, store.DefaultPrefs(), false)
	if res.CorrectedQuery != "Collonil Carbon Pro" {
		t.Fatalf("expected CorrectedQuery 'Collonil Carbon Pro', got %q", res.CorrectedQuery)
	}
	if len(res.Products) != 2 {
		t.Fatalf("expected 2 pack groups (300 ml vs 400 ml), got %d: %+v", len(res.Products), res.Products)
	}
	for _, g := range res.Products {
		if g.Vertical != "consumable_pack" {
			t.Fatalf("expected consumable_pack vertical, got %q", g.Vertical)
		}
		if !g.HasUnitPrices || len(g.Packs) != 1 {
			t.Fatalf("expected HasUnitPrices=true and 1 pack label on group %+v", g)
		}
		for _, o := range g.Offers {
			if o.PackLabel == "" || o.UnitPriceVal <= 0 {
				t.Fatalf("expected PackLabel and UnitPriceVal populated, got %+v", o)
			}
		}
	}
	// Verify organic matching re-ran on CorrectedQuery and upgraded Notino 300ml link.
	var foundNotinoPDP bool
	for _, g := range res.Products {
		for _, o := range g.Offers {
			if o.StoreID == "notino" && o.LinkType == "store" && strings.Contains(o.URL, "notino.ro") {
				foundNotinoPDP = true
			}
			if o.StoreID == "epantofi" && o.PackLabel == "300 ml" && !o.ShippingKnown {
				t.Fatalf("expected live free delivery parsed for epantofi 300 ml, got %+v", o)
			}
		}
	}
	if !foundNotinoPDP {
		t.Fatalf("expected Notino 300 ml upgraded via CorrectedQuery organic match")
	}
}

func TestRX9070XTWaterblockQuarantineNoGBUnitPriceAnd1To1Upgrade(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	raw := &serper.RawRO{
		Query:     "rx 9070 xt",
		FetchedAt: time.Now(),
		Shopping: []serper.ShoppingItem{
			{Title: "Placa video Sapphire Pulse AMD Radeon RX 9070 XT 16GB", Source: "PC Garage", Price: "3.599,00 RON", Link: "https://www.google.com/search?ibp=oshop&q=sap"},
			{Title: "Placa video Gigabyte Radeon RX 9070 XT GAMING OC 16GB", Source: "PC Garage", Price: "3.599,00 RON", Link: "https://www.google.com/search?ibp=oshop&q=gig"},
			{Title: "Placa video PowerColor Hellhound RX 9070 XT 16GB", Source: "Vexio", Price: "3.649,00 RON"},
			{Title: "Placa video ASUS TUF Gaming RX 9070 XT 16GB", Source: "evoMAG", Price: "3.799,00 RON"},
			{Title: "Placa video XFX Quicksilver RX 9070 XT 16GB", Source: "ITGalaxy.ro", Price: "3.699,00 RON"},
			{Title: "Alphacool Eisblock Aurora Acryl RX 9070 XT Waterblock", Source: "Shop4PC", Price: "799,00 RON"},
			{Title: "Mystery RX 9070 XT Bulk Promo", Source: "ForIT", Price: "950,00 RON"},
			{Title: "Scalper RX 9070 XT Edition", Source: "Altex", Price: "9.500,00 RON"},
		},
		Organic: []serper.OrganicItem{
			{Title: "Placi video RX 9070 XT - Filtre", Link: "https://www.pcgarage.ro/placi-video/filtre/chipset-radeon-rx-9070-xt/"},
			{Title: "Placa video Sapphire Pulse AMD Radeon RX 9070 XT 16GB - PC Garage", Link: "https://www.pcgarage.ro/placi-video/sapphire/pulse-radeon-rx-9070-xt-16gb-p12345/"},
		},
	}

	res := BuildSearchResult(context.Background(), "rx 9070 xt", raw, cat, nil, store.DefaultPrefs(), false)
	if res.HiddenCount != 1 {
		t.Fatalf("expected 1 accessory (waterblock) hidden, got %d", res.HiddenCount)
	}
	if len(res.Products) != 1 {
		t.Fatalf("expected 1 GPU group, got %d", len(res.Products))
	}
	g := res.Products[0]
	if g.Vertical != "hardware_tech" {
		t.Fatalf("expected hardware_tech vertical, got %q", g.Vertical)
	}
	if g.HasUnitPrices {
		t.Fatalf("expected NO unit prices on 16GB GPU, got HasUnitPrices=true")
	}
	if len(g.Outliers) != 2 {
		t.Fatalf("expected 2 price-cliff outliers (950 RON & 9500 RON), got %d: %+v", len(g.Outliers), g.Outliers)
	}
	if len(g.Offers) != 5 {
		t.Fatalf("expected 5 clean in-range offers (both PC Garage Sapphire & Gigabyte preserved!), got %d: %+v", len(g.Offers), g.Offers)
	}

	var sapOffer, gigOffer *cost.Offer
	for i := range g.Offers {
		o := &g.Offers[i]
		if o.UnitPriceLabel != "" || o.UnitPriceVal != 0 {
			t.Fatalf("unexpected GB unit price on GPU offer: %+v", o)
		}
		if strings.Contains(o.Title, "Sapphire Pulse") {
			sapOffer = o
		}
		if strings.Contains(o.Title, "Gigabyte") {
			gigOffer = o
		}
	}
	if sapOffer == nil || gigOffer == nil {
		t.Fatalf("expected both Sapphire Pulse and Gigabyte Gaming OC offers kept, got %+v", g.Offers)
	}
	if sapOffer.LinkType != "store" || !strings.Contains(sapOffer.URL, "sapphire") {
		t.Fatalf("expected Sapphire Pulse upgraded 1-to-1 to Sapphire PDP, got %s (%s)", sapOffer.LinkType, sapOffer.URL)
	}
	if gigOffer.LinkType == "store" && strings.Contains(gigOffer.URL, "sapphire") {
		t.Fatalf("catalog hijack: Sapphire PDP overwrote Gigabyte offer (%s)", gigOffer.URL)
	}
	if sapOffer.Subtitle != "Sapphire Pulse 16GB" {
		t.Fatalf("expected clean Subtitle 'Sapphire Pulse 16GB', got %q", sapOffer.Subtitle)
	}
}

func TestTripleWhiteProMaxSingularizationAndCollabSafety(t *testing.T) {
	cat, err := cost.LoadCatalog()
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}

	// 1. "triple white" must NOT poison "black" queries.
	rawColor := &serper.RawRO{
		Query: "Nike Air Max Plus Black",
		Shopping: []serper.ShoppingItem{
			{Title: "Nike Air Max Plus Triple White 42", Source: "Sizeer.ro", Price: "899,00 RON"},
			{Title: "Nike Air Max Plus Triple Black 42", Source: "Sizeer.ro", Price: "899,00 RON"},
		},
	}
	resColor := BuildSearchResult(context.Background(), "Nike Air Max Plus Black", rawColor, cat, nil, store.DefaultPrefs(), false)
	if resColor.HiddenCount != 1 || len(resColor.Products) != 1 || len(resColor.Products[0].Offers) != 1 {
		t.Fatalf("expected Triple White rejected for Black query, got %+v hidden=%d", resColor.Products, resColor.HiddenCount)
	}

	// 2. "iPhone 15 Pro Max" must NOT become "Max Pro Pro Max", and RO reflexive "se aplica" must NOT become "SE".
	sig := classifyModel("Telefon Apple iPhone 15 Pro Max 256GB se aplica garantie", "iPhone 15", packInfo{}, false)
	if sig.displayName != "iPhone 15 Pro Max" {
		t.Fatalf("expected 'iPhone 15 Pro Max', got %q", sig.displayName)
	}
	sig2 := classifyModel("Telefon Apple iPhone 15 Pro Max 256GB", "iPhone 15 Pro Max", packInfo{}, false)
	if !sig2.isPrimary || sig2.displayName != "iPhone 15 Pro Max" {
		t.Fatalf("expected primary 'iPhone 15 Pro Max', got %+v", sig2)
	}

	// 3. "18 V" must NOT trigger Roman numeral V.
	sigV := classifyModel("Masina de gaurit Bosch 18 V Li-Ion", "Bosch GSR", packInfo{}, false)
	if strings.Contains(sigV.displayName, " V") || !sigV.isPrimary {
		t.Fatalf("expected 18 V not to trigger Roman V split, got %+v", sigV)
	}

	// 4. "-es" singularization checks.
	if got := singularizeToken("blades"); got != "blade" {
		t.Fatalf("singularizeToken(blades) = %q, want blade", got)
	}
	if got := singularizeToken("headphones"); got != "headphone" {
		t.Fatalf("singularizeToken(headphones) = %q, want headphone", got)
	}
	if got := singularizeToken("series"); got != "series" {
		t.Fatalf("singularizeToken(series) = %q, want series", got)
	}
	if got := singularizeToken("watches"); got != "watch" {
		t.Fatalf("singularizeToken(watches) = %q, want watch", got)
	}

	// 5. "2 x 16GB" must NOT trigger collab split.
	sigRAM := classifyModel("Kit Memorie Kingston FURY Beast 32GB (2 x 16GB) DDR5", "Kingston FURY Beast 32GB", packInfo{}, false)
	if !sigRAM.isPrimary || strings.Contains(sigRAM.id, "collab:") {
		t.Fatalf("expected '2 x 16GB' not to split as collab, got %+v", sigRAM)
	}

	// 6. "Supreme" collab IDs normalize cleanly across "x Supreme" and "Supreme".
	sA := classifyModel("Timberland x Supreme 6 Inch Premium Boot", "Timberland 6 inch premium", packInfo{}, true)
	sB := classifyModel("Timberland 6 Inch Premium Boot Supreme", "Timberland 6 inch premium", packInfo{}, true)
	if sA.id != sB.id || sA.id != "sub:supreme" {
		t.Fatalf("expected unified supreme ID 'sub:supreme', got %q vs %q", sA.id, sB.id)
	}
}

func TestPDPURLRulesCodesAndHeroValidation(t *testing.T) {
	cat, _ := cost.LoadCatalog()
	if isLikelyPDPURL("https://www.pcgarage.ro/procesoare/intel/i5-14600k/filtre/") {
		t.Fatalf("expected /filtre/ rejected")
	}
	if isLikelyPDPURL("https://www.evomag.ro/procesoare/i7-14700k") {
		t.Fatalf("expected /i7- not to false-match pdpInlineIDRe")
	}
	if isLikelyPDPURL("https://www.fashiondays.ro/g/femei/air-max-pro") {
		t.Fatalf("expected -pro listing not to false-match -p PDP pattern")
	}
	if !isLikelyPDPURL("https://altex.ro/placa-video/cpd/PVS1234/") {
		t.Fatalf("expected /cpd/ recognized as PDP")
	}
	if !isLikelyPDPURL("https://www.trendyol.com/ro/nike/shoe-p-12345678") {
		t.Fatalf("expected -p-12345678 recognized as PDP")
	}
	if !isLikelyPDPURL("https://gomez.ro/ro/product/timberland-6-inch") {
		t.Fatalf("expected /product/ recognized as PDP")
	}
	if got := euShipsToROHint("Dr.Max", "https://www.google.com/search?q=Dr.Max+gymbeam+veinz", "EUR", 20.95); got != "Verify RO shipping" {
		t.Fatalf("expected Dr.Max with google fallback URL containing gymbeam to return 'Verify RO shipping', got %q", got)
	}

	// Verify GPU spec boilerplate does not let ASRock Steel Legend PDP hijack XFX Mercury Gaming OC on evoMAG,
	// and audience mismatch / 1-to-1 SKU limit prevents 1 PDP from upgrading both Kids & Women.
	rawGuard := &serper.RawRO{
		Query: "9070 xt",
		Shopping: []serper.ShoppingItem{
			{Title: "Placa video XFX Radeon RX 9070 XT Mercury Gaming OC 16GB GDDR6 256-bit", Source: "evoMAG", Price: "6.355,99 RON", Link: "https://www.google.com/search?ibp=oshop&q=xfx"},
		},
		Organic: []serper.OrganicItem{
			{Title: "Placa video ASRock Radeon RX 9070 XT Steel Legend 16GB GDDR6 256-bit - evoMAG", Link: "https://www.evomag.ro/componente-pc-placi-video/asrock-radeon-rx-9070-xt-steel-legend-16gb-gddr6-256-bit-4207788.html"},
		},
	}
	resGuard := BuildSearchResult(context.Background(), "9070 xt", rawGuard, cat, nil, store.DefaultPrefs(), false)
	if len(resGuard.Products) == 1 && len(resGuard.Products[0].Offers) == 1 {
		if strings.Contains(resGuard.Products[0].Offers[0].URL, "steel-legend") {
			t.Fatalf("ASRock Steel Legend PDP hijacked XFX Mercury Gaming OC offer: %s", resGuard.Products[0].Offers[0].URL)
		}
	}

	rawAudGuard := &serper.RawRO{
		Query: "Timberland 6 inch premium",
		Shopping: []serper.ShoppingItem{
			{Title: "Ghete copii Timberland 6 Inch Premium", Source: "Sneaker Industry", Price: "653,65 RON", Link: "https://www.google.com/search?ibp=oshop&q=kids"},
			{Title: "Ghete femei Timberland 6 Inch Premium", Source: "Sneaker Industry", Price: "975,20 RON", Link: "https://www.google.com/search?ibp=oshop&q=women"},
		},
		Organic: []serper.OrganicItem{
			{Title: "Ghete femei Timberland 6 Inch Premium", Link: "https://sneakerindustry.ro/products/premium-6-inch-boot-4"},
		},
	}
	resAud := BuildSearchResult(context.Background(), "Timberland 6 inch premium", rawAudGuard, cat, nil, store.DefaultPrefs(), false)
	var storeLinks int
	for _, g := range resAud.Products {
		for _, o := range g.Offers {
			if o.LinkType == "store" {
				storeLinks++
				if o.Audience == "kids" {
					t.Fatalf("adult Women PDP hijacked Kids offer: %+v", o)
				}
			}
		}
	}
	if storeLinks > 1 {
		t.Fatalf("expected 1-to-1 PDP upgrade (only Women, never both), got %d store links", storeLinks)
	}

	// Verify parseDeliveryFee rejects false-free phrases ("Retur gratuit", "Ridicare gratuita", "Genius", threshold).
	for _, badDeliv := range []string{
		"Retur gratuit",
		"Ridicare gratuită din magazin",
		"Livrare gratuită de la 200 RON",
		"Livrare gratuită cu Genius",
		"Livrare gratuită la easybox",
	} {
		if _, ok := parseDeliveryFee(badDeliv); ok {
			t.Fatalf("expected parseDeliveryFee(%q) rejected", badDeliv)
		}
	}
	if fee, ok := parseDeliveryFee("Livrare 15 RON · Retur gratuit"); !ok || fee == nil || *fee != 15 {
		t.Fatalf("expected 15 RON parsed from 'Livrare 15 RON · Retur gratuit', got %v, %v", fee, ok)
	}

	// Verify decimal comma in buildOfferSubtitle ("40,5") does not leave stray "5".
	sub := buildOfferSubtitle(cost.Offer{
		Title:     "Nike Air Max Plus Black 40,5",
		StoreName: "OnSize Romania",
		Sizes:     []string{"40.5"},
	}, "Nike Air Max Plus")
	if strings.Contains(sub, "5") {
		t.Fatalf("expected decimal comma 40,5 stripped cleanly as size, got subtitle %q", sub)
	}

	// Verify all-caps 5G phone does not get "5 g" unit price.
	rawPhone := &serper.RawRO{
		Query: "MOTOROLA EDGE 50",
		Shopping: []serper.ShoppingItem{
			{Title: "TELEFON MOTOROLA EDGE 50 5G 512GB", Source: "Altex", Price: "1.999,00 RON"},
		},
	}
	resPhone := BuildSearchResult(context.Background(), "MOTOROLA EDGE 50", rawPhone, cat, nil, store.DefaultPrefs(), false)
	if len(resPhone.Products) != 1 || resPhone.Products[0].Vertical != "hardware_tech" || resPhone.Products[0].HasUnitPrices {
		t.Fatalf("expected all-caps 5G phone in hardware_tech with no unit price, got %+v", resPhone.Products)
	}

	// Verify recoverTypoQuery preserves audience ("femei") and rejects low-exact-ratio fuzzy matches.
	rec := recoverTypoQuery("CollonOil Carbon femei", []serper.ShoppingItem{
		{Title: "Collonil Carbon Pro Spray Femei", Price: "49,00 RON"},
		{Title: "Collonil Carbon Spray Femei", Price: "52,00 RON"},
	})
	if !strings.Contains(strings.ToLower(rec), "femei") || !strings.Contains(strings.ToLower(rec), "collonil") {
		t.Fatalf("expected recoverTypoQuery to preserve audience 'femei' and fix 'collonil', got %q", rec)
	}
	if badRec := recoverTypoQuery("AbcdXyz EfghIjk LmnoPqr", []serper.ShoppingItem{
		{Title: "AbcdXyz EfghIj LmnoPq", Price: "50 RON"},
		{Title: "AbcdXyz EfghIj LmnoPq", Price: "55 RON"},
	}); badRec != "" {
		t.Fatalf("expected low exact ratio (1/3 < 0.50) rejected, got %q", badRec)
	}

	// Verify PathEscape before '?' and QueryEscape after '?'
	pcg := cat.ResolveRO("PC Garage", "")
	uPath, lt := resolveLink("https://www.google.com/search?ibp=oshop&q=1", "PC Garage", "Sapphire, RX/9070 XT", pcg)
	if lt != "search" || strings.Contains(uPath, ",") || strings.Contains(uPath, "+") {
		t.Fatalf("expected PathEscape (%%20) before ? in pcgarage search template, got %s", uPath)
	}
	altex := cat.ResolveRO("Altex", "")
	uQ, _ := resolveLink("", "Altex", "iPhone 15 Pro", altex)
	if !strings.Contains(uQ, "?q=iphone+15+pro") {
		t.Fatalf("expected QueryEscape (+) after ? in altex search template, got %s", uQ)
	}

	// Verify qCodes rejects conflicting style code
	if !codesConflict(extractProductCodes("Timberland TB010061713"), "Timberland 6 Inch Boot TB0A275B") {
		t.Fatalf("expected conflicting style code rejected")
	}
	if codesConflict(extractProductCodes("Timberland TB010061713"), "Timberland 6 Inch Boot") {
		t.Fatalf("expected candidate without style code not rejected")
	}

	// Verify Hero image validation via httptest + placeholder rejection
	img := image.NewRGBA(image.Rect(0, 0, 420, 420))
	var seed uint32 = 0x12345678
	for y := 0; y < 420; y++ {
		for x := 0; x < 420; x++ {
			seed = seed*1664525 + 1013904223
			img.Set(x, y, color.RGBA{R: uint8(seed >> 24), G: uint8(seed >> 16), B: uint8(seed >> 8), A: 255})
		}
	}
	var pngBuf bytes.Buffer
	if err := png.Encode(&pngBuf, img); err != nil {
		t.Fatalf("png.Encode: %v", err)
	}
	pngBytes := pngBuf.Bytes()

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/good.png" {
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(pngBytes)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()

	fetcher := enrich.NewFetcher()
	fetcher.AllowPrivateForTest = true
	rawHero := &serper.RawRO{
		Query: "Test Shoe",
		Shopping: []serper.ShoppingItem{
			{Title: "Test Shoe", Source: "epantofi.ro", Price: "400 RON", Position: 1, ImageURL: "https://shop.ro/images/produs-nou.jpg"},
			{Title: "Test Shoe", Source: "Sizeer.ro", Price: "410 RON", Position: 2, ImageURL: "https://encrypted-tbn1.gstatic.com/thumb.jpg"},
			{Title: "Test Shoe", Source: "Answear.ro", Price: "420 RON", Position: 5, ImageURL: srv.URL + "/good.png"},
		},
	}
	resHero := BuildSearchResult(context.Background(), "Test Shoe", rawHero, cat, fetcher, store.DefaultPrefs(), false)
	if len(resHero.Products) != 1 || resHero.Products[0].ImageURL != srv.URL+"/good.png" {
		t.Fatalf("expected validated 420x420 merchant image to win and placeholder rejected, got %q", resHero.Products[0].ImageURL)
	}
}
