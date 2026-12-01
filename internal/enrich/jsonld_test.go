package enrich

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestValidatePublicURLBlocksPrivate(t *testing.T) {
	for _, bad := range []string{
		"http://127.0.0.1/test",
		"http://localhost/admin",
		"http://169.254.169.254/latest/meta-data",
		"http://192.168.1.1/",
		"http://100.64.0.1/",
		"http://0.1.2.3/",
		"http://192.0.0.1/",
		"http://198.18.0.1/",
		"http://240.0.0.1/",
		"http://[fc00::1]/",
		"http://[fe80::1]/",
		"http://[100::1]/",
		"http://[64:ff9b::1]/",
		"http://[::ffff:127.0.0.1]/",
		"file:///etc/passwd",
		"https://user:pass@example.ro/",
	} {
		if _, _, err := ValidatePublicURL(bad, false); err == nil {
			t.Fatalf("expected SSRF block for %s", bad)
		}
	}
}

func TestEnrichJSONLDAndBotBlock(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.Write([]byte(`<html><head><script type="application/ld+json">
{"@type":"Product","name":"Veinz 500g","image":["https://cdn.example.ro/veinz.jpg"],"offers":{"@type":"Offer","price":"94.50","priceCurrency":"RON","availability":"https://schema.org/InStock"}}
</script></head></html>`))
		case "/og":
			w.Write([]byte(`<html><head><meta property="og:image" content="http://cdn.example.ro/fallback.jpg"><meta property="og:image:secure_url" content="https://cdn.example.ro/og-veinz.jpg"><meta property="product:price:amount" content="101.20"><meta property="product:price:currency" content="RON"></head></html>`))
		case "/imgonly":
			w.Write([]byte(`<html><head><meta property="og:image" content="https://cdn.example.ro/logo-site.png"><meta property="og:image:secure_url" content="https://cdn.example.ro/hero-boot.jpg"></head></html>`))
		case "/eur":
			w.Write([]byte(`<html><head><script type="application/ld+json">
{"@type":"Product","name":"Veinz","offers":{"@type":"Offer","price":"19.95","priceCurrency":"EUR"}}
</script></head></html>`))
		case "/cf":
			w.WriteHeader(http.StatusForbidden)
			w.Write([]byte(`<html><title>Just a moment...</title></html>`))
		}
	}))
	defer srv.Close()

	f := &Fetcher{AllowPrivateForTest: true}
	res := f.EnrichBatch(context.Background(), []string{
		srv.URL + "/ok",
		srv.URL + "/og",
		srv.URL + "/imgonly",
		srv.URL + "/eur",
		srv.URL + "/cf",
	}, 5)

	if len(res) != 3 || res[srv.URL+"/ok"] == nil || res[srv.URL+"/og"] == nil || res[srv.URL+"/imgonly"] == nil {
		t.Fatalf("expected /ok, /og, and /imgonly enriched, got %+v", res)
	}
	got := res[srv.URL+"/ok"]
	if got.Price != 94.50 || got.InStock == nil || !*got.InStock || got.ImageURL != "https://cdn.example.ro/veinz.jpg" {
		t.Fatalf("unexpected enriched /ok result: %+v", got)
	}
	ogGot := res[srv.URL+"/og"]
	if ogGot.Price != 101.20 || ogGot.ImageURL != "https://cdn.example.ro/og-veinz.jpg" {
		t.Fatalf("unexpected enriched /og result: %+v", ogGot)
	}
	imgOnly := res[srv.URL+"/imgonly"]
	if imgOnly.Price != 0 || imgOnly.ImageURL != "https://cdn.example.ro/hero-boot.jpg" {
		t.Fatalf("expected hero image without logo on /imgonly, got %+v", imgOnly)
	}
}

func TestHeroImageExtractionQuality(t *testing.T) {
	// 1. Product.image takes precedence over og:image.
	htmlBoth := `<html><head>
		<meta property="og:image" content="https://cdn.example.ro/og-banner.jpg">
		<script type="application/ld+json">
		{"@type":"Product","name":"Whey Protein","image":"https://cdn.example.ro/product-main.jpg","offers":{"@type":"Offer","price":"149.90","priceCurrency":"RON"}}
		</script>
	</head></html>`
	res := ExtractPriceFromHTML(htmlBoth, "shop.ro")
	if res == nil || res.ImageURL != "https://cdn.example.ro/product-main.jpg" {
		t.Fatalf("expected Product.image to take precedence over og:image, got %+v", res)
	}

	// 2. Fallback to og:image when Product.image is a RO placeholder.
	htmlFallback := `<html><head>
		<meta property="og:image" content="https://cdn.example.ro/og-real.jpg?w=800&amp;h=800">
		<script type="application/ld+json">
		{"@type":"Product","name":"Whey","image":"https://cdn.example.ro/img/produs-nou.jpg","offers":{"@type":"Offer","price":"120","priceCurrency":"RON"}}
		</script>
	</head></html>`
	resFallback := ExtractPriceFromHTML(htmlFallback, "shop.ro")
	if resFallback == nil || resFallback.ImageURL != "https://cdn.example.ro/og-real.jpg?w=800&h=800" {
		t.Fatalf("expected unescaped og:image fallback when Product.image is placeholder, got %+v", resFallback)
	}

	// 3. itemListElement is NOT falsely extracted.
	htmlList := `<html><head>
		<script type="application/ld+json">
		{"@type":"ItemList","itemListElement":[{"@type":"ListItem","position":1,"item":{"@type":"Product","name":"Item 1","image":"https://cdn.example.ro/item1.jpg","offers":{"@type":"Offer","price":"55.00","priceCurrency":"RON"}}}]}
		</script>
	</head></html>`
	if resList := ExtractPriceFromHTML(htmlList, "shop.ro"); resList != nil {
		t.Fatalf("expected ItemList itemListElement not to be extracted as PDP, got %+v", resList)
	}

	// 4. RO placeholder images (produs-nou, fara-poza) are rejected.
	for _, bad := range []string{
		"https://shop.ro/media/produs-nou.png",
		"https://shop.ro/assets/fara-poza.jpg",
		"https://shop.ro/assets/fara_poza_big.webp",
		"https://shop.ro/static/no-image.jpg",
	} {
		if !isGenericLogoImage(bad) {
			t.Fatalf("expected placeholder rejection for %s", bad)
		}
	}

	// 5. &amp; unescaping + relative & protocol-relative URL resolution.
	htmlRel := `<html><head><meta property="og:image" content="/media/catalog/shoe.jpg?w=600&amp;fit=cover"></head></html>`
	resRel := ExtractPriceFromHTML(htmlRel, "epantofi.ro")
	if resRel == nil || resRel.ImageURL != "https://epantofi.ro/media/catalog/shoe.jpg?w=600&fit=cover" {
		t.Fatalf("expected resolved relative URL, got %+v", resRel)
	}

	htmlProtoRel := `<html><head><script type="application/ld+json">{"@type":"Product","name":"6&quot; Boots &amp; Care","image":"//cdn.epantofi.ro/shoe2.jpg","offers":{"@type":"Offer","price":"299","priceCurrency":"RON"}}</script></head></html>`
	resProto := ExtractPriceFromHTML(htmlProtoRel, "epantofi.ro")
	if resProto == nil || resProto.ImageURL != "https://cdn.epantofi.ro/shoe2.jpg" || resProto.Title != `6" Boots & Care` {
		t.Fatalf("expected resolved protocol-relative URL and unescaped title, got %+v", resProto)
	}

	// 6. Multiple og:image tags: skips rejected logo on first tag and finds real hero on second.
	htmlMultiOG := `<html><head>
		<meta property="og:image" content="https://cdn.example.ro/site-logo.png">
		<meta property="og:image" content="https://cdn.example.ro/real-hero.jpg">
	</head></html>`
	resMultiOG := ExtractPriceFromHTML(htmlMultiOG, "shop.ro")
	if resMultiOG == nil || resMultiOG.ImageURL != "https://cdn.example.ro/real-hero.jpg" {
		t.Fatalf("expected second og:image when first is a logo, got %+v", resMultiOG)
	}
}

func makeNoisyPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	var seed uint32 = 0x12345678
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			seed = seed*1664525 + 1013904223
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(seed >> 24),
				G: uint8(seed >> 16),
				B: uint8(seed >> 8),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	return buf.Bytes()
}

func TestValidateHeroImage(t *testing.T) {
	goodPNG := makeNoisyPNG(t, 300, 300)
	tinyPNG := makeNoisyPNG(t, 50, 50)
	bannerPNG := makeNoisyPNG(t, 800, 100)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good.png":
			w.Header().Set("Content-Type", "image/png")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(goodPNG)
		case "/tiny.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(tinyPNG)
		case "/banner.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write(bannerPNG)
		case "/page.html":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write(make([]byte, 5000))
		case "/icon.svg":
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(make([]byte, 5000))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	f := &Fetcher{AllowPrivateForTest: true}
	ctx := context.Background()

	good := f.ValidateHeroImage(ctx, srv.URL+"/good.png")
	if !good.Valid || good.Width != 300 || good.Height != 300 {
		t.Fatalf("expected valid 300x300 PNG, got %+v", good)
	}

	tiny := f.ValidateHeroImage(ctx, srv.URL+"/tiny.png")
	if tiny.Valid {
		t.Fatalf("expected tiny 50x50 PNG to be rejected, got %+v", tiny)
	}

	banner := f.ValidateHeroImage(ctx, srv.URL+"/banner.png")
	if banner.Valid {
		t.Fatalf("expected wide banner 800x100 PNG to be rejected, got %+v", banner)
	}

	htmlResp := f.ValidateHeroImage(ctx, srv.URL+"/page.html")
	if htmlResp.Valid {
		t.Fatalf("expected HTML response to be rejected, got %+v", htmlResp)
	}

	svgResp := f.ValidateHeroImage(ctx, srv.URL+"/icon.svg")
	if svgResp.Valid {
		t.Fatalf("expected SVG response to be rejected, got %+v", svgResp)
	}

	batch := f.ValidateHeroBatch(ctx, []string{
		srv.URL + "/good.png",
		srv.URL + "/tiny.png",
		srv.URL + "/banner.png",
		srv.URL + "/page.html",
		srv.URL + "/icon.svg",
	}, 4)
	if len(batch) != 4 || !batch[srv.URL+"/good.png"].Valid || batch[srv.URL+"/tiny.png"].Valid {
		t.Fatalf("unexpected ValidateHeroBatch result: %+v", batch)
	}
}

func TestDecodeWebPDimensions(t *testing.T) {
	// VP8 lossy 320x240
	vp8 := make([]byte, 30)
	copy(vp8[0:4], "RIFF")
	copy(vp8[8:12], "WEBP")
	copy(vp8[12:16], "VP8 ")
	vp8[23], vp8[24], vp8[25] = 0x9d, 0x01, 0x2a
	binary.LittleEndian.PutUint16(vp8[26:28], 320)
	binary.LittleEndian.PutUint16(vp8[28:30], 240)
	if w, h, ok := decodeWebPDimensions(vp8); !ok || w != 320 || h != 240 {
		t.Fatalf("VP8 decode failed: got %dx%d ok=%v", w, h, ok)
	}

	// VP8L lossless 400x300
	vp8l := make([]byte, 25)
	copy(vp8l[0:4], "RIFF")
	copy(vp8l[8:12], "WEBP")
	copy(vp8l[12:16], "VP8L")
	vp8l[20] = 0x2f
	bits := uint32(400-1) | (uint32(300-1) << 14)
	binary.LittleEndian.PutUint32(vp8l[21:25], bits)
	if w, h, ok := decodeWebPDimensions(vp8l); !ok || w != 400 || h != 300 {
		t.Fatalf("VP8L decode failed: got %dx%d ok=%v", w, h, ok)
	}

	// VP8X extended 500x600
	vp8x := make([]byte, 30)
	copy(vp8x[0:4], "RIFF")
	copy(vp8x[8:12], "WEBP")
	copy(vp8x[12:16], "VP8X")
	wVal := uint32(500 - 1)
	hVal := uint32(600 - 1)
	vp8x[24], vp8x[25], vp8x[26] = byte(wVal), byte(wVal>>8), byte(wVal>>16)
	vp8x[27], vp8x[28], vp8x[29] = byte(hVal), byte(hVal>>8), byte(hVal>>16)
	if w, h, ok := decodeWebPDimensions(vp8x); !ok || w != 500 || h != 600 {
		t.Fatalf("VP8X decode failed: got %dx%d ok=%v", w, h, ok)
	}
}
