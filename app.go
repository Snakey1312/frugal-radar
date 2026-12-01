package main

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"frugal-radar/internal/cost"
	"frugal-radar/internal/enrich"
	"frugal-radar/internal/matcher"
	"frugal-radar/internal/serper"
	"frugal-radar/internal/store"
)

// App exposes FrugalRadar operations to the Wails v2 frontend.
type App struct {
	ctx      context.Context
	storeMgr *store.Manager
	serper   *serper.Client
	enricher *enrich.Fetcher
	catalog  *cost.Catalog
}

// NewApp constructs the application service graph.
func NewApp() (*App, error) {
	mgr, err := store.NewManager("")
	if err != nil {
		return nil, err
	}
	cat, err := cost.LoadCatalog()
	if err != nil {
		return nil, err
	}
	return &App{
		storeMgr: mgr,
		serper:   serper.NewClient(),
		enricher: enrich.NewFetcher(),
		catalog:  cat,
	}, nil
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) baseCtx() context.Context {
	if a.ctx != nil {
		return a.ctx
	}
	return context.Background()
}

// HasSerperKey reports whether a local or env Serper API key is configured.
func (a *App) HasSerperKey() bool {
	return a.storeMgr.LoadPrefs().EffectiveSerperKey() != ""
}

// GetPrefs returns persisted user preferences (masking nothing locally since it stays on device).
func (a *App) GetPrefs() store.Prefs {
	return a.storeMgr.LoadPrefs()
}

// SavePrefs validates and persists user preferences with courier + card defaults.
func (a *App) SavePrefs(p store.Prefs) (store.Prefs, error) {
	p.Delivery = "courier"
	p.Payment = "card"
	return a.storeMgr.SavePrefs(p)
}

// Suggest returns up to 6 Romanian autocomplete suggestions using 0 Serper credits.
func (a *App) Suggest(prefix string) []string {
	return a.serper.Suggest(a.baseCtx(), prefix)
}

// Search executes RO discovery (30-min disk/memory cache) + deterministic matching + landed cost.
func (a *App) Search(query string, forceRefresh bool) (*cost.SearchResult, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil, errors.New("Enter at least 2 characters")
	}

	prefs := a.storeMgr.LoadPrefs()
	prefs.Delivery = "courier"
	prefs.Payment = "card"
	prefs = prefs.Normalize()

	var raw serper.RawRO
	cacheHit := false

	if !forceRefresh {
		if _, ok := a.storeMgr.GetCached("ro_v3", q, store.DefaultCacheTTL, &raw); ok {
			cacheHit = true
		}
	}

	if !cacheHit {
		key := prefs.EffectiveSerperKey()
		fetched, err := a.serper.SearchRO(a.baseCtx(), key, q)
		if err != nil {
			return nil, err
		}
		raw = *fetched
		if !raw.ShoppingErr {
			a.storeMgr.SetCached("ro_v3", q, raw)
		}
	}

	res := matcher.BuildSearchResult(a.baseCtx(), q, &raw, a.catalog, a.enricher, prefs, cacheHit)

	if len(res.Products) > 0 {
		target := &res.Products[0]
		for i := range res.Products {
			if res.Products[i].IsPrimary {
				target = &res.Products[i]
				break
			}
		}
		if target.MinPrice > 0 && len(target.Offers) > 0 {
			histKey := q
			if res.CorrectedQuery != "" {
				histKey = res.CorrectedQuery
			}
			if len(res.Products) > 1 && !target.IsPrimary && target.DisplayName != "" {
				histKey = target.DisplayName
			}
			inStock := target.Offers[0].InStock == nil || *target.Offers[0].InStock
			if cacheHit || !inStock {
				res.PriceMemory = a.storeMgr.GetHistory(histKey)
			} else {
				res.PriceMemory = a.storeMgr.RecordAndGetHistory(histKey, target.MinPrice, target.Offers[0].StoreName)
			}
		}
	}

	return res, nil
}

// CheckEU runs on-demand EU Serper shopping lookup across HU/DE/SK/PL and converts to approx RON.
func (a *App) CheckEU(query string, forceRefresh bool) (*cost.EUResult, error) {
	q := strings.TrimSpace(query)
	if len(q) < 2 {
		return nil, errors.New("Enter at least 2 characters")
	}

	prefs := a.storeMgr.LoadPrefs()
	var raw serper.RawEU
	cacheHit := false

	if !forceRefresh {
		if _, ok := a.storeMgr.GetCached("eu_v3", q, store.DefaultCacheTTL, &raw); ok {
			cacheHit = true
		}
	}

	if !cacheHit {
		key := prefs.EffectiveSerperKey()
		fetched, err := a.serper.SearchEU(a.baseCtx(), key, q, serper.DefaultEUMarkets)
		if err != nil {
			return nil, err
		}
		raw = *fetched
		a.storeMgr.SetCached("eu_v3", q, raw)
	}

	fx := a.storeMgr.GetFXRates(a.baseCtx())
	return matcher.BuildEUResult(q, &raw, fx, cacheHit), nil
}

// OpenURL validates http/https and opens the link in the user's default system browser.
func (a *App) OpenURL(rawURL string) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("link invalid")
	}
	if a.ctx != nil {
		runtime.BrowserOpenURL(a.ctx, u.String())
	}
	return nil
}
