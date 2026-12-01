package store

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPrefsRoundTripAndDefaults(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	def := mgr.LoadPrefs()
	if def.Delivery != "courier" || def.Payment != "card" || def.EmagGenius != "none" {
		t.Fatalf("unexpected defaults: %+v", def)
	}

	saved, err := mgr.SavePrefs(Prefs{
		SerperKey:           "  test-key-123  ",
		Delivery:            "invalid-mode",
		Payment:             "ramburs",
		EmagGenius:          "premium",
		FarmaciaTeiElite:    true,
		UnknownShipEstimate: -5,
	})
	if err != nil {
		t.Fatalf("SavePrefs: %v", err)
	}
	if saved.SerperKey != "test-key-123" || saved.Delivery != "courier" || saved.UnknownShipEstimate != 0 {
		t.Fatalf("normalization failed: %+v", saved)
	}

	reloaded := mgr.LoadPrefs()
	if reloaded.SerperKey != "test-key-123" || reloaded.Payment != "ramburs" || !reloaded.FarmaciaTeiElite {
		t.Fatalf("reload mismatch: %+v", reloaded)
	}
}

func TestCacheHitExpiryAndKeyNormalization(t *testing.T) {
	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	type sample struct {
		Name string `json:"name"`
	}
	mgr.SetCached("ro", `Timberland 6"  Premium Bărbați Şi Țară`, sample{Name: "ok"})

	var out sample
	if _, ok := mgr.GetCached("ro", "  timberland   6 inch premium barbati si tara ", time.Minute, &out); !ok || out.Name != "ok" {
		t.Fatalf("expected normalized cache hit, got ok=%v out=%+v", ok, out)
	}
	if _, ok := mgr.GetCached("ro", "timberland 6 inch premium barbati si tara", 0, &out); ok {
		t.Fatalf("expected expired cache when maxAge=0")
	}
}

func TestNewManagerPrunesExpiredCache(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	expiredEnv, _ := json.Marshal(cacheEnvelope{
		CachedAt: time.Now().UTC().Add(-DefaultCacheTTL - time.Minute),
		Payload:  json.RawMessage(`{"x":1}`),
	})
	expiredPath := filepath.Join(cacheDir, "expired.json")
	if err := os.WriteFile(expiredPath, expiredEnv, 0o600); err != nil {
		t.Fatalf("write expired: %v", err)
	}

	freshEnv, _ := json.Marshal(cacheEnvelope{
		CachedAt: time.Now().UTC().Add(-5 * time.Minute),
		Payload:  json.RawMessage(`{"x":2}`),
	})
	freshPath := filepath.Join(cacheDir, "fresh.json")
	if err := os.WriteFile(freshPath, freshEnv, 0o600); err != nil {
		t.Fatalf("write fresh: %v", err)
	}

	if _, err := NewManager(dir); err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	if _, err := os.Stat(expiredPath); !os.IsNotExist(err) {
		t.Fatalf("expected expired cache file pruned, stat err=%v", err)
	}
	if _, err := os.Stat(freshPath); err != nil {
		t.Fatalf("expected fresh cache file preserved, stat err=%v", err)
	}
}

func TestPriceMemoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	mgr, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// First sighting -> returns nil, persists sighting.
	if pm := mgr.RecordAndGetHistory(`Timberland 6"  Premium`, 699.90, "Sizeer.ro"); pm != nil {
		t.Fatalf("expected nil on first sighting, got %+v", pm)
	}

	// Second sighting (higher price, normalized key) -> returns first sighting, keeps LowestRON=699.90.
	pm2 := mgr.RecordAndGetHistory("timberland 6 inch premium", 749.00, "epantofi.ro")
	if pm2 == nil {
		t.Fatalf("expected previous PriceMemory on second sighting")
	}
	if pm2.PrevRON != 699.90 || pm2.LowestRON != 699.90 || pm2.BestStore != "Sizeer.ro" || pm2.SeenCount != 1 {
		t.Fatalf("unexpected second sighting memory: %+v", pm2)
	}

	// Third sighting (new lowest price) -> returns second's PrevRON=749.00 & LowestRON=699.90.
	mgr2, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager reload: %v", err)
	}
	pm3 := mgr2.RecordAndGetHistory("timberland 6 inch premium", 649.00, "Footshop.ro")
	if pm3 == nil {
		t.Fatalf("expected previous PriceMemory on third sighting")
	}
	if pm3.PrevRON != 749.00 || pm3.LowestRON != 699.90 || pm3.BestStore != "Sizeer.ro" || pm3.SeenCount != 2 {
		t.Fatalf("unexpected third sighting memory: %+v", pm3)
	}

	// Fourth sighting -> verifies third's new lowest persisted cleanly to history.json.
	pm4 := mgr2.RecordAndGetHistory("timberland 6 inch premium", 660.00, "Modivo.ro")
	if pm4 == nil {
		t.Fatalf("expected previous PriceMemory on fourth sighting")
	}
	if pm4.PrevRON != 649.00 || pm4.LowestRON != 649.00 || pm4.BestStore != "Footshop.ro" || pm4.SeenCount != 3 {
		t.Fatalf("unexpected fourth sighting memory: %+v", pm4)
	}

	// Read-only GetHistory must return current stored state (PrevRON=660, SeenCount=4) without mutating it.
	ro1 := mgr2.GetHistory("timberland 6 inch premium")
	ro2 := mgr2.GetHistory("timberland 6 inch premium")
	if ro1 == nil || ro2 == nil || ro1.PrevRON != 660.00 || ro1.LowestRON != 649.00 || ro1.SeenCount != 4 || ro2.SeenCount != 4 {
		t.Fatalf("expected non-mutating GetHistory, got ro1=%+v ro2=%+v", ro1, ro2)
	}
}

func TestECBFXParseAndFetch(t *testing.T) {
	xmlBody := `<?xml version="1.0" encoding="UTF-8"?>
<gesmes:Envelope xmlns:gesmes="http://www.gesmes.org/xml/2002-08-01" xmlns="http://www.ecb.int/vocabulary/2002-08-01/eurofxref">
  <Cube>
    <Cube time="2026-11-27">
      <Cube currency="RON" rate="4.9800"/>
      <Cube currency="HUF" rate="400.00"/>
      <Cube currency="PLN" rate="4.3000"/>
    </Cube>
  </Cube>
</gesmes:Envelope>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(xmlBody))
	}))
	defer srv.Close()

	mgr, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mgr.fxURL = srv.URL

	rates := mgr.GetFXRates(context.Background())
	if rates.Source != "ecb_daily" {
		t.Fatalf("expected ecb_daily, got %s", rates.Source)
	}
	ron, ok := rates.ConvertToRON(4990, "HUF")
	if !ok || ron < 61.5 || ron > 62.5 {
		t.Fatalf("unexpected HUF->RON conversion: %v (ok=%v)", ron, ok)
	}
}
