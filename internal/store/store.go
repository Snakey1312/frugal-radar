package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultCacheTTL = 30 * time.Minute
	FXRefreshTTL    = 24 * time.Hour
	ecbDailyXMLURL  = "https://www.ecb.europa.eu/stats/eurofxref/eurofxref-daily.xml"
)

var (
	diacriticReplacer = strings.NewReplacer(
		"ă", "a", "â", "a", "î", "i", "ș", "s", "ş", "s", "ț", "t", "ţ", "t",
	)
	inchMarkPattern = regexp.MustCompile(`(\d)[\x{201d}\x{2033}"]`)
)

// Prefs holds user preferences persisted locally in prefs.json.
type Prefs struct {
	SerperKey           string  `json:"serperKey"`
	Delivery            string  `json:"delivery"` // courier (innate default)
	Payment             string  `json:"payment"`  // card (innate default)
	EmagGenius          string  `json:"emagGenius,omitempty"`
	FarmaciaTeiElite    bool    `json:"farmaciaTeiElite,omitempty"`
	SephoraGold         bool    `json:"sephoraGold,omitempty"`
	UnknownShipEstimate float64 `json:"unknownShipEstimate,omitempty"`
}

// DefaultPrefs returns the safe out-of-the-box buyer preferences.
func DefaultPrefs() Prefs {
	return Prefs{
		Delivery:   "courier",
		Payment:    "card",
		EmagGenius: "none",
	}
}

// Normalize clamps and sanitizes preference values.
func (p Prefs) Normalize() Prefs {
	p.SerperKey = strings.TrimSpace(p.SerperKey)
	switch p.Delivery {
	case "easybox", "courier", "clickAndCollect":
	default:
		p.Delivery = "courier"
	}
	switch p.Payment {
	case "card", "ramburs":
	default:
		p.Payment = "card"
	}
	switch p.EmagGenius {
	case "none", "light", "premium":
	default:
		p.EmagGenius = "none"
	}
	if p.UnknownShipEstimate < 0 {
		p.UnknownShipEstimate = 0
	}
	return p
}

// EffectiveSerperKey returns the saved key, falling back to SERPER_API_KEY in the environment.
func (p Prefs) EffectiveSerperKey() string {
	if k := strings.TrimSpace(p.SerperKey); k != "" {
		return k
	}
	return strings.TrimSpace(os.Getenv("SERPER_API_KEY"))
}

// FXRates stores RON-per-1-unit exchange rates.
type FXRates struct {
	UpdatedAt time.Time          `json:"updatedAt"`
	Source    string             `json:"source"`
	ToRON     map[string]float64 `json:"toRon"`
}

// PriceMemory tracks the previous and all-time lowest RON price seen for a product key.
type PriceMemory struct {
	PrevRON   float64   `json:"prevRon"`
	PrevAt    time.Time `json:"prevAt"`
	LowestRON float64   `json:"lowestRon"`
	LowestAt  time.Time `json:"lowestAt"`
	BestStore string    `json:"bestStore,omitempty"`
	SeenCount int       `json:"seenCount"`
}

// DefaultFXRates provides offline fallback rates against RON.
func DefaultFXRates() FXRates {
	return FXRates{
		UpdatedAt: time.Now().UTC(),
		Source:    "builtin_fallback",
		ToRON: map[string]float64{
			"RON": 1.0,
			"EUR": 4.98,
			"HUF": 0.0124,
			"PLN": 1.16,
			"CZK": 0.198,
			"BGN": 2.55,
			"USD": 4.70,
			"GBP": 5.95,
		},
	}
}

// ConvertToRON converts an amount from currency to RON. Returns (converted, ok).
func (f FXRates) ConvertToRON(amount float64, currency string) (float64, bool) {
	if amount <= 0 {
		return 0, false
	}
	cur := strings.ToUpper(strings.TrimSpace(currency))
	if cur == "" || cur == "RON" || cur == "LEI" {
		return amount, true
	}
	rate, ok := f.ToRON[cur]
	if !ok || rate <= 0 {
		return 0, false
	}
	return amount * rate, true
}

type cacheEnvelope struct {
	CachedAt time.Time       `json:"cachedAt"`
	Payload  json.RawMessage `json:"payload"`
}

// Manager manages prefs.json, fx.json, history.json, and the 30-min memory+disk JSON cache.
type Manager struct {
	dir    string
	mu     sync.RWMutex
	mem    map[string]cacheEnvelope
	fxMu   sync.Mutex
	fxURL  string
	client *http.Client
}

// NewManager initializes a Manager in configDir (or os.UserConfigDir()/FrugalRadar when empty).
func NewManager(configDir string) (*Manager, error) {
	if strings.TrimSpace(configDir) == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			base = os.TempDir()
		}
		configDir = filepath.Join(base, "FrugalRadar")
	}
	cacheDir := filepath.Join(configDir, "cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, err
	}
	pruneExpiredCache(cacheDir, DefaultCacheTTL)
	return &Manager{
		dir:    configDir,
		mem:    make(map[string]cacheEnvelope),
		fxURL:  ecbDailyXMLURL,
		client: &http.Client{Timeout: 3 * time.Second},
	}, nil
}

func pruneExpiredCache(cacheDir string, maxAge time.Duration) {
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	now := time.Now().UTC()
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(cacheDir, entry.Name())
		expired := false
		if raw, err := os.ReadFile(path); err == nil {
			var env cacheEnvelope
			if json.Unmarshal(raw, &env) == nil && !env.CachedAt.IsZero() && now.Sub(env.CachedAt) >= maxAge {
				expired = true
			}
		}
		if !expired {
			if info, err := entry.Info(); err == nil && now.Sub(info.ModTime()) >= maxAge {
				expired = true
			}
		}
		if expired {
			_ = os.Remove(path)
		}
	}
}

// LoadPrefs reads prefs.json or returns DefaultPrefs if absent/corrupt.
func (m *Manager) LoadPrefs() Prefs {
	m.mu.RLock()
	defer m.mu.RUnlock()
	raw, err := os.ReadFile(filepath.Join(m.dir, "prefs.json"))
	if err != nil {
		return DefaultPrefs()
	}
	var p Prefs
	if err := json.Unmarshal(raw, &p); err != nil {
		return DefaultPrefs()
	}
	return p.Normalize()
}

// SavePrefs validates and writes prefs.json with user-only permissions.
func (m *Manager) SavePrefs(p Prefs) (Prefs, error) {
	clean := p.Normalize()
	data, err := json.MarshalIndent(clean, "", "  ")
	if err != nil {
		return clean, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	err = os.WriteFile(filepath.Join(m.dir, "prefs.json"), data, 0o600)
	return clean, err
}

func normalizeCacheKey(key string) string {
	s := strings.ToLower(strings.TrimSpace(key))
	s = diacriticReplacer.Replace(s)
	s = inchMarkPattern.ReplaceAllString(s, "$1 inch ")
	return strings.Join(strings.Fields(s), " ")
}

func cacheFileKey(kind, key string) string {
	sum := sha256.Sum256([]byte(kind + ":" + normalizeCacheKey(key)))
	return hex.EncodeToString(sum[:])
}

// GetCached reads a fresh cached entry into target.
func (m *Manager) GetCached(kind, key string, maxAge time.Duration, target any) (time.Time, bool) {
	id := cacheFileKey(kind, key)
	now := time.Now().UTC()

	m.mu.RLock()
	env, ok := m.mem[id]
	m.mu.RUnlock()

	if !ok {
		raw, err := os.ReadFile(filepath.Join(m.dir, "cache", id+".json"))
		if err != nil {
			return time.Time{}, false
		}
		if err := json.Unmarshal(raw, &env); err != nil {
			return time.Time{}, false
		}
		m.mu.Lock()
		m.mem[id] = env
		m.mu.Unlock()
	}

	if env.CachedAt.IsZero() || maxAge <= 0 || now.Sub(env.CachedAt) >= maxAge {
		return time.Time{}, false
	}
	if err := json.Unmarshal(env.Payload, target); err != nil {
		return time.Time{}, false
	}
	return env.CachedAt, true
}

// SetCached writes a JSON entry to memory and disk cache.
func (m *Manager) SetCached(kind, key string, value any) time.Time {
	now := time.Now().UTC()
	payload, err := json.Marshal(value)
	if err != nil {
		return now
	}
	env := cacheEnvelope{CachedAt: now, Payload: payload}
	id := cacheFileKey(kind, key)

	m.mu.Lock()
	m.mem[id] = env
	m.mu.Unlock()

	if raw, err := json.Marshal(env); err == nil {
		_ = os.WriteFile(filepath.Join(m.dir, "cache", id+".json"), raw, 0o600)
	}
	return now
}

// GetHistory reads the stored PriceMemory for canonicalKey without mutating history.json.
func (m *Manager) GetHistory(canonicalKey string) *PriceMemory {
	normKey := normalizeCacheKey(canonicalKey)
	if normKey == "" {
		return nil
	}

	m.mu.RLock()
	defer m.mu.RUnlock()

	raw, err := os.ReadFile(filepath.Join(m.dir, "history.json"))
	if err != nil {
		return nil
	}
	var hist map[string]PriceMemory
	if err := json.Unmarshal(raw, &hist); err != nil {
		return nil
	}
	pm, ok := hist[normKey]
	if !ok {
		return nil
	}
	copyPM := pm
	return &copyPM
}

// RecordAndGetHistory records the current minimum RON price in history.json and returns
// the previously stored PriceMemory (or nil on the first-ever sighting).
func (m *Manager) RecordAndGetHistory(canonicalKey string, currentMinRON float64, bestStore string) *PriceMemory {
	normKey := normalizeCacheKey(canonicalKey)
	if normKey == "" || currentMinRON <= 0 {
		return nil
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	histPath := filepath.Join(m.dir, "history.json")
	hist := make(map[string]PriceMemory)
	if raw, err := os.ReadFile(histPath); err == nil {
		_ = json.Unmarshal(raw, &hist)
	}

	now := time.Now().UTC()
	prev, exists := hist[normKey]
	if !exists {
		hist[normKey] = PriceMemory{
			PrevRON:   currentMinRON,
			PrevAt:    now,
			LowestRON: currentMinRON,
			LowestAt:  now,
			BestStore: strings.TrimSpace(bestStore),
			SeenCount: 1,
		}
		if encoded, err := json.MarshalIndent(hist, "", "  "); err == nil {
			_ = os.WriteFile(histPath, encoded, 0o600)
		}
		return nil
	}

	prevCopy := prev
	updated := prev
	updated.PrevRON = currentMinRON
	updated.PrevAt = now
	updated.SeenCount = prev.SeenCount + 1
	if prev.LowestRON <= 0 || currentMinRON <= prev.LowestRON {
		updated.LowestRON = currentMinRON
		updated.LowestAt = now
		if s := strings.TrimSpace(bestStore); s != "" {
			updated.BestStore = s
		}
	} else if updated.BestStore == "" && strings.TrimSpace(bestStore) != "" {
		updated.BestStore = strings.TrimSpace(bestStore)
	}
	hist[normKey] = updated

	if encoded, err := json.MarshalIndent(hist, "", "  "); err == nil {
		_ = os.WriteFile(histPath, encoded, 0o600)
	}
	return &prevCopy
}

// GetFXRates returns cached daily ECB FX rates (refreshing once per 24h) or fallback rates.
func (m *Manager) GetFXRates(ctx context.Context) FXRates {
	m.fxMu.Lock()
	defer m.fxMu.Unlock()

	fxPath := filepath.Join(m.dir, "fx.json")
	if raw, err := os.ReadFile(fxPath); err == nil {
		var cached FXRates
		if json.Unmarshal(raw, &cached) == nil && len(cached.ToRON) > 0 && time.Since(cached.UpdatedAt) < FXRefreshTTL {
			return cached
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, m.fxURL, nil)
	if err == nil {
		resp, err := m.client.Do(req)
		if err == nil {
			defer resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				body, err := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				if err == nil {
					if parsed, err := ParseECBDailyXML(body); err == nil {
						if encoded, err := json.MarshalIndent(parsed, "", "  "); err == nil {
							_ = os.WriteFile(fxPath, encoded, 0o600)
						}
						return parsed
					}
				}
			}
		}
	}

	// If refresh failed, prefer slightly stale fx.json over hardcoded fallback.
	if raw, err := os.ReadFile(fxPath); err == nil {
		var stale FXRates
		if json.Unmarshal(raw, &stale) == nil && len(stale.ToRON) > 0 {
			return stale
		}
	}
	return DefaultFXRates()
}

type ecbEnvelope struct {
	Cube struct {
		TimeCube struct {
			Time  string `xml:"time,attr"`
			Rates []struct {
				Currency string `xml:"currency,attr"`
				Rate     string `xml:"rate,attr"`
			} `xml:"Cube"`
		} `xml:"Cube"`
	} `xml:"Cube"`
}

// ParseECBDailyXML parses ECB eurofxref-daily.xml and computes currency-to-RON multipliers.
func ParseECBDailyXML(data []byte) (FXRates, error) {
	var env ecbEnvelope
	if err := xml.Unmarshal(data, &env); err != nil {
		return FXRates{}, err
	}
	perEUR := map[string]float64{"EUR": 1.0}
	for _, r := range env.Cube.TimeCube.Rates {
		val, err := strconv.ParseFloat(strings.TrimSpace(r.Rate), 64)
		if err == nil && val > 0 {
			perEUR[strings.ToUpper(strings.TrimSpace(r.Currency))] = val
		}
	}
	ronPerEUR, ok := perEUR["RON"]
	if !ok || ronPerEUR <= 0 {
		return FXRates{}, errors.New("ECB XML missing RON rate")
	}
	toRON := make(map[string]float64, len(perEUR))
	for cur, r := range perEUR {
		toRON[cur] = ronPerEUR / r
	}
	toRON["RON"] = 1.0
	return FXRates{
		UpdatedAt: time.Now().UTC(),
		Source:    "ecb_daily",
		ToRON:     toRON,
	}, nil
}
