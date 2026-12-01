package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"frugal-radar/internal/cost"
	"frugal-radar/internal/enrich"
	"frugal-radar/internal/matcher"
	"frugal-radar/internal/serper"
	"frugal-radar/internal/store"
)

func main() {
	euFlag := flag.Bool("eu", false, "also query EU markets (HU/DE/SK/PL)")
	sizeFlag := flag.String("size", "", "filter by size (e.g. 42, 45.5)")
	genderFlag := flag.String("gender", "", "filter by gender (men|women|kids)")
	refreshFlag := flag.Bool("refresh", false, "bypass 30m cache")
	flag.Parse()

	query := strings.TrimSpace(strings.Join(flag.Args(), " "))
	if len(query) < 2 {
		fmt.Fprintln(os.Stderr, "usage: frugal-cli [--eu] [--size 45.5] [--gender men] [--refresh] <query>")
		os.Exit(2)
	}

	mgr, err := store.NewManager("")
	if err != nil {
		fmt.Fprintf(os.Stderr, "store init: %v\n", err)
		os.Exit(1)
	}
	cat, err := cost.LoadCatalog()
	if err != nil {
		fmt.Fprintf(os.Stderr, "catalog load: %v\n", err)
		os.Exit(1)
	}

	loaded := mgr.LoadPrefs()
	prefs := store.DefaultPrefs()
	prefs.SerperKey = loaded.SerperKey
	prefs = prefs.Normalize()

	key := loaded.EffectiveSerperKey()
	if key == "" {
		fmt.Fprintln(os.Stderr, "SERPER_API_KEY not set (and none saved in prefs.json)")
		os.Exit(1)
	}

	ctx := context.Background()
	client := serper.NewClient()
	enricher := enrich.NewFetcher()

	var raw serper.RawRO
	cacheHit := false
	if !*refreshFlag {
		if _, ok := mgr.GetCached("ro_v3", query, store.DefaultCacheTTL, &raw); ok {
			cacheHit = true
		}
	}
	if !cacheHit {
		fetched, err := client.SearchRO(ctx, key, query)
		if err != nil {
			fmt.Fprintf(os.Stderr, "search failed: %v\n", err)
			os.Exit(1)
		}
		raw = *fetched
		if !raw.ShoppingErr {
			mgr.SetCached("ro_v3", query, raw)
		}
	}

	res := matcher.BuildSearchResult(ctx, query, &raw, cat, enricher, prefs, cacheHit)

	if len(res.Products) > 0 {
		target := &res.Products[0]
		for i := range res.Products {
			if res.Products[i].IsPrimary {
				target = &res.Products[i]
				break
			}
		}
		if target.MinPrice > 0 && len(target.Offers) > 0 {
			histKey := query
			if res.CorrectedQuery != "" {
				histKey = res.CorrectedQuery
			}
			if len(res.Products) > 1 && !target.IsPrimary && target.DisplayName != "" {
				histKey = target.DisplayName
			}
			inStock := target.Offers[0].InStock == nil || *target.Offers[0].InStock
			if cacheHit || !inStock {
				res.PriceMemory = mgr.GetHistory(histKey)
			} else {
				res.PriceMemory = mgr.RecordAndGetHistory(histKey, target.MinPrice, target.Offers[0].StoreName)
			}
		}
	}

	fmt.Printf("Query: %s | CacheHit: %v | HiddenNoise: %d | ProductGroups: %d\n",
		res.Query, res.CacheHit, res.HiddenCount, len(res.Products))
	if res.CorrectedQuery != "" {
		fmt.Printf("CorrectedQuery: %s\n", res.CorrectedQuery)
	}
	if res.PriceMemory != nil && res.PriceMemory.SeenCount >= 1 {
		fmt.Printf("PriceMemory: prev %.2f RON | lowest %.2f RON (%s, seen %dx)\n",
			res.PriceMemory.PrevRON, res.PriceMemory.LowestRON, res.PriceMemory.BestStore, res.PriceMemory.SeenCount)
	}
	fmt.Println(strings.Repeat("-", 78))

	for i, g := range res.Products {
		fmt.Printf("\n[%d] %s (%d stores, from %.2f RON", i+1, g.DisplayName, g.StoreCount, g.MinPrice)
		if len(g.Outliers) > 0 {
			fmt.Printf(", outliers: %d", len(g.Outliers))
		}
		fmt.Println(")")
		if g.ImageURL != "" {
			fmt.Printf("    HeroImage: %s\n", g.ImageURL)
		}
		if len(g.Audiences) > 0 {
			fmt.Printf("    Audiences: %s\n", strings.Join(g.Audiences, ", "))
		}
		if len(g.Sizes) > 0 {
			fmt.Printf("    Sizes:     %s\n", strings.Join(g.Sizes, ", "))
		}
		for _, o := range g.Offers {
			if *genderFlag != "" && o.Audience != "" && !strings.EqualFold(o.Audience, *genderFlag) {
				continue
			}
			if *sizeFlag != "" && len(o.Sizes) > 0 {
				found := false
				for _, s := range o.Sizes {
					if strings.EqualFold(s, *sizeFlag) {
						found = true
						break
					}
				}
				if !found {
					continue
				}
			}
			meta := []string{}
			if o.InStock != nil && !*o.InStock {
				meta = append(meta, "[OOS]")
			}
			if o.Subtitle != "" {
				meta = append(meta, o.Subtitle)
			}
			if o.UnitPriceLabel != "" {
				meta = append(meta, o.UnitPriceLabel)
			}
			if o.Audience != "" {
				meta = append(meta, o.Audience)
			}
			if len(o.Sizes) > 0 {
				if len(o.Sizes) > 3 {
					meta = append(meta, fmt.Sprintf("%d sizes", len(o.Sizes)))
				} else {
					meta = append(meta, "EU "+strings.Join(o.Sizes, ","))
				}
			}
			if o.LinkType != "store" {
				meta = append(meta, o.LinkType)
			}
			metaStr := ""
			if len(meta) > 0 {
				metaStr = " · " + strings.Join(meta, " · ")
			}
			fmt.Printf("    %-44s %8.2f  (%s)  [%s]\n",
				o.StoreName+metaStr, o.Total, o.Breakdown, o.URL)
		}
	}

	if len(res.UnpricedPDPs) > 0 {
		fmt.Println("\nAlso listed (price on site):")
		for _, u := range res.UnpricedPDPs {
			fmt.Printf("  - %-22s %s -> %s\n", u.StoreName, u.Title, u.URL)
		}
	}

	if *euFlag {
		var rawEU serper.RawEU
		euHit := false
		if !*refreshFlag {
			if _, ok := mgr.GetCached("eu_v3", query, store.DefaultCacheTTL, &rawEU); ok {
				euHit = true
			}
		}
		if !euHit {
			fetchedEU, err := client.SearchEU(ctx, key, query, serper.DefaultEUMarkets)
			if err != nil {
				fmt.Fprintf(os.Stderr, "\nEU check failed: %v\n", err)
			} else {
				rawEU = *fetchedEU
				mgr.SetCached("eu_v3", query, rawEU)
			}
		}
		if len(rawEU.Markets) > 0 {
			fx := mgr.GetFXRates(ctx)
			euRes := matcher.BuildEUResult(query, &rawEU, fx, euHit)
			fmt.Printf("\nEU Reference (%s, hidden: %d):\n", euRes.FXNote, euRes.HiddenCount)
			for _, o := range euRes.Offers {
				fmt.Printf("  [%s] %-22s ~%6.2f RON (%s) · %s · %s\n",
					o.Market, o.StoreName, o.ApproxRON, o.LocalPriceFormatted, o.Title, o.ShipsToROHint)
			}
		}
	}
}
