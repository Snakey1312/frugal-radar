package serper

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestSearchROAndEU(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-KEY") != "valid-key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req serperReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/shopping":
			if req.GL == "ro" && req.Num != 20 {
				t.Errorf("expected RO /shopping Num=20, got %d", req.Num)
			}
			if req.GL != "ro" && req.Num != 10 {
				t.Errorf("expected EU /shopping Num=10, got %d", req.Num)
			}
			_ = json.NewEncoder(w).Encode(shoppingResp{
				Shopping: []ShoppingItem{{Title: req.Q + " item", Source: "Store-" + req.GL, Price: "99,90 RON"}},
			})
		case "/search":
			if req.Num != 10 {
				t.Errorf("expected RO /search Num=10, got %d", req.Num)
			}
			_ = json.NewEncoder(w).Encode(searchResp{
				Organic: []OrganicItem{{Title: req.Q + " organic", Link: "https://example.ro/p/1"}},
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}

	if _, err := client.SearchRO(context.Background(), "bad", "veinz"); err == nil {
		t.Fatal("expected auth error for bad key")
	}

	ro, err := client.SearchRO(context.Background(), "valid-key", "GymBeam Veinz")
	if err != nil {
		t.Fatalf("SearchRO failed: %v", err)
	}
	if ro.ShoppingErr {
		t.Fatal("expected ShoppingErr=false when /shopping succeeded")
	}
	if len(ro.Shopping) != 1 || len(ro.Organic) != 1 {
		t.Fatalf("unexpected RO counts: shop=%d org=%d", len(ro.Shopping), len(ro.Organic))
	}

	eu, err := client.SearchEU(context.Background(), "valid-key", "GymBeam Veinz", []string{"hu", "de"})
	if err != nil {
		t.Fatalf("SearchEU failed: %v", err)
	}
	if len(eu.Markets["hu"]) != 1 || len(eu.Markets["de"]) != 1 {
		t.Fatalf("unexpected EU markets: %+v", eu.Markets)
	}
}

func TestSearchROShoppingErrFlag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/shopping":
			w.WriteHeader(http.StatusInternalServerError)
		case "/search":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(searchResp{
				Organic: []OrganicItem{{Title: "fallback organic", Link: "https://example.ro/p/1"}},
			})
		}
	}))
	defer srv.Close()

	client := &Client{BaseURL: srv.URL, HTTP: srv.Client()}
	ro, err := client.SearchRO(context.Background(), "valid-key", "creatina")
	if err != nil {
		t.Fatalf("expected SearchRO to succeed when /search succeeds, got: %v", err)
	}
	if !ro.ShoppingErr {
		t.Fatal("expected ShoppingErr=true when /shopping failed")
	}
	if len(ro.Organic) != 1 {
		t.Fatalf("expected 1 organic item, got %d", len(ro.Organic))
	}
}

func TestSuggestParsesAndCaches(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		q := r.URL.Query().Get("q")
		if q == "fail" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		if r.URL.Query().Get("client") != "firefox" || r.URL.Query().Get("hl") != "ro" || r.URL.Query().Get("gl") != "ro" || r.URL.Query().Get("ie") != "utf-8" || r.URL.Query().Get("oe") != "utf-8" {
			t.Errorf("unexpected suggest query params: %s", r.URL.RawQuery)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`["creatina",[" creatină monohidrată ","creatina gymbeam","Creatina GymBeam","","creatina pudra","creatina pastile","creatina pret","creatina 6","creatina 7"]]`))
		_ = n
	}))
	defer srv.Close()

	client := &Client{SuggestURL: srv.URL, HTTP: srv.Client()}

	if got := client.Suggest(context.Background(), "  ab "); got != nil {
		t.Fatalf("expected nil for short prefix, got %v", got)
	}
	if hits.Load() != 0 {
		t.Fatalf("expected 0 HTTP calls for short prefix, got %d", hits.Load())
	}

	got := client.Suggest(context.Background(), "creatina")
	want := []string{
		"creatină monohidrată",
		"creatina gymbeam",
		"creatina pudra",
		"creatina pastile",
		"creatina pret",
		"creatina 6",
	}
	if len(got) != len(want) {
		t.Fatalf("expected %d suggestions, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("suggestion[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", hits.Load())
	}

	// Case-insensitive cache hit should not issue another HTTP request.
	cached := client.Suggest(context.Background(), "  CREATINA ")
	if len(cached) != len(want) || hits.Load() != 1 {
		t.Fatalf("expected cache hit with hits=1, got hits=%d cached=%v", hits.Load(), cached)
	}

	// Failure fails open.
	if bad := client.Suggest(context.Background(), "fail"); bad != nil {
		t.Fatalf("expected nil on non-200 suggest response, got %v", bad)
	}
}
