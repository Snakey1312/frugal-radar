package matcher

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"frugal-radar/internal/cost"
	"frugal-radar/internal/enrich"
	"frugal-radar/internal/serper"
	"frugal-radar/internal/store"
)

var (
	nonAlnumRe       = regexp.MustCompile(`[^a-z0-9.]+`)
	gluedUnitRe      = regexp.MustCompile(`\b(\d+(?:\.\d+)?)\s*(g|kg|ml|l|gb|tb|mb|caps|tab|tabs|buc|bucati|db)\b`)
	consumableUnitRe = regexp.MustCompile(`\b(\d+(?:\.\d+)?)\s*(g|kg|ml|l|caps|tab|tabs|buc|bucati|db)\b`)
	multipackRe      = regexp.MustCompile(`\b(\d+)\s*[x×]\s*(\d+(?:[.,]\d+)?)\s*(g|kg|ml|l|caps|tab|tabs|buc|bucati|db)\b`)
	shoeSizeRe       = regexp.MustCompile(`(?:^|\s)(3[5-9]|4[0-9]|50)(?:[.,](5))?(?:\s|$)`)
	explicitSizeRe   = regexp.MustCompile(`\b(?:eu|eur|marime|marimea|size)\s*:?\s*(3[5-9]|4[0-9]|50(?:[.,]5)?|xxs|xs|s|m|l|xl|xxl)\b`)
	eanRe            = regexp.MustCompile(`\b(\d{13})\b`)
	styleCodeRe      = regexp.MustCompile(`\b([a-z]{1,3}\d{3,6}[-/]\d{2,4}|[a-z]{1,3}\d[a-z0-9]{5,9}|\d{5,6}[-/]\d{3})\b`)
	cellularNetGRe   = regexp.MustCompile(`\b[2345]G\b`)
	inchMarkRe       = regexp.MustCompile(`(\d+)\s*(?:"|''|″|”)`)
	pdpTrailingIDRe  = regexp.MustCompile(`/\d{4,}$`)
	pdpPhpIDRe       = regexp.MustCompile(`-x\d+\.php$`)
	pdpInlineIDRe    = regexp.MustCompile(`/i\d{4,}(?:/|$)`)
	pdpDashPIDRe     = regexp.MustCompile(`-p-?[a-z0-9]*\d[a-z0-9]*(?:/|$)`)
	upperSERe        = regexp.MustCompile(`\bSE\b`)
	decimalCommaRe   = regexp.MustCompile(`(\d),(\d)`)
)

var stopAndNoiseWords = map[string]bool{
	"de": true, "cu": true, "si": true, "la": true, "in": true, "pe": true,
	"din": true, "sau": true, "pentru": true, "pt": true, "for": true,
	"with": true, "and": true, "the": true, "of": true, "pret": true,
	"pre": true, "workout": true, "preworkout": true, "antrenament": true,
	"pantofi": true, "sport": true, "adidasi": true, "sneakers": true,
	"shoes": true, "lowtop": true, "men": true, "mens": true, "women": true,
	"womens": true, "wmns": true, "femei": true, "barbati": true, "dama": true,
	"copii": true, "kids": true, "kid": true, "gs": true, "eur": true, "eu": true,
	"marime": true, "marimea": true, "size": true,
}

var colorWords = map[string]string{
	"black": "black", "negru": "black", "neagra": "black", "negri": "black", "negre": "black", "schwarz": "black",
	"white": "white", "alb": "white", "alba": "white", "albi": "white", "albe": "white", "weiss": "white",
	"red": "red", "rosu": "red", "rosie": "red", "rosii": "red",
	"blue": "blue", "albastru": "blue", "albastra": "blue", "albastri": "blue", "navy": "blue", "bleumarin": "blue",
	"grey": "grey", "gray": "grey", "gri": "grey",
	"green": "green", "verde": "green", "verzi": "green",
	"yellow": "yellow", "galben": "yellow", "galbena": "yellow",
	"orange": "orange", "portocaliu": "orange", "portocalie": "orange",
	"pink": "pink", "roz": "pink",
	"purple": "purple", "mov": "purple", "violet": "purple",
	"beige": "beige", "bej": "beige",
	"brown": "brown", "maro": "brown", "maroniu": "brown",
	"silver": "silver", "argintiu": "silver", "argintie": "silver",
	"gold": "gold", "auriu": "gold", "aurie": "gold",
	"wheat": "wheat", "grau": "wheat",
	"tan": "tan",
	"camel": "camel",
	"sand": "sand", "nisip": "sand",
	"rust": "rust", "caramiziu": "rust", "ruginiu": "rust",
	"olive": "olive", "oliv": "olive", "masliniu": "olive",
	"khaki": "khaki", "kaki": "khaki",
	"burgundy": "burgundy", "visiniu": "burgundy", "bordo": "burgundy",
	"cream": "cream", "crem": "cream",
	"charcoal": "charcoal", "antracit": "charcoal",
	"multicolor": "multicolor", "multicolora": "multicolor", "multicolori": "multicolor",
}

var accessoryTerms = []string{
	"husa", "huse", "folie", "folii", "sticla", "cablu", "cabluri",
	"incarcator", "adaptor", "curea", "curele", "bratara", "carcasa",
	"rezerva", "rezerve", "refill", "capete", "lame", "sireturi", "branturi",
	"case", "cover", "screen protector", "charger", "cable", "strap", "adapter",
	"waterblock", "water block", "eisblock", "watercooling", "water cooling",
	"bloc racire", "racire lichida", "backplate", "riser", "bracket",
	"cooler", "heatsink", "radiator", "ventilator", "thermal pad", "pasta termica",
	"suport", "mount", "dock", "baterie", "acumulator", "filtru",
	"macheta", "figurina", "breloc", "sticker", "insoles", "laces",
}

// Accessory terms that frequently appear in main device titles as "cu <term>" or "fara <term>".
var deviceIncludedAccTerms = map[string]bool{
	"baterie": true, "acumulator": true, "incarcator": true, "cablu": true,
	"adaptor": true, "adapter": true, "charger": true, "cable": true,
	"dock": true, "suport": true, "filtru": true, "cooler": true,
}

var refurbTerms = []string{
	"resigilat", "resigilata", "resigilate", "reconditionat", "reconditionata",
	"refurbished", "second hand", "open box", "demo",
}

var ignoredOrganicHosts = []string{
	"facebook.com", "youtube.com", "youtu.be", "instagram.com",
	"tiktok.com", "reddit.com", "pinterest.com", "wikipedia.org",
	"compari.ro", "price.ro", "shopmania.ro", "glami.ro", "favi.ro",
	"olx.ro", "okazii.ro", "vinted.ro", "publi24.ro",
	"idealo.de", "ceneo.pl", "arukereso.hu", "heureka.sk",
}

var foreignTLDs = []string{".hu", ".sk", ".cz", ".de", ".at", ".pl", ".bg", ".hr", ".fr", ".it", ".es", ".co.uk"}

var roReflexiveVerbs = map[string]bool{
	"aplica": true, "poate": true, "recomanda": true, "livreaza": true, "vinde": true,
	"foloseste": true, "curata": true, "spala": true, "poarta": true, "potriveste": true,
	"fixeaza": true, "monteaza": true, "incarca": true, "conecteaza": true, "afla": true,
	"face": true, "vede": true, "regaseste": true, "asorteaza": true, "utilizeaza": true,
}

// Normalize folds diacritics across RO/DE/SK/HU/PL/CZ to clean lowercase ASCII.
func Normalize(s string) string {
	if s == "" {
		return ""
	}
	s = inchMarkRe.ReplaceAllString(strings.ToLower(s), "$1 inch ")
	repl := strings.NewReplacer(
		"ß", "ss", "ł", "l", "đ", "d", "ø", "o",
		",", ".", "×", " x ",
	)
	s = repl.Replace(s)

	decomposed := norm.NFD.String(s)
	var b strings.Builder
	b.Grow(len(decomposed))
	for _, r := range decomposed {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		b.WriteRune(r)
	}

	rawStr := nonAlnumRe.ReplaceAllString(b.String(), " ")
	// Keep decimal dots only when flanked by digits (45.5, 2.27); split domain/file dots (gymbeam.ro, dr.max, .html).
	runes := []rune(rawStr)
	for i, r := range runes {
		if r == '.' {
			prevDigit := i > 0 && runes[i-1] >= '0' && runes[i-1] <= '9'
			nextDigit := i+1 < len(runes) && runes[i+1] >= '0' && runes[i+1] <= '9'
			if !prevDigit || !nextDigit {
				runes[i] = ' '
			}
		}
	}
	clean := string(runes)
	clean = gluedUnitRe.ReplaceAllString(clean, "$1 $2")
	clean = strings.Join(strings.Fields(clean), " ")
	return clean
}

func canonicalAliases(normText string) string {
	s := " " + normText + " "
	for _, alias := range []string{" air max plus tn ", " air max tn ", " nike tn ", " tuned air "} {
		if strings.Contains(s, alias) {
			s = strings.ReplaceAll(s, alias, " air max plus ")
		}
	}
	for _, alias := range []string{" air force one ", " af1 ", " af 1 "} {
		if strings.Contains(s, alias) {
			s = strings.ReplaceAll(s, alias, " air force 1 ")
		}
	}
	return strings.Join(strings.Fields(s), " ")
}

func hasWord(padded string, word string) bool {
	return word != "" && strings.Contains(padded, " "+word+" ")
}

func extractColors(normText string) map[string]bool {
	colors := make(map[string]bool)
	padded := " " + normText + " "
	if strings.Contains(padded, " triple black ") {
		colors["black"] = true
	}
	if strings.Contains(padded, " triple white ") {
		colors["white"] = true
	}
	for _, w := range strings.Fields(normText) {
		if c, ok := colorWords[w]; ok {
			colors[c] = true
		}
	}
	return colors
}

func extractPrimaryColor(rawTitle string) string {
	normT := Normalize(rawTitle)
	fields := strings.Fields(normT)
	for i, w := range fields {
		if w == "triple" && i+1 < len(fields) {
			if fields[i+1] == "black" {
				return "Black"
			}
			if fields[i+1] == "white" {
				return "White"
			}
		}
		if c, ok := colorWords[w]; ok {
			return strings.ToUpper(c[:1]) + c[1:]
		}
	}
	return ""
}

func hasAccessoryTerm(padded, term string) bool {
	if !hasWord(padded, term) {
		return false
	}
	needle := " " + term + " "
	idx := 0
	for {
		pos := strings.Index(padded[idx:], needle)
		if pos < 0 {
			return false
		}
		abs := idx + pos
		prefix := padded[:abs]
		isNegated := strings.HasSuffix(prefix, " fara") || strings.HasSuffix(prefix, " without")
		isIncluded := deviceIncludedAccTerms[term] && (strings.HasSuffix(prefix, " cu") || strings.HasSuffix(prefix, " with"))
		if !isNegated && !isIncluded {
			return true
		}
		idx = abs + len(needle) - 1
	}
}

var roEnSingularPlurals = map[string]string{
	"proteine": "proteina", "proteina": "proteine",
	"rezerve": "rezerva", "rezerva": "rezerve",
	"ghete": "gheata", "gheata": "ghete",
	"cizme": "cizma", "cizma": "cizme",
	"creme": "crema", "crema": "creme",
	"casti": "casca", "casca": "casti",
	"lame": "lama", "lama": "lame",
	"geci": "geaca", "geaca": "geci",
	"camasi": "camasa", "camasa": "camasi",
	"rochii": "rochie", "rochie": "rochii",
}

func singularizeToken(tok string) string {
	if tok == "series" {
		return tok
	}
	if len(tok) >= 2 && strings.HasSuffix(tok, "s") && tok[0] >= '0' && tok[0] <= '9' {
		return tok[:len(tok)-1]
	}
	if len(tok) >= 5 && strings.HasSuffix(tok, "es") {
		stem := tok[:len(tok)-2]
		if strings.HasSuffix(stem, "s") || strings.HasSuffix(stem, "x") || strings.HasSuffix(stem, "z") ||
			strings.HasSuffix(stem, "ch") || strings.HasSuffix(stem, "sh") {
			return stem
		}
		return tok[:len(tok)-1]
	}
	if len(tok) >= 4 && strings.HasSuffix(tok, "s") &&
		!strings.HasSuffix(tok, "ss") && !strings.HasSuffix(tok, "us") && !strings.HasSuffix(tok, "is") {
		return tok[:len(tok)-1]
	}
	return tok
}

func tokenMatchesCandidate(padded string, candFields []string, tok string) bool {
	if hasWord(padded, tok) {
		return true
	}
	if sing := singularizeToken(tok); sing != tok && hasWord(padded, sing) {
		return true
	}
	if alt, ok := roEnSingularPlurals[tok]; ok && hasWord(padded, alt) {
		return true
	}
	if len(tok) >= 3 && hasWord(padded, tok+"s") {
		return true
	}
	if len(tok) >= 6 {
		for i := 0; i+1 < len(candFields); i++ {
			if candFields[i]+candFields[i+1] == tok {
				return true
			}
		}
	}
	return false
}

func extractProductCodes(raw string) []string {
	normS := Normalize(raw)
	seen := make(map[string]bool)
	var codes []string
	for _, m := range eanRe.FindAllString(normS, -1) {
		if !seen[m] {
			seen[m] = true
			codes = append(codes, m)
		}
	}
	for _, m := range styleCodeRe.FindAllString(strings.ToLower(raw), -1) {
		normCode := strings.NewReplacer("-", "", "/", "").Replace(m)
		if !seen[normCode] {
			seen[normCode] = true
			codes = append(codes, normCode)
		}
	}
	return codes
}

func codesConflict(qCodes []string, candRaw string) bool {
	if len(qCodes) == 0 {
		return false
	}
	candCodes := extractProductCodes(candRaw)
	if len(candCodes) == 0 {
		return false
	}
	qSet := make(map[string]bool, len(qCodes))
	for _, c := range qCodes {
		qSet[c] = true
	}
	for _, c := range candCodes {
		if qSet[c] {
			return false
		}
	}
	return true
}

func extractDistinctiveTokens(query string) (tokens []string, colors map[string]bool, hasAccessory bool, hasRefurb bool, codes []string) {
	normQ := canonicalAliases(Normalize(query))
	colors = extractColors(normQ)
	padded := " " + normQ + " "

	for _, t := range accessoryTerms {
		if hasAccessoryTerm(padded, t) {
			hasAccessory = true
			break
		}
	}
	for _, t := range refurbTerms {
		if hasWord(padded, t) {
			hasRefurb = true
			break
		}
	}
	codes = extractProductCodes(query)

	seen := make(map[string]bool)
	fields := strings.Fields(normQ)
	for i, w := range fields {
		if w == "triple" && i+1 < len(fields) && (fields[i+1] == "black" || fields[i+1] == "white") {
			// Keep "triple" as a distinctive token when user explicitly searched "triple black/white".
			if !seen[w] {
				seen[w] = true
				tokens = append(tokens, w)
			}
			continue
		}
		if _, isCol := colorWords[w]; isCol {
			continue
		}
		if stopAndNoiseWords[w] {
			continue
		}
		// Skip standalone consumable unit words so EU/RO titles written with "0.3 l" or omitting "g" can still match.
		if w == "g" || w == "kg" || w == "ml" || w == "l" {
			continue
		}
		if !seen[w] {
			seen[w] = true
			tokens = append(tokens, w)
		}
	}
	return tokens, colors, hasAccessory, hasRefurb, codes
}

func detectAudience(rawTitle string) string {
	p := " " + Normalize(rawTitle) + " "
	for _, k := range []string{"kids", "kid", "gs", "junior", "copii", "copil", "youth", "td", "ps", "baieti", "fete", "fetite"} {
		if hasWord(p, k) {
			return "kids"
		}
	}
	for _, w := range []string{"wmns", "women", "womens", "woman", "femei", "dama", "doamne", "ladies"} {
		if hasWord(p, w) {
			return "women"
		}
	}
	for _, m := range []string{"men", "mens", "barbati"} {
		if hasWord(p, m) {
			return "men"
		}
	}
	return ""
}

func extractSize(rawTitle string, isFootwear bool) string {
	normT := Normalize(rawTitle)
	if m := explicitSizeRe.FindStringSubmatch(normT); len(m) == 2 {
		return strings.ToUpper(strings.ReplaceAll(m[1], ",", "."))
	}
	if !isFootwear {
		return ""
	}
	// Strip weight/volume expressions before scanning bare 35..50 shoe sizes.
	scrubbed := multipackRe.ReplaceAllString(normT, " ")
	scrubbed = gluedUnitRe.ReplaceAllString(scrubbed, " ")
	matches := shoeSizeRe.FindAllStringSubmatch(scrubbed, -1)
	if len(matches) == 0 {
		return ""
	}
	// Prefer the last standalone shoe size token (titles usually end with ", 42" or "- 45.5").
	last := matches[len(matches)-1]
	sz := last[1]
	if last[2] != "" {
		sz += "." + last[2]
	}
	return sz
}

type packInfo struct {
	isMultipack  bool
	qty          float64
	baseUnit     string
	label        string
	unitPrice    string
	unitPriceVal float64
}

func canonicalPackLabel(val float64, unit string) (float64, string, string) {
	switch unit {
	case "g":
		if val >= 1000 {
			kg := val / 1000.0
			return kg, "kg", fmt.Sprintf("%g kg", kg)
		}
		return val, "g", fmt.Sprintf("%g g", val)
	case "kg":
		if val < 1 {
			g := cost.Round2(val * 1000.0)
			return g, "g", fmt.Sprintf("%g g", g)
		}
		return val, "kg", fmt.Sprintf("%g kg", val)
	case "ml":
		if val >= 1000 {
			l := val / 1000.0
			return l, "l", fmt.Sprintf("%g l", l)
		}
		return val, "ml", fmt.Sprintf("%g ml", val)
	case "l":
		if val < 1 {
			ml := cost.Round2(val * 1000.0)
			return ml, "ml", fmt.Sprintf("%g ml", ml)
		}
		return val, "l", fmt.Sprintf("%g l", val)
	default:
		return val, unit, fmt.Sprintf("%g %s", val, unit)
	}
}

func packBaseAmount(val float64, unit string) float64 {
	switch unit {
	case "kg", "l":
		return val * 1000.0
	default:
		return val
	}
}

func extractPackInfo(rawTitle string, price float64) packInfo {
	cleanedRaw := rawTitle
	if rawTitle != strings.ToUpper(rawTitle) {
		// Prevent "5G" / "4G" cellular network tokens in phone titles from being misread as "5 g" / "4 g".
		cleanedRaw = cellularNetGRe.ReplaceAllString(rawTitle, " ")
	}
	normT := Normalize(cleanedRaw)
	if m := multipackRe.FindStringSubmatch(normT); len(m) == 4 {
		cnt, _ := strconv.Atoi(m[1])
		val, _ := strconv.ParseFloat(strings.ReplaceAll(m[2], ",", "."), 64)
		unit := m[3]
		if cnt > 1 && val > 0 {
			lbl := fmt.Sprintf("%d × %g %s", cnt, val, unit)
			upLbl, upVal := calcUnitPrice(price, float64(cnt)*val, unit)
			return packInfo{
				isMultipack:  true,
				qty:          float64(cnt) * val,
				baseUnit:     unit,
				label:        lbl,
				unitPrice:    upLbl,
				unitPriceVal: upVal,
			}
		}
	}
	matches := consumableUnitRe.FindAllStringSubmatch(normT, -1)
	if len(matches) == 0 {
		return packInfo{}
	}
	// Pick the largest net package size (ties broken by last match, avoiding macro weights like "20 g proteina, 900 g").
	bestVal := 0.0
	bestUnit := ""
	bestScore := -1.0
	for _, m := range matches {
		val, err := strconv.ParseFloat(m[1], 64)
		if err != nil || val <= 0 {
			continue
		}
		unit := m[2]
		score := packBaseAmount(val, unit)
		if score >= bestScore {
			bestScore = score
			bestVal = val
			bestUnit = unit
		}
	}
	if bestVal <= 0 || bestUnit == "" {
		return packInfo{}
	}
	cQty, cUnit, cLabel := canonicalPackLabel(bestVal, bestUnit)
	upLbl, upVal := calcUnitPrice(price, bestVal, bestUnit)
	return packInfo{
		qty:          cQty,
		baseUnit:     cUnit,
		label:        cLabel,
		unitPrice:    upLbl,
		unitPriceVal: upVal,
	}
}

func calcUnitPrice(price, totalQty float64, unit string) (string, float64) {
	if price <= 0 || totalQty <= 0 {
		return "", 0
	}
	switch unit {
	case "g":
		val := cost.Round2(price / (totalQty / 1000.0))
		return fmt.Sprintf("%.2f/kg", val), val
	case "kg":
		val := cost.Round2(price / totalQty)
		return fmt.Sprintf("%.2f/kg", val), val
	case "ml":
		val := cost.Round2(price / (totalQty / 1000.0))
		return fmt.Sprintf("%.2f/l", val), val
	case "l":
		val := cost.Round2(price / totalQty)
		return fmt.Sprintf("%.2f/l", val), val
	case "caps", "tab", "tabs", "buc", "bucati", "db":
		if totalQty > 1 {
			val := cost.Round2(price / totalQty)
			return fmt.Sprintf("%.2f/%s", val, unit), val
		}
		return "", 0
	default:
		return "", 0
	}
}

func isFootwearContext(query string) bool {
	p := " " + canonicalAliases(Normalize(query)) + " "
	for _, kw := range []string{
		"air max", "air force", "dunk", "jordan", "samba", "gazelle", "ultraboost", "gel kayano",
		"sneakers", "adidasi", "pantofi", "ghete", "tenisi", "bocanci", "cizme", "boots", "sandale",
		"nike", "adidas", "new balance", "asics", "salomon", "ugg", "timberland", "timberlands",
		"converse", "vans", "puma", "reebok", "hoka", "skechers", "martens",
	} {
		if strings.Contains(p, " "+kw+" ") {
			return true
		}
	}
	return false
}

func inferVertical(query string, keptRules []*cost.StoreRule) string {
	scores := map[string]int{
		"hardware_tech":    0,
		"footwear_apparel": 0,
		"consumable_pack":  0,
	}
	p := " " + canonicalAliases(Normalize(query)) + " "

	if isFootwearContext(query) {
		scores["footwear_apparel"] += 3
	}
	for _, kw := range []string{
		"geaca", "hanorac", "tricou", "pantaloni", "blugi", "jacket", "hoodie",
		"shirt", "rochie", "camasa", "papuci", "slapi", "cizme", "ghete",
	} {
		if strings.Contains(p, " "+kw+" ") {
			scores["footwear_apparel"] += 3
			break
		}
	}
	for _, kw := range []string{
		"rx", "rtx", "gtx", "gpu", "cpu", "ryzen", "intel", "iphone", "samsung", "galaxy",
		"laptop", "monitor", "ssd", "nvme", "ram", "ddr4", "ddr5", "placa video", "procesor",
		"placa de baza", "sursa", "casti", "headphones", "sony", "garmin", "dyson", "philips",
		"oneblade", "airpods", "macbook", "ipad", "oled", "4k", "gb", "tb", "mhz", "ghz",
		"5g", "4g", "xiaomi", "motorola", "pixel", "oneplus", "huawei", "asus", "msi",
		"gigabyte", "sapphire", "lenovo", "router", "tv", "televizor",
	} {
		if strings.Contains(p, " "+kw+" ") {
			scores["hardware_tech"] += 3
			break
		}
	}
	for _, kw := range []string{
		"ml", "g", "kg", "l", "crema", "serum", "sampon", "gel", "spray", "parfum",
		"proteina", "whey", "creatina", "veinz", "vitamina", "omega", "magneziu",
		"capsule", "tablete", "collonil", "cerave", "bioderma", "vichy", "nivea", "cafea",
	} {
		if strings.Contains(p, " "+kw+" ") {
			scores["consumable_pack"] += 3
			break
		}
	}

	for _, r := range keptRules {
		if r == nil {
			continue
		}
		switch r.Vertical {
		case "electronics":
			scores["hardware_tech"]++
		case "fashion", "footwear":
			scores["footwear_apparel"]++
		case "supplements_sport", "pharmacy_beauty":
			scores["consumable_pack"]++
		}
	}

	bestVert := "general"
	bestScore := 0
	for _, v := range []string{"footwear_apparel", "hardware_tech", "consumable_pack"} {
		if scores[v] > bestScore {
			bestScore = scores[v]
			bestVert = v
		}
	}
	return bestVert
}

func matchesQueryTokens(rawTitle string, qTokens []string, qColors map[string]bool, qAcc, qRefurb bool, qAudience string) bool {
	if len(qTokens) == 0 {
		return false
	}
	normT := canonicalAliases(Normalize(rawTitle))
	padded := " " + normT + " "
	candFields := strings.Fields(normT)

	for _, t := range accessoryTerms {
		if hasAccessoryTerm(padded, t) && !qAcc {
			return false
		}
	}
	if qAcc {
		foundAcc := false
		for _, t := range accessoryTerms {
			if hasAccessoryTerm(padded, t) {
				foundAcc = true
				break
			}
		}
		if !foundAcc {
			return false
		}
	}
	for _, t := range refurbTerms {
		if hasWord(padded, t) && !qRefurb {
			return false
		}
	}

	if qAudience != "" {
		candAud := detectAudience(rawTitle)
		if candAud != "" && candAud != qAudience {
			return false
		}
	}

	for i := 0; i < len(qTokens); i++ {
		tok := qTokens[i]
		if tokenMatchesCandidate(padded, candFields, tok) {
			continue
		}
		// Allow "6 inch" in query to match "6 Premium" when the preceding numeric token already matched.
		if (tok == "inch" || tok == "inches") && i > 0 {
			if _, err := strconv.ParseFloat(qTokens[i-1], 64); err == nil {
				continue
			}
		}
		// Match two adjacent query tokens glued together in the title (e.g. "one blade" -> "oneblade").
		if i+1 < len(qTokens) && hasWord(padded, tok+qTokens[i+1]) {
			i++
			continue
		}
		return false
	}

	// If query explicitly asks for a color (e.g., Black), reject listings that ONLY name a contradictory color.
	if len(qColors) > 0 {
		candColors := extractColors(normT)
		if len(candColors) > 0 {
			overlap := false
			for c := range qColors {
				if candColors[c] {
					overlap = true
					break
				}
			}
			if !overlap {
				return false
			}
		}
	}
	return true
}

// damerauLevenshtein computes Optimal String Alignment distance between two ASCII strings.
func damerauLevenshtein(a, b string) int {
	la, lb := len(a), len(b)
	if la == 0 {
		return lb
	}
	if lb == 0 {
		return la
	}
	d := make([][]int, la+1)
	for i := range d {
		d[i] = make([]int, lb+1)
		d[i][0] = i
	}
	for j := 0; j <= lb; j++ {
		d[0][j] = j
	}
	for i := 1; i <= la; i++ {
		for j := 1; j <= lb; j++ {
			cost := 0
			if a[i-1] != b[j-1] {
				cost = 1
			}
			del := d[i-1][j] + 1
			ins := d[i][j-1] + 1
			sub := d[i-1][j-1] + cost
			m := del
			if ins < m {
				m = ins
			}
			if sub < m {
				m = sub
			}
			if i > 1 && j > 1 && a[i-1] == b[j-2] && a[i-2] == b[j-1] {
				trans := d[i-2][j-2] + cost
				if trans < m {
					m = trans
				}
			}
			d[i][j] = m
		}
	}
	return d[la][lb]
}

func tokenHasDigits(tok string) bool {
	for i := 0; i < len(tok); i++ {
		if tok[i] >= '0' && tok[i] <= '9' {
			return true
		}
	}
	return false
}

func maxFuzzyDist(tok string) int {
	if tokenHasDigits(tok) || len(tok) <= 3 {
		return 0
	}
	if len(tok) <= 6 {
		return 1
	}
	return 2
}

// recoverTypoQuery runs zero-credit Pass-2 bounded Damerau-Levenshtein typo recovery
// when Pass 1 keeps 0 shopping items. Returns empty string if recovery does not meet confidence thresholds.
func recoverTypoQuery(query string, shopping []serper.ShoppingItem) string {
	qTokens, qColors, qAcc, qRefurb, qCodes := extractDistinctiveTokens(query)
	if len(qTokens) == 0 || len(shopping) == 0 {
		return ""
	}
	qAudience := detectAudience(query)

	type fuzzyMatch struct {
		matchedWords []string // aligned with qTokens
		exactCount   int
		fuzzyCount   int
	}
	var matches []fuzzyMatch

	for _, it := range shopping {
		price, cur, ok := ParsePrice(it.Price)
		if !ok || price <= 0 || (cur != "" && cur != "RON") {
			continue
		}
		if codesConflict(qCodes, it.Title) {
			continue
		}
		normT := canonicalAliases(Normalize(it.Title))
		padded := " " + normT + " "
		candFields := strings.Fields(normT)
		if len(candFields) == 0 {
			continue
		}

		accHit := false
		for _, t := range accessoryTerms {
			if hasAccessoryTerm(padded, t) {
				accHit = true
				break
			}
		}
		if accHit && !qAcc {
			continue
		}
		if qAcc && !accHit {
			continue
		}
		refHit := false
		for _, t := range refurbTerms {
			if hasWord(padded, t) {
				refHit = true
				break
			}
		}
		if refHit && !qRefurb {
			continue
		}
		if qAudience != "" {
			if ca := detectAudience(it.Title); ca != "" && ca != qAudience {
				continue
			}
		}
		if len(qColors) > 0 {
			candColors := extractColors(normT)
			if len(candColors) > 0 {
				overlap := false
				for c := range qColors {
					if candColors[c] {
						overlap = true
						break
					}
				}
				if !overlap {
					continue
				}
			}
		}

		// Preserve raw capitalization from the shopping title where possible.
		rawWords := strings.Fields(it.Title)
		rawByNorm := make(map[string]string, len(rawWords))
		for _, rw := range rawWords {
			nr := Normalize(rw)
			if nr != "" && rawByNorm[nr] == "" {
				rawByNorm[nr] = strings.Trim(rw, ",.;:()[]{}\"'")
			}
		}

		aligned := make([]string, len(qTokens))
		exactCnt := 0
		fuzzyCnt := 0
		failed := false

		for i, qt := range qTokens {
			if tokenMatchesCandidate(padded, candFields, qt) {
				exactCnt++
				if orig, ok := rawByNorm[qt]; ok && orig != "" {
					aligned[i] = orig
				} else {
					aligned[i] = titleCaseWords([]string{qt})
				}
				continue
			}
			lim := maxFuzzyDist(qt)
			if lim == 0 {
				failed = true
				break
			}
			bestCand := ""
			bestDist := lim + 1
			for _, cf := range candFields {
				if tokenHasDigits(cf) || stopAndNoiseWords[cf] {
					continue
				}
				diff := len(cf) - len(qt)
				if diff < 0 {
					diff = -diff
				}
				if diff > lim {
					continue
				}
				d := damerauLevenshtein(qt, cf)
				if d <= lim && d < bestDist {
					bestDist = d
					bestCand = cf
				}
			}
			if bestCand == "" {
				failed = true
				break
			}
			fuzzyCnt++
			if orig, ok := rawByNorm[bestCand]; ok && orig != "" {
				aligned[i] = orig
			} else {
				aligned[i] = titleCaseWords([]string{bestCand})
			}
		}
		if failed || exactCnt == 0 {
			continue
		}
		totalToks := exactCnt + fuzzyCnt
		if totalToks == 0 || float64(exactCnt)/float64(totalToks) < 0.50 {
			continue
		}
		if len(qTokens) == 2 && fuzzyCnt > 1 {
			continue
		}
		matches = append(matches, fuzzyMatch{
			matchedWords: aligned,
			exactCount:   exactCnt,
			fuzzyCount:   fuzzyCnt,
		})
	}

	if len(matches) == 0 {
		return ""
	}
	if len(matches) == 1 {
		total := matches[0].exactCount + matches[0].fuzzyCount
		if total == 0 || float64(matches[0].exactCount)/float64(total) < 0.75 {
			return ""
		}
	}

	// Reconstruct majority-vote CorrectedQuery across matched items (deterministic tie-breaking).
	reconstructed := make([]string, len(qTokens))
	for i := range qTokens {
		counts := make(map[string]int)
		normCounts := make(map[string]int)
		bestFormForNorm := make(map[string]string)
		for _, m := range matches {
			w := m.matchedWords[i]
			nw := strings.ToLower(w)
			normCounts[nw]++
			counts[w]++
			if prev := bestFormForNorm[nw]; prev == "" || counts[w] > counts[prev] || (counts[w] == counts[prev] && w < prev) {
				bestFormForNorm[nw] = w
			}
		}
		bestNorm := ""
		bestVotes := 0
		for nw, v := range normCounts {
			if v > bestVotes || (v == bestVotes && (bestNorm == "" || nw < bestNorm)) {
				bestVotes = v
				bestNorm = nw
			}
		}
		reconstructed[i] = bestFormForNorm[bestNorm]
	}

	// Preserve any color and audience words from original query deterministically.
	outWords := append([]string(nil), reconstructed...)
	sortedColors := make([]string, 0, len(qColors))
	for c := range qColors {
		sortedColors = append(sortedColors, c)
	}
	sort.Strings(sortedColors)
	for _, c := range sortedColors {
		if !hasWord(" "+Normalize(strings.Join(outWords, " "))+" ", c) {
			outWords = append(outWords, titleCaseWords([]string{c}))
		}
	}
	if qAudience != "" {
		normOut := " " + Normalize(strings.Join(outWords, " ")) + " "
		if detectAudience(normOut) == "" {
			// Preserve the exact audience token the user typed when available.
			audWord := qAudience
			for _, w := range strings.Fields(Normalize(query)) {
				if detectAudience(w) == qAudience {
					audWord = w
					break
				}
			}
			outWords = append(outWords, audWord)
		}
	}
	corrected := strings.Join(outWords, " ")
	if strings.EqualFold(Normalize(corrected), Normalize(query)) {
		return ""
	}
	return corrected
}

type modelSignature struct {
	id          string
	displayName string
	isPrimary   bool
}

var broadBrands = map[string]bool{
	"timberland": true, "nike": true, "adidas": true, "salomon": true, "ugg": true,
	"puma": true, "reebok": true, "asics": true, "converse": true, "vans": true,
	"hoka": true, "skechers": true, "dyson": true, "sony": true, "garmin": true,
	"new balance": true, "under armour": true, "north face": true, "the north face": true,
}

var genericTitleNouns = map[string]bool{
	"ghete": true, "gheata": true, "bocanci": true, "bocanc": true, "cizme": true, "pantofi": true,
	"incaltaminte": true, "trappers": true, "trapper": true, "botine": true, "mocasini": true, "papuci": true,
	"adidasi": true, "sneakers": true, "tenisi": true, "sandale": true, "slapi": true,
	"boots": true, "boot": true, "shoes": true, "shoe": true, "footwear": true,
	"piele": true, "leather": true, "nabuc": true, "nubuck": true, "suede": true,
	"waterproof": true, "impermeabili": true, "impermeabile": true, "wp": true,
	"originale": true, "original": true, "originali": true, "nou": true, "new": true,
	"casual": true, "outdoor": true, "trekking": true, "hiking": true, "hiker": true,
	"barbati": true, "femei": true, "dama": true, "doamne": true, "copii": true, "unisex": true,
	"men": true, "mens": true, "women": true, "womens": true, "wmns": true, "kids": true, "kid": true, "gs": true,
	"de": true, "cu": true, "si": true, "la": true, "in": true, "pe": true, "din": true, "pentru": true, "for": true,
	"marime": true, "marimea": true, "size": true, "eu": true, "eur": true, "ro": true,
	"placa": true, "video": true, "telefon": true, "smartphone": true, "aparat": true,
	"crema": true, "pudra": true, "pulbere": true, "solutie": true, "supliment": true,
}

var subtitleCategoryNouns = map[string]bool{
	"ghete": true, "gheata": true, "bocanci": true, "bocanc": true, "cizme": true, "pantofi": true,
	"incaltaminte": true, "trappers": true, "trapper": true, "botine": true, "mocasini": true, "papuci": true,
	"adidasi": true, "sneakers": true, "tenisi": true, "sandale": true, "slapi": true,
	"boots": true, "boot": true, "shoes": true, "shoe": true, "footwear": true,
	"waterproof": true, "impermeabili": true, "impermeabile": true, "wp": true,
	"originale": true, "original": true, "originali": true, "nou": true, "new": true,
	"casual": true, "unisex": true,
	"placa": true, "video": true, "telefon": true, "smartphone": true, "aparat": true,
	"crema": true, "pudra": true, "pulbere": true, "solutie": true, "supliment": true,
}

var brandCapitalization = map[string]string{
	"gymbeam": "GymBeam", "iphone": "iPhone", "emag": "eMAG", "ugg": "UGG",
	"asics": "ASICS", "drmax": "Dr.Max", "tn": "TN", "se": "SE", "og": "OG", "gs": "GS",
	"rx": "RX", "xt": "XT", "rtx": "RTX", "gtx": "GTX", "ti": "Ti", "amd": "AMD",
}

func stripTripleColorWords(fields []string) []string {
	out := make([]string, 0, len(fields))
	for i := 0; i < len(fields); i++ {
		if fields[i] == "triple" && i+1 < len(fields) && (fields[i+1] == "black" || fields[i+1] == "white") {
			i++
			continue
		}
		if _, isCol := colorWords[fields[i]]; isCol {
			continue
		}
		out = append(out, fields[i])
	}
	return out
}

func isBroadBrandQuery(query string) (bool, map[string]bool) {
	normQ := canonicalAliases(Normalize(query))
	fields := strings.Fields(normQ)
	if len(fields) == 0 || len(fields) > 3 {
		return false, nil
	}
	stripped := stripTripleColorWords(fields)
	core := make([]string, 0, len(stripped))
	for _, f := range stripped {
		core = append(core, singularizeToken(f))
	}
	joined := strings.Join(core, " ")
	if !broadBrands[joined] {
		return false, nil
	}
	skip := make(map[string]bool, len(core)+2)
	for _, c := range core {
		skip[c] = true
		skip[c+"s"] = true
	}
	return true, skip
}

func extractBroadModelStem(rawTitle string, brandWords map[string]bool, isFootwear bool) []string {
	normT := canonicalAliases(Normalize(rawTitle))
	fields := stripTripleColorWords(strings.Fields(normT))
	var stem []string
	for _, w := range fields {
		if brandWords[w] || genericTitleNouns[w] {
			continue
		}
		if isFootwear {
			// Skip shoe sizes (35..50 incl .5) and single-letter size tokens
			if f, err := strconv.ParseFloat(w, 64); err == nil && f >= 35 && f <= 50 {
				continue
			}
			if w == "s" || w == "m" || w == "l" || w == "xl" || w == "xxl" {
				continue
			}
		}
		stem = append(stem, w)
		// Keep 3 tokens when starting with a number ("6 inch premium") or classic line ("air max 90"), else 2 ("euro sprint").
		limit := 2
		if len(stem) >= 1 && (stem[0][0] >= '0' && stem[0][0] <= '9' || stem[0] == "air" || stem[0] == "gel") {
			limit = 3
		}
		if len(stem) >= limit {
			break
		}
	}
	if len(stem) >= 2 && stem[0] == "6" && stem[1] == "premium" {
		return []string{"6", "inch", "premium"}
	}
	return stem
}

func titleCaseWords(words []string) string {
	out := make([]string, 0, len(words))
	for _, w := range words {
		if w == "" {
			continue
		}
		if capName, ok := brandCapitalization[w]; ok {
			out = append(out, capName)
			continue
		}
		out = append(out, strings.ToUpper(w[:1])+w[1:])
	}
	return strings.Join(out, " ")
}

func isReflexiveRomanianSE(rawTitle, normT string) bool {
	if rawTitle != strings.ToLower(rawTitle) {
		// Mixed-case titles write the model tier as uppercase "SE" (e.g. "iPhone SE", "Air Max Plus SE").
		if !upperSERe.MatchString(rawTitle) {
			return true
		}
	}
	fields := strings.Fields(normT)
	for i, w := range fields {
		if w == "se" && i+1 < len(fields) && roReflexiveVerbs[fields[i+1]] {
			return true
		}
	}
	return false
}

func hasStandaloneRomanV(normT string) bool {
	fields := strings.Fields(normT)
	for i, w := range fields {
		if w != "v" {
			continue
		}
		if i > 0 {
			if _, err := strconv.ParseFloat(fields[i-1], 64); err == nil {
				continue
			}
		}
		return true
	}
	return false
}

func startsWithAlphabeticNonUnit(s string) bool {
	fields := strings.Fields(Normalize(s))
	if len(fields) == 0 {
		return false
	}
	first := fields[0]
	if first[0] < 'a' || first[0] > 'z' {
		return false
	}
	switch first {
	case "g", "kg", "ml", "l", "gb", "tb", "mb", "cm", "mm", "m", "inch", "inches", "caps", "tab", "tabs", "buc", "db":
		return false
	}
	return true
}

func classifyModel(rawTitle, query string, pack packInfo, footwear bool) modelSignature {
	normQ := canonicalAliases(Normalize(query))
	pQ := " " + normQ + " "
	normT := canonicalAliases(Normalize(rawTitle))
	pT := " " + normT + " "

	baseName := buildBaseLabel(query)

	if pack.isMultipack {
		return modelSignature{
			id:          "pack:" + pack.label,
			displayName: baseName + " (" + pack.label + ")",
			isPrimary:   false,
		}
	}

	if broad, brandWords := isBroadBrandQuery(query); broad {
		if stem := extractBroadModelStem(rawTitle, brandWords, isFootwearContext(query)); len(stem) > 0 {
			return modelSignature{
				id:          "brand:" + strings.Join(stem, "-"),
				displayName: baseName + " " + titleCaseWords(stem),
				isPrimary:   false,
			}
		}
	}

	var extras []string
	// Collab check ONLY in footwear vertical and when both sides start with alphabetic non-unit words.
	rawLow := strings.ToLower(rawTitle)
	if footwear {
		if idx := strings.Index(rawLow, " x "); idx > 0 && !strings.Contains(strings.ToLower(query), " x ") {
			leftRaw := strings.TrimSpace(rawTitle[:idx])
			rightRaw := strings.TrimSpace(rawTitle[idx+3:])
			if startsWithAlphabeticNonUnit(leftRaw) && startsWithAlphabeticNonUnit(rightRaw) {
				leftWords := strings.Fields(leftRaw)
				for len(leftWords) > 1 {
					last := strings.ToLower(strings.Trim(leftWords[len(leftWords)-1], "'.,"))
					if last == "men's" || last == "mens" || last == "women's" || last == "womens" || last == "kids" || last == "barbati" || last == "femei" {
						leftWords = leftWords[:len(leftWords)-1]
					} else {
						break
					}
				}
				partner := strings.Join(leftWords, " ")
				normPartner := Normalize(partner)
				if normPartner == "nike" || normPartner == "adidas" || (normPartner != "" && hasWord(pQ, normPartner)) {
					rWords := strings.Fields(rightRaw)
					if len(rWords) > 0 && !hasWord(pQ, Normalize(rWords[0])) {
						partner = rWords[0]
					} else {
						partner = ""
					}
				}
				normPartner = Normalize(partner)
				if normPartner != "" {
					if normPartner == "supreme" {
						return modelSignature{
							id:          "sub:supreme",
							displayName: baseName + " Supreme",
							isPrimary:   false,
						}
					}
					return modelSignature{
						id:          "collab:" + strings.ReplaceAll(normPartner, " ", "-"),
						displayName: strings.TrimSpace(partner) + " × " + baseName,
						isPrimary:   false,
					}
				}
			}
		}
	}

	// Roman numerals (II, III, IV, V, VI, VII, VIII)
	for _, rn := range []string{"ii", "iii", "iv", "v", "vi", "vii", "viii"} {
		if rn == "v" {
			if hasStandaloneRomanV(normT) && !hasStandaloneRomanV(normQ) {
				extras = append(extras, "V")
			}
			continue
		}
		if hasWord(pT, rn) && !hasWord(pQ, rn) {
			extras = append(extras, strings.ToUpper(rn))
		}
	}

	// Mask multi-word Air Max phrase before checking standalone "max".
	maskedPT := strings.ReplaceAll(pT, " air max ", " ")

	// Edition / silhouette / tier modifiers not present in query (longest multi-word spans first, masked on match).
	subModifiers := []struct {
		token string
		label string
	}{
		{"pro max", "Pro Max"},
		{"drift", "Drift"},
		{"utility", "Utility"},
		{"terrascape", "Terrascape"},
		{"se", "SE"},
		{"og", "OG"},
		{"low", "Low"},
		{"mid", "Mid"},
		{"high", "High"},
		{"gtx", "GTX"},
		{"pro", "Pro"},
		{"ultra", "Ultra"},
		{"max", "Max"},
		{"mini", "Mini"},
		{"lite", "Lite"},
		{"ti", "Ti"},
		{"super", "Super"},
		{"supreme", "Supreme"},
		{"shot", "Shot"},
		{"caps", "Caps"},
		{"tabs", "Tabs"},
	}
	for _, mod := range subModifiers {
		if mod.token == "se" && !hasWord(pQ, "se") && isReflexiveRomanianSE(rawTitle, normT) {
			continue
		}
		needle := " " + mod.token + " "
		if !strings.Contains(maskedPT, needle) {
			continue
		}
		maskedPT = strings.ReplaceAll(maskedPT, needle, " ")
		if strings.Contains(pQ, needle) {
			continue
		}
		if mod.token == "pro max" && hasWord(pQ, "pro") {
			extras = append(extras, "Max")
			continue
		}
		extras = append(extras, mod.label)
	}

	if len(extras) == 0 {
		return modelSignature{
			id:          "primary",
			displayName: baseName,
			isPrimary:   true,
		}
	}

	sort.Strings(extras)
	return modelSignature{
		id:          "sub:" + strings.ToLower(strings.Join(extras, "+")),
		displayName: baseName + " " + strings.Join(extras, " "),
		isPrimary:   false,
	}
}

func buildBaseLabel(query string) string {
	words := stripTripleColorWords(strings.Fields(canonicalAliases(Normalize(query))))
	out := make([]string, 0, len(words))
	for _, w := range words {
		if w == "g" || w == "kg" || w == "ml" || w == "l" {
			continue
		}
		if len(words) == 1 {
			w = singularizeToken(w)
		}
		if capName, ok := brandCapitalization[w]; ok {
			out = append(out, capName)
			continue
		}
		out = append(out, strings.ToUpper(w[:1])+w[1:])
	}
	if len(out) == 0 {
		return strings.TrimSpace(query)
	}
	return strings.Join(out, " ")
}

func isIgnoredOrganicURL(rawURL string) bool {
	u, err := url.Parse(rawURL)
	if err != nil {
		return true
	}
	host := strings.ToLower(strings.TrimPrefix(u.Hostname(), "www."))
	for _, ig := range ignoredOrganicHosts {
		if host == ig || strings.HasSuffix(host, "."+ig) {
			return true
		}
	}
	for _, tld := range foreignTLDs {
		if strings.HasSuffix(host, tld) {
			return true
		}
	}
	pathLow := strings.ToLower(u.Path)
	rawLow := strings.ToLower(rawURL)
	if strings.Contains(rawLow, "review-page=") {
		return true
	}
	pWithSlash := strings.TrimSuffix(pathLow, "/") + "/"
	for _, pat := range []string{
		"/filtre/", "/cauta/", "/producator/", "/promo/",
		"/branduri/", "/brands/", "/categorie/", "/category/",
		"/cautare/", "/search/",
	} {
		if strings.Contains(pWithSlash, pat) {
			return true
		}
	}
	// Reject obvious top-level store category pages with no product slug/id (e.g., gymbeam.ro/anabolizanti-si-stimulente).
	if host == "gymbeam.ro" && !strings.HasSuffix(pathLow, ".html") {
		return true
	}
	return false
}

func conciseSearchQuery(title string) string {
	fields := strings.Fields(Normalize(title))
	if len(fields) == 0 {
		return ""
	}
	seen := make(map[string]bool, len(fields))
	filtered := make([]string, 0, len(fields))
	for _, f := range fields {
		if seen[f] {
			continue
		}
		if stopAndNoiseWords[f] || subtitleCategoryNouns[f] {
			continue
		}
		seen[f] = true
		filtered = append(filtered, f)
	}
	if len(filtered) < 3 {
		filtered = filtered[:0]
		seen = make(map[string]bool, len(fields))
		for _, f := range fields {
			if !seen[f] {
				seen[f] = true
				filtered = append(filtered, f)
			}
		}
	}
	if len(filtered) > 7 {
		filtered = filtered[:7]
	}
	return strings.Join(filtered, " ")
}

func extractDomainFromSource(sourceName string) string {
	s := strings.ToLower(strings.TrimSpace(sourceName))
	s = strings.TrimPrefix(s, "www.")
	if s == "" || strings.ContainsAny(s, " /\\") || !strings.Contains(s, ".") {
		return ""
	}
	parts := strings.Split(s, ".")
	tld := parts[len(parts)-1]
	if len(tld) < 2 || len(tld) > 6 {
		return ""
	}
	return s
}

func isDeadGoogleLink(u *url.URL, rawLower string) bool {
	h := strings.ToLower(u.Hostname())
	if h != "google.com" && !strings.HasSuffix(h, ".google.com") {
		return false
	}
	pLow := strings.ToLower(u.Path)
	return strings.Contains(rawLower, "ibp=oshop") ||
		strings.Contains(pLow, "/shopping/product/") ||
		pLow == "/search" || pLow == "/url"
}

func resolveLink(rawLink, sourceName, title string, rule *cost.StoreRule) (finalURL string, linkType string) {
	trimmed := strings.TrimSpace(rawLink)
	if trimmed != "" {
		if u, err := url.Parse(trimmed); err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" {
			if !isDeadGoogleLink(u, strings.ToLower(trimmed)) {
				return trimmed, "store"
			}
		}
	}
	cq := conciseSearchQuery(title)
	if cq == "" {
		cq = strings.TrimSpace(title)
	}
	if rule != nil && rule.SearchURLTemplate != "" {
		tmpl := rule.SearchURLTemplate
		qIdx := strings.Index(tmpl, "?")
		phIdx := strings.Index(tmpl, "{query}")
		escaped := url.QueryEscape(cq)
		if phIdx >= 0 && (qIdx == -1 || phIdx < qIdx) {
			escaped = url.PathEscape(cq)
		}
		return strings.ReplaceAll(tmpl, "{query}", escaped), "search"
	}
	dom := ""
	if rule != nil && len(rule.Domains) > 0 {
		dom = strings.ToLower(strings.TrimSpace(rule.Domains[0]))
	} else {
		dom = extractDomainFromSource(sourceName)
	}
	if dom != "" {
		return "https://www.google.com/search?q=site:" + url.QueryEscape(dom) + "+" + url.QueryEscape(cq), "search"
	}
	q := strings.TrimSpace(sourceName + " " + cq)
	return "https://www.google.com/search?q=" + url.QueryEscape(q), "search"
}

func domainOf(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
}

func organicDomainMatchesStore(orgHost string, storeName string, rule *cost.StoreRule) bool {
	if orgHost == "" {
		return false
	}
	if rule != nil {
		for _, d := range rule.Domains {
			dl := strings.ToLower(d)
			if orgHost == dl || strings.HasSuffix(orgHost, "."+dl) {
				return true
			}
		}
	}
	sn := strings.ToLower(strings.TrimSpace(storeName))
	if sn == orgHost {
		return true
	}
	if len(sn) >= 4 {
		trimmedSN := strings.TrimSuffix(sn, ".ro")
		if strings.Contains(sn, orgHost) || (len(trimmedSN) >= 4 && strings.Contains(orgHost, trimmedSN)) {
			return true
		}
	}
	baseHost := strings.Split(orgHost, ".")[0]
	cleanStore := strings.NewReplacer(" ", "", "-", "", ".", "").Replace(sn)
	return len(baseHost) >= 4 && len(cleanStore) >= 4 && strings.Contains(cleanStore, baseHost)
}

var specBoilerplateTokens = map[string]bool{
	"amd": true, "radeon": true, "rx": true, "nvidia": true, "geforce": true, "rtx": true, "gtx": true,
	"intel": true, "arc": true, "gddr6": true, "gddr6x": true, "gddr7": true, "gddr5": true,
	"ddr4": true, "ddr5": true, "bit": true, "pcie": true, "pci": true, "hdmi": true,
	"displayport": true, "rgb": true, "argb": true, "5g": true, "4g": true, "wifi": true,
	"bluetooth": true, "nfc": true, "usb": true, "oled": true, "amoled": true, "ips": true,
	"led": true, "hdr": true, "ghz": true, "mhz": true, "watt": true, "watts": true,
	"gb": true, "tb": true, "mb": true, "256": true, "192": true, "128": true,
}

func nonQueryDistinctiveTokens(title string, qTokens []string) []string {
	qSet := make(map[string]bool, len(qTokens)*2)
	for _, qt := range qTokens {
		qSet[qt] = true
		qSet[singularizeToken(qt)] = true
	}
	normT := canonicalAliases(Normalize(cleanOrganicTitle(title)))
	seen := make(map[string]bool)
	var out []string
	for _, w := range strings.Fields(normT) {
		if qSet[w] || qSet[singularizeToken(w)] {
			continue
		}
		if stopAndNoiseWords[w] || subtitleCategoryNouns[w] || specBoilerplateTokens[w] {
			continue
		}
		if w == "g" || w == "kg" || w == "ml" || w == "l" {
			continue
		}
		if !seen[w] {
			seen[w] = true
			out = append(out, w)
		}
	}
	return out
}

func organicSKUMatchScore(orgTitle, offerTitle string, qTokens []string) (float64, bool) {
	// Reject audience mismatch (e.g. kids vs adult or men vs women).
	orgAud := detectAudience(cleanOrganicTitle(orgTitle))
	offAud := detectAudience(offerTitle)
	if (orgAud == "kids") != (offAud == "kids") {
		return 0, false
	}
	if orgAud != "" && offAud != "" && orgAud != offAud {
		return 0, false
	}

	// Reject contradictory explicit colors.
	orgCols := extractColors(Normalize(orgTitle))
	offCols := extractColors(Normalize(offerTitle))
	if len(orgCols) > 0 && len(offCols) > 0 {
		overlap := false
		for c := range orgCols {
			if offCols[c] {
				overlap = true
				break
			}
		}
		if !overlap {
			return 0, false
		}
	}

	orgNonQ := nonQueryDistinctiveTokens(orgTitle, qTokens)
	offNonQ := nonQueryDistinctiveTokens(offerTitle, qTokens)

	if len(orgNonQ) == 0 && len(offNonQ) == 0 {
		return 1.0, true
	}
	if len(orgNonQ) == 0 && len(offNonQ) <= 2 {
		return 0.75, true
	}
	if len(offNonQ) == 0 && len(orgNonQ) <= 2 {
		return 0.75, true
	}
	if len(orgNonQ) == 0 || len(offNonQ) == 0 {
		return 0, false
	}

	orgSet := make(map[string]bool, len(orgNonQ)*2)
	for _, w := range orgNonQ {
		orgSet[w] = true
		orgSet[singularizeToken(w)] = true
	}
	matched := 0
	for _, w := range offNonQ {
		if orgSet[w] || orgSet[singularizeToken(w)] {
			matched++
		}
	}
	denom := len(offNonQ)
	if len(orgNonQ) > denom {
		denom = len(orgNonQ)
	}
	ratio := float64(matched) / float64(denom)
	return ratio, ratio >= 0.60
}

func parseDeliveryFee(raw string) (*float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return nil, false
	}
	segments := strings.FieldsFunc(s, func(r rune) bool {
		return r == '·' || r == '|' || r == ';'
	})
	if len(segments) == 0 {
		segments = []string{s}
	}
	nonDeliveryWords := []string{
		"retur", "return", "ridicare", "pickup", "magazin", "store",
		"easybox", "fanbox", "locker", "genius", "abonament",
		"de la", "peste", "over", "above", "minim", "comenzi", "from",
	}
	for _, seg := range segments {
		seg = strings.TrimSpace(seg)
		if seg == "" {
			continue
		}
		low := Normalize(seg)
		padded := " " + low + " "
		disqualified := false
		for _, bad := range nonDeliveryWords {
			if strings.Contains(padded, " "+bad+" ") {
				disqualified = true
				break
			}
		}
		if disqualified {
			continue
		}
		if fee, cur, ok := ParsePrice(seg); ok && (cur == "" || cur == "RON") && fee > 0 && fee < 500 {
			f := cost.Round2(fee)
			return &f, true
		}
		if strings.Contains(low, "livrare gratuit") ||
			strings.Contains(low, "transport gratuit") ||
			strings.Contains(low, "free delivery") ||
			strings.Contains(low, "free shipping") ||
			low == "gratuit" || low == "free" {
			zero := 0.0
			return &zero, true
		}
	}
	return nil, false
}

func isPlaceholderImageURL(rawURL string) bool {
	if rawURL == "" {
		return false
	}
	low := strings.ToLower(rawURL)
	if u, err := url.Parse(low); err == nil {
		if strings.HasSuffix(u.Path, ".svg") {
			return true
		}
	}
	for _, bad := range []string{
		"logo", "favicon", "placeholder", "default-share", "og-default", "sprite",
		"android-icon", "apple-touch-icon", "touch-icon", "site-icon",
		"fara-poza", "fara_poza", "farapoza",
		"produs-nou", "produs_nou",
		"no-image", "no_image", "noimage",
		"nophoto", "no-photo", "no_photo",
		"no-img", "noimg",
		"indisponibil", "coming-soon", "missing", "not-found",
		"default-product", "default_product", "blank", "dummy",
	} {
		if strings.Contains(low, bad) {
			return true
		}
	}
	return false
}

func buildOfferSubtitle(o cost.Offer, groupDisplayName string) string {
	cleaned := cleanOrganicTitle(o.Title)
	if cleaned == "" {
		return ""
	}
	skip := make(map[string]bool)
	for _, w := range strings.Fields(canonicalAliases(Normalize(groupDisplayName))) {
		skip[w] = true
		skip[singularizeToken(w)] = true
	}
	for _, w := range strings.Fields(Normalize(o.StoreName)) {
		skip[w] = true
	}
	for _, sz := range o.Sizes {
		skip[strings.ToLower(sz)] = true
	}

	cleaned = decimalCommaRe.ReplaceAllString(cleaned, "$1.$2")
	rawTokens := strings.FieldsFunc(cleaned, func(r rune) bool {
		return unicode.IsSpace(r) || r == ',' || r == '|' || r == '(' || r == ')' || r == '[' || r == ']' || r == '/'
	})

	type subTok struct {
		display string
		norm    string
		isChip  bool
	}
	var kept []subTok
	seen := make(map[string]bool)
	for _, raw := range rawTokens {
		raw = strings.Trim(raw, "-–—•:;\"'")
		if raw == "" {
			continue
		}
		nw := Normalize(raw)
		if nw == "" || seen[nw] {
			continue
		}
		// Multi-token normalized form (e.g. "16GB" -> "16 gb"): check if ALL sub-parts are skipped.
		subWords := strings.Fields(nw)
		allSkipped := true
		for _, sw := range subWords {
			if !skip[sw] && !skip[singularizeToken(sw)] && !stopAndNoiseWords[sw] && !subtitleCategoryNouns[sw] {
				allSkipped = false
				break
			}
		}
		if allSkipped {
			continue
		}
		if len(subWords) == 1 {
			w := subWords[0]
			if f, err := strconv.ParseFloat(w, 64); err == nil && f >= 35 && f <= 50 && len(o.Sizes) > 0 {
				continue
			}
		}
		seen[nw] = true
		isChip := nw == "amd" || nw == "radeon" || nw == "nvidia" || nw == "geforce"
		kept = append(kept, subTok{display: raw, norm: nw, isChip: isChip})
	}

	// Drop redundant chipset brand words ("AMD", "Radeon") if > 3 distinctive tokens exist.
	nonChipCount := 0
	for _, k := range kept {
		if !k.isChip {
			nonChipCount++
		}
	}
	var final []string
	for _, k := range kept {
		if k.isChip && nonChipCount >= 3 {
			continue
		}
		final = append(final, k.display)
		if len(final) >= 4 {
			// Allow a 5th token if the 4th is a bare unit number like "400" followed by "ml".
			if len(final) == 4 && tokenHasDigits(k.norm) {
				continue
			}
			break
		}
	}
	if len(final) > 5 {
		final = final[:5]
	}
	return strings.Join(final, " ")
}

func quarantinePriceOutliers(g *cost.ProductGroup) {
	var inStockPrices []float64
	for _, o := range g.Offers {
		if o.InStock == nil || *o.InStock {
			inStockPrices = append(inStockPrices, o.ItemPrice)
		}
	}
	if len(inStockPrices) < 4 {
		return
	}
	sort.Float64s(inStockPrices)
	n := len(inStockPrices)
	var median float64
	if n%2 == 1 {
		median = inStockPrices[n/2]
	} else {
		median = (inStockPrices[n/2-1] + inStockPrices[n/2]) / 2.0
	}
	if median <= 0 {
		return
	}
	lowCut := 0.42 * median
	highCut := 2.2 * median

	clean := make([]cost.Offer, 0, len(g.Offers))
	for _, o := range g.Offers {
		if o.ItemPrice < lowCut || o.ItemPrice > highCut {
			o.IsOutlier = true
			g.Outliers = append(g.Outliers, o)
		} else {
			clean = append(clean, o)
		}
	}
	g.Offers = clean
}

// BuildSearchResult filters noise, clusters sub-models, merges/enriches organic RO PDPs,
// dedupes/groups sizes, quarantines price-cliff outliers, and prices all offers with cost.Catalog.
func BuildSearchResult(
	ctx context.Context,
	query string,
	raw *serper.RawRO,
	catalog *cost.Catalog,
	enricher *enrich.Fetcher,
	prefs store.Prefs,
	cacheHit bool,
) *cost.SearchResult {
	effectiveQuery := query
	correctedQuery := ""

	qTokens, qColors, qAcc, qRefurb, qCodes := extractDistinctiveTokens(effectiveQuery)
	qAudience := detectAudience(effectiveQuery)
	footwear := isFootwearContext(effectiveQuery)

	type rawCand struct {
		sig   modelSignature
		offer cost.Offer
		rule  *cost.StoreRule
	}

	buildShoppingKept := func(activeQuery string) ([]rawCand, map[string]int, int) {
		qt, qc, qa, qr, qcd := extractDistinctiveTokens(activeQuery)
		qAud := detectAudience(activeQuery)
		fw := isFootwearContext(activeQuery)

		var out []rawCand
		posMap := make(map[string]int, len(raw.Shopping))
		hid := 0
		exactSeen := make(map[string]bool)

		for idx, it := range raw.Shopping {
			price, cur, ok := ParsePrice(it.Price)
			if !ok || (cur != "" && cur != "RON") {
				hid++
				continue
			}
			if !matchesQueryTokens(it.Title, qt, qc, qa, qr, qAud) || codesConflict(qcd, it.Title) {
				hid++
				continue
			}

			rule := catalog.ResolveRO(it.Source, it.Link)
			urlStr, linkType := resolveLink(it.Link, it.Source, it.Title, rule)
			storeID := ""
			dom := domainOf(urlStr)
			if linkType == "google" || linkType == "search" {
				dom = ""
			}
			if rule != nil {
				storeID = rule.ID
				if dom == "" && len(rule.Domains) > 0 {
					dom = rule.Domains[0]
				}
			}

			audience := detectAudience(it.Title)
			size := extractSize(it.Title, fw)
			pack := extractPackInfo(it.Title, price)
			color := extractPrimaryColor(it.Title)
			sig := classifyModel(it.Title, activeQuery, pack, fw)

			storeNorm := strings.ToLower(strings.TrimSpace(it.Source))
			if rule != nil {
				storeNorm = rule.ID
			}
			cloneKey := fmt.Sprintf("%s|%s|%.2f|%s", storeNorm, Normalize(it.Title), price, size)
			if exactSeen[cloneKey] {
				continue
			}
			exactSeen[cloneKey] = true

			var sizes []string
			if size != "" {
				sizes = []string{size}
			}
			imgURL := strings.TrimSpace(it.ImageURL)
			if isPlaceholderImageURL(imgURL) {
				imgURL = ""
			}

			offerID := fmt.Sprintf("s-%d", idx)
			posMap[offerID] = it.Position

			off := cost.Offer{
				ID:             offerID,
				StoreID:        storeID,
				StoreName:      strings.TrimSpace(it.Source),
				Domain:         dom,
				Title:          strings.TrimSpace(it.Title),
				Color:          color,
				PackLabel:      pack.label,
				URL:            urlStr,
				LinkType:       linkType,
				ImageURL:       imgURL,
				ItemPrice:      cost.Round2(price),
				Currency:       "RON",
				UnitPriceLabel: pack.unitPrice,
				UnitPriceVal:   pack.unitPriceVal,
				Audience:       audience,
				Sizes:          sizes,
				VariantNote:    pack.label,
				Source:         "shopping",
			}
			if feePtr, feeOK := parseDeliveryFee(it.Delivery); feeOK {
				off.ShippingKnown = true
				off.ShippingFee = feePtr
			}

			out = append(out, rawCand{
				sig:   sig,
				offer: off,
				rule:  rule,
			})
		}
		return out, posMap, hid
	}

	kept, posByOfferID, hidden := buildShoppingKept(effectiveQuery)

	// Zero-credit Pass-2 Typo Recovery ONLY when Pass 1 kept 0 shopping items and raw.Shopping is non-empty.
	if len(kept) == 0 && len(raw.Shopping) > 0 {
		if recovered := recoverTypoQuery(query, raw.Shopping); recovered != "" {
			correctedQuery = recovered
			effectiveQuery = recovered
			qTokens, qColors, qAcc, qRefurb, qCodes = extractDistinctiveTokens(effectiveQuery)
			qAudience = detectAudience(effectiveQuery)
			footwear = isFootwearContext(effectiveQuery)
			kept, posByOfferID, hidden = buildShoppingKept(effectiveQuery)
		}
	}

	// Process organic RO PDPs: 1-to-1 SKU matching (no blind per-host lock before PDP & SKU checks),
	// enrich unpriced PDPs via JSON-LD, fetch high-res hero images from upgraded PDPs.
	type orgCandidate struct {
		host     string
		title    string
		url      string
		audience string
		isPDP    bool
		upgraded bool
	}
	type pdpHeroCand struct {
		sigID     string
		audience  string
		packLabel string
		title     string
		imageURL  string
	}

	var orgCands []orgCandidate
	seenOrgURLs := make(map[string]bool)
	for _, o := range raw.Organic {
		if o.Link == "" || seenOrgURLs[o.Link] || isIgnoredOrganicURL(o.Link) {
			continue
		}
		host := domainOf(o.Link)
		if host == "" {
			continue
		}
		cleanTitle := cleanOrganicTitle(o.Title)
		matchText := cleanTitle + " " + strings.ReplaceAll(o.Link, "-", " ")
		if !matchesQueryTokens(matchText, qTokens, qColors, qAcc, qRefurb, qAudience) || codesConflict(qCodes, cleanTitle) {
			continue
		}
		seenOrgURLs[o.Link] = true
		orgCands = append(orgCands, orgCandidate{
			host:     host,
			title:    strings.TrimSpace(o.Title),
			url:      o.Link,
			audience: detectAudience(cleanTitle),
			isPDP:    isLikelyPDPURL(o.Link),
		})
	}

	// 1-to-1 SKU upgrade: match shopping offers against organic PDPs greedily by highest score,
	// enforcing 1-to-1 assignment per distinct SKU (size variants of the same SKU may share the PDP).
	offerSKUKey := func(rc rawCand) string {
		sk := strings.ToLower(rc.offer.StoreID)
		if sk == "" {
			sk = strings.ToLower(rc.offer.StoreName)
		}
		nonQ := nonQueryDistinctiveTokens(rc.offer.Title, qTokens)
		return fmt.Sprintf("%s|%s|%s|%s|%s|%s",
			sk, rc.sig.id, rc.offer.Audience, rc.offer.Color, rc.offer.PackLabel, strings.Join(nonQ, "+"))
	}
	type upgradePair struct {
		keptIdx int
		orgIdx  int
		skuKey  string
		score   float64
	}
	var pairs []upgradePair
	for i := range kept {
		if kept[i].offer.LinkType == "store" {
			continue
		}
		rule := kept[i].rule
		if rule == nil {
			rule = catalog.ResolveRO(kept[i].offer.StoreName, "")
		}
		sk := offerSKUKey(kept[i])
		for oi := range orgCands {
			oc := &orgCands[oi]
			if !oc.isPDP || !organicDomainMatchesStore(oc.host, kept[i].offer.StoreName, rule) {
				continue
			}
			score, ok := organicSKUMatchScore(oc.title, kept[i].offer.Title, qTokens)
			if ok {
				pairs = append(pairs, upgradePair{keptIdx: i, orgIdx: oi, skuKey: sk, score: score})
			}
		}
	}
	sort.SliceStable(pairs, func(i, j int) bool {
		if pairs[i].score != pairs[j].score {
			return pairs[i].score > pairs[j].score
		}
		return pairs[i].keptIdx < pairs[j].keptIdx
	})
	orgAssignedSKU := make(map[int]string)
	keptUpgraded := make(map[int]bool)
	for _, p := range pairs {
		if keptUpgraded[p.keptIdx] {
			continue
		}
		if prevSKU, used := orgAssignedSKU[p.orgIdx]; used && prevSKU != p.skuKey {
			continue
		}
		oc := &orgCands[p.orgIdx]
		kept[p.keptIdx].offer.URL = oc.url
		kept[p.keptIdx].offer.LinkType = "store"
		kept[p.keptIdx].offer.Domain = oc.host
		oc.upgraded = true
		orgAssignedSKU[p.orgIdx] = p.skuKey
		keptUpgraded[p.keptIdx] = true
	}

	var orgToEnrich []orgCandidate
	var upgradedToEnrich []orgCandidate
	seenUnupgradedHosts := make(map[string]bool)
	for _, oc := range orgCands {
		if oc.upgraded {
			upgradedToEnrich = append(upgradedToEnrich, oc)
		} else if !seenUnupgradedHosts[oc.host] {
			seenUnupgradedHosts[oc.host] = true
			orgToEnrich = append(orgToEnrich, oc)
		}
	}

	// Reserve up to 3 slots in EnrichBatch (maxURLs=8) for adult-preferred upgradedToEnrich so orgToEnrich doesn't starve hero images.
	if len(upgradedToEnrich) > 1 {
		sort.SliceStable(upgradedToEnrich, func(i, j int) bool {
			return (upgradedToEnrich[i].audience != "kids") && (upgradedToEnrich[j].audience == "kids")
		})
	}
	if len(upgradedToEnrich) > 3 {
		upgradedToEnrich = upgradedToEnrich[:3]
	}
	maxOrgSlots := 8 - len(upgradedToEnrich)
	if len(orgToEnrich) > maxOrgSlots {
		orgToEnrich = orgToEnrich[:maxOrgSlots]
	}

	var batchURLs []string
	for _, uc := range upgradedToEnrich {
		batchURLs = append(batchURLs, uc.url)
	}
	for _, oc := range orgToEnrich {
		batchURLs = append(batchURLs, oc.url)
	}

	var enriched map[string]*enrich.Result
	if enricher != nil && len(batchURLs) > 0 {
		enriched = enricher.EnrichBatch(ctx, batchURLs, 8)
	}

	var pdpHeroes []pdpHeroCand

	// Upgrade shopping offers with high-res PDP hero images when available.
	for _, uc := range upgradedToEnrich {
		er := enriched[uc.url]
		if er == nil || !isHTTPURL(er.ImageURL) || isPlaceholderImageURL(er.ImageURL) {
			continue
		}
		candTitle := cleanOrganicTitle(uc.title)
		if er.Title != "" {
			candTitle = cleanOrganicTitle(er.Title)
		}
		pack := extractPackInfo(candTitle, er.Price)
		sig := classifyModel(candTitle, effectiveQuery, pack, footwear)
		pdpHeroes = append(pdpHeroes, pdpHeroCand{
			sigID:     sig.id,
			audience:  detectAudience(candTitle),
			packLabel: pack.label,
			title:     candTitle,
			imageURL:  er.ImageURL,
		})
		for i := range kept {
			if kept[i].offer.URL == uc.url {
				kept[i].offer.ImageURL = er.ImageURL
			}
		}
	}

	var unpriced []cost.UnpricedPDP
	for _, oc := range orgToEnrich {
		er := enriched[oc.url]
		rule := catalog.ResolveRO(oc.host, oc.url)
		storeName := oc.host
		storeID := ""
		if rule != nil {
			storeName = rule.Name
			storeID = rule.ID
		}

		candTitle := cleanOrganicTitle(oc.title)
		titleValid := true
		if er != nil && er.Title != "" {
			cleanedER := cleanOrganicTitle(er.Title)
			if !matchesQueryTokens(cleanedER, qTokens, qColors, qAcc, qRefurb, qAudience) || codesConflict(qCodes, cleanedER) {
				titleValid = false
			} else {
				candTitle = cleanedER
			}
		}

		if titleValid && er != nil && isHTTPURL(er.ImageURL) && !isPlaceholderImageURL(er.ImageURL) && (er.Price > 0 || oc.isPDP) {
			pack := extractPackInfo(candTitle, er.Price)
			sig := classifyModel(candTitle, effectiveQuery, pack, footwear)
			pdpHeroes = append(pdpHeroes, pdpHeroCand{
				sigID:     sig.id,
				audience:  detectAudience(candTitle),
				packLabel: pack.label,
				title:     candTitle,
				imageURL:  er.ImageURL,
			})
		}
		if titleValid && er != nil && er.Price > 0 {
			pack := extractPackInfo(candTitle, er.Price)
			sig := classifyModel(candTitle, effectiveQuery, pack, footwear)
			size := extractSize(candTitle, footwear)
			var sizes []string
			if size != "" {
				sizes = []string{size}
			}
			imgURL := strings.TrimSpace(er.ImageURL)
			if isPlaceholderImageURL(imgURL) {
				imgURL = ""
			}
			kept = append(kept, rawCand{
				sig:  sig,
				rule: rule,
				offer: cost.Offer{
					ID:             "e-" + oc.host,
					StoreID:        storeID,
					StoreName:      storeName,
					Domain:         oc.host,
					Title:          candTitle,
					Color:          extractPrimaryColor(candTitle),
					PackLabel:      pack.label,
					URL:            oc.url,
					LinkType:       "store",
					ImageURL:       imgURL,
					ItemPrice:      cost.Round2(er.Price),
					Currency:       "RON",
					UnitPriceLabel: pack.unitPrice,
					UnitPriceVal:   pack.unitPriceVal,
					Audience:       detectAudience(candTitle),
					Sizes:          sizes,
					InStock:        er.InStock,
					VariantNote:    pack.label,
					Source:         "enriched",
				},
			})
		} else if oc.isPDP {
			unpriced = append(unpriced, cost.UnpricedPDP{
				StoreName: storeName,
				Domain:    oc.host,
				Title:     cleanOrganicTitle(oc.title),
				URL:       oc.url,
			})
		}
	}

	keptRules := make([]*cost.StoreRule, 0, len(kept))
	for _, rc := range kept {
		keptRules = append(keptRules, rc.rule)
	}
	vertical := inferVertical(effectiveQuery, keptRules)
	if vertical == "hardware_tech" || vertical == "footwear_apparel" {
		for i := range kept {
			kept[i].offer.PackLabel = ""
			kept[i].offer.UnitPriceLabel = ""
			kept[i].offer.UnitPriceVal = 0
			kept[i].offer.VariantNote = ""
		}
	}

	// Group kept candidates by model signature.
	groupMap := make(map[string]*cost.ProductGroup)
	groupOrder := make([]string, 0)
	for _, rc := range kept {
		g, ok := groupMap[rc.sig.id]
		if !ok {
			g = &cost.ProductGroup{
				ID:          rc.sig.id,
				DisplayName: rc.sig.displayName,
				IsPrimary:   rc.sig.isPrimary,
				Vertical:    vertical,
			}
			groupMap[rc.sig.id] = g
			groupOrder = append(groupOrder, rc.sig.id)
		}
		g.Offers = append(g.Offers, rc.offer)
	}

	// Split kids offers into "<Base> (Kids)" when query does NOT ask for kids,
	// and split distinct PackLabels (e.g., 300 ml vs 400 ml) into separate ProductGroups.
	queryWantsKids := false
	normEffective := " " + canonicalAliases(Normalize(effectiveQuery)) + " "
	for _, k := range []string{"kids", "kid", "gs", "junior", "copii", "copil", "youth", "td", "ps", "baieti", "fete", "fetite"} {
		if hasWord(normEffective, k) {
			queryWantsKids = true
			break
		}
	}
	queryPack := extractPackInfo(effectiveQuery, 0)

	var splitGroups []*cost.ProductGroup
	for _, gid := range groupOrder {
		g := groupMap[gid]

		// 1) Kids split
		var baseGroups []*cost.ProductGroup
		if !queryWantsKids {
			var adultOffers, kidsOffers []cost.Offer
			for _, o := range g.Offers {
				if o.Audience == "kids" {
					kidsOffers = append(kidsOffers, o)
				} else {
					adultOffers = append(adultOffers, o)
				}
			}
			if len(adultOffers) > 0 && len(kidsOffers) > 0 {
				g.Offers = adultOffers
				baseGroups = append(baseGroups, g)
				baseGroups = append(baseGroups, &cost.ProductGroup{
					ID:          g.ID + "|kids",
					DisplayName: g.DisplayName + " (Kids)",
					IsPrimary:   false,
					Vertical:    vertical,
					Offers:      kidsOffers,
				})
			} else if len(adultOffers) == 0 && len(kidsOffers) > 0 {
				g.DisplayName = g.DisplayName + " (Kids)"
				g.IsPrimary = false
				baseGroups = append(baseGroups, g)
			} else {
				baseGroups = append(baseGroups, g)
			}
		} else {
			baseGroups = append(baseGroups, g)
		}

		// 2) Pack-size split (e.g., 300 ml vs 400 ml) when >=2 distinct non-empty PackLabels exist in a non-multipack group.
		for _, bg := range baseGroups {
			if strings.HasPrefix(bg.ID, "pack:") {
				splitGroups = append(splitGroups, bg)
				continue
			}
			packBuckets := make(map[string][]cost.Offer)
			var packOrder []string
			var noPack []cost.Offer
			for _, o := range bg.Offers {
				if o.PackLabel == "" {
					noPack = append(noPack, o)
					continue
				}
				if _, seen := packBuckets[o.PackLabel]; !seen {
					packOrder = append(packOrder, o.PackLabel)
				}
				packBuckets[o.PackLabel] = append(packBuckets[o.PackLabel], o)
			}
			if len(packOrder) >= 2 {
				for _, pl := range packOrder {
					disp := bg.DisplayName
					if !strings.Contains(strings.ToLower(disp), strings.ToLower(pl)) {
						disp = disp + " " + pl
					}
					isPrim := queryPack.label != "" && strings.EqualFold(pl, queryPack.label)
					splitGroups = append(splitGroups, &cost.ProductGroup{
						ID:          bg.ID + "|pack:" + strings.ReplaceAll(pl, " ", ""),
						DisplayName: disp,
						IsPrimary:   isPrim,
						Vertical:    vertical,
						Offers:      packBuckets[pl],
					})
				}
				if len(noPack) > 0 {
					splitGroups = append(splitGroups, &cost.ProductGroup{
						ID:          bg.ID + "|pack:other",
						DisplayName: bg.DisplayName,
						IsPrimary:   false,
						Vertical:    vertical,
						Offers:      noPack,
					})
				}
			} else {
				splitGroups = append(splitGroups, bg)
			}
		}
	}

	products := make([]cost.ProductGroup, 0, len(splitGroups))
	for _, g := range splitGroups {
		for oi := range g.Offers {
			g.Offers[oi].Subtitle = buildOfferSubtitle(g.Offers[oi], g.DisplayName)
		}
		g.Offers = collapseSizeOffers(g.Offers)
		quarantinePriceOutliers(g)
		g.Audiences = collectAudiences(g.Offers)
		g.Sizes = collectSizes(g.Offers)
		g.Colors = collectColors(g.Offers)
		g.Packs = collectPacks(g.Offers)
		products = append(products, *g)
	}

	res := &cost.SearchResult{
		Query:          query,
		CorrectedQuery: correctedQuery,
		CachedAt:       raw.FetchedAt,
		CacheHit:       cacheHit,
		HiddenCount:    hidden,
		Products:       products,
		UnpricedPDPs:   unpriced,
		Prefs:          prefs,
	}
	catalog.Reprice(res, prefs)

	normQ := " " + canonicalAliases(Normalize(effectiveQuery)) + " "
	nicheFinishWords := []string{"patent", "lacuit", "lacuita", "lac", "glitter", "velvet", "catifea", "fur", "blana", "shearling", "platform"}

	prelimScore := func(imgURL, title, audience string, shopPos int) int {
		if !isHTTPURL(imgURL) || isPlaceholderImageURL(imgURL) {
			return -10000
		}
		score := 0
		if audience == "kids" && !queryWantsKids {
			score -= 80
		} else if qAudience != "" && audience == qAudience {
			score += 25
		} else if !queryWantsKids && (audience == "men" || audience == "women") {
			score += 10
		}
		normT := " " + canonicalAliases(Normalize(title)) + " "
		for _, nw := range nicheFinishWords {
			if hasWord(normT, nw) && !hasWord(normQ, nw) {
				score -= 40
			}
		}
		if shopPos > 0 && shopPos <= 20 {
			score += 21 - shopPos
		}
		return score
	}

	pdpHeroMatchesGroup := func(ph pdpHeroCand, g *cost.ProductGroup) bool {
		baseGID := strings.SplitN(g.ID, "|", 2)[0]
		if ph.sigID != baseGID {
			return false
		}
		if strings.Contains(g.ID, "|kids") {
			if ph.audience != "kids" {
				return false
			}
		} else if !queryWantsKids && ph.audience == "kids" {
			return false
		}
		if len(g.Packs) == 1 && g.Packs[0] != "" && ph.packLabel != "" && !strings.EqualFold(ph.packLabel, g.Packs[0]) {
			return false
		}
		return true
	}

	// Collect top 2-3 non-gstatic candidates per group to validate via ValidateHeroBatch (max 4 total).
	type heroCand struct {
		url   string
		score int
	}
	var toValidate []heroCand
	seenHeroURLs := make(map[string]bool)
	for gi := range res.Products {
		g := &res.Products[gi]
		var groupCands []heroCand
		for _, ph := range pdpHeroes {
			if !pdpHeroMatchesGroup(ph, g) || strings.Contains(strings.ToLower(ph.imageURL), "gstatic.com") {
				continue
			}
			sc := prelimScore(ph.imageURL, ph.title, ph.audience, 1)
			if sc > -5000 {
				groupCands = append(groupCands, heroCand{url: ph.imageURL, score: sc})
			}
		}
		for _, o := range g.Offers {
			if strings.Contains(strings.ToLower(o.ImageURL), "gstatic.com") {
				continue
			}
			sc := prelimScore(o.ImageURL, o.Title, o.Audience, posByOfferID[o.ID])
			if sc > -5000 {
				groupCands = append(groupCands, heroCand{url: o.ImageURL, score: sc})
			}
		}
		sort.SliceStable(groupCands, func(i, j int) bool { return groupCands[i].score > groupCands[j].score })
		limit := 3
		if len(groupCands) < limit {
			limit = len(groupCands)
		}
		for _, gc := range groupCands[:limit] {
			if !seenHeroURLs[gc.url] {
				seenHeroURLs[gc.url] = true
				toValidate = append(toValidate, gc)
			}
		}
	}
	sort.SliceStable(toValidate, func(i, j int) bool { return toValidate[i].score > toValidate[j].score })

	var heroValidation map[string]enrich.HeroImageInfo
	if enricher != nil && len(toValidate) > 0 {
		valURLs := make([]string, 0, 4)
		for _, c := range toValidate {
			valURLs = append(valURLs, c.url)
			if len(valURLs) >= 4 {
				break
			}
		}
		heroValidation = enricher.ValidateHeroBatch(ctx, valURLs, 4)
	}

	scoreHero := func(imgURL, title, audience string, shopPos int) int {
		score := prelimScore(imgURL, title, audience, shopPos)
		if score <= -5000 {
			return score
		}
		lowURL := strings.ToLower(imgURL)
		if !strings.Contains(lowURL, "gstatic.com") {
			if enricher == nil {
				score += 10
			} else if info, checked := heroValidation[imgURL]; checked {
				if info.Valid {
					score += 35
					if info.Width >= 400 && info.Height >= 400 {
						score += 15
					}
				} else {
					score -= 10
				}
			}
		}
		return score
	}

	for gi := range res.Products {
		g := &res.Products[gi]
		bestImg := ""
		bestScore := -9999
		for _, ph := range pdpHeroes {
			if !pdpHeroMatchesGroup(ph, g) {
				continue
			}
			sc := scoreHero(ph.imageURL, ph.title, ph.audience, 1)
			if sc > bestScore {
				bestScore = sc
				bestImg = ph.imageURL
			}
		}
		for _, o := range g.Offers {
			sc := scoreHero(o.ImageURL, o.Title, o.Audience, posByOfferID[o.ID])
			if sc > bestScore {
				bestScore = sc
				bestImg = o.ImageURL
			}
		}
		g.ImageURL = bestImg
	}

	// Sort ProductGroups: Primary first; otherwise prioritize multi-store mainstream models, then ascending MinPrice.
	sort.SliceStable(res.Products, func(i, j int) bool {
		if res.Products[i].IsPrimary != res.Products[j].IsPrimary {
			return res.Products[i].IsPrimary
		}
		if res.Products[i].StoreCount != res.Products[j].StoreCount {
			return res.Products[i].StoreCount > res.Products[j].StoreCount
		}
		return res.Products[i].MinPrice < res.Products[j].MinPrice
	})
	return res
}

func isLikelyPDPURL(rawURL string) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}
	p := strings.ToLower(strings.TrimSuffix(u.Path, "/"))
	if p == "" {
		return false
	}
	pWithSlash := p + "/"
	for _, cat := range []string{
		"/filtre/", "/cauta/", "/producator/", "/promo/",
		"/branduri/", "/brands/", "/categorie/", "/category/",
		"/cautare/", "/search/", "/produse/", "/ro/w/", "/w/", "/h/", "/c/", "/g/",
	} {
		if strings.Contains(pWithSlash, cat) {
			return false
		}
	}
	for _, marker := range []string{"/cpd/", "/p/", "/pd/", "/product/", "/products/", "/produsul/", "/produs/"} {
		if strings.Contains(pWithSlash, marker) {
			return true
		}
	}
	return strings.HasSuffix(p, ".html") ||
		pdpPhpIDRe.MatchString(p) ||
		pdpInlineIDRe.MatchString(p) ||
		pdpTrailingIDRe.MatchString(p) ||
		pdpDashPIDRe.MatchString(p)
}

func isHTTPURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "http://") || strings.HasPrefix(low, "https://")
}

func cleanOrganicTitle(t string) string {
	for _, sep := range []string{" - ", " | "} {
		if idx := strings.LastIndex(t, sep); idx >= 4 {
			suffix := strings.TrimSpace(t[idx+len(sep):])
			lowSuf := strings.ToLower(suffix)
			// Keep product-attribute suffixes like "500 g", "400 ml", "Lemon Cola" unless it's a long title or a store/domain suffix.
			hasDigit := tokenHasDigits(lowSuf)
			looksLikeStore := strings.Contains(lowSuf, ".ro") || strings.Contains(lowSuf, "dr.max") ||
				strings.Contains(lowSuf, "drmax") || strings.Contains(lowSuf, "pc garage") ||
				strings.Contains(lowSuf, "emag") || strings.Contains(lowSuf, "altex") ||
				strings.Contains(lowSuf, "flanco") || strings.Contains(lowSuf, "evomag") ||
				strings.Contains(lowSuf, "vexio") || strings.Contains(lowSuf, "epantofi") ||
				strings.Contains(lowSuf, "notino") || strings.Contains(lowSuf, "decathlon")
			if looksLikeStore || (idx > 15 && !hasDigit && len(strings.Fields(suffix)) <= 3) {
				t = t[:idx]
			}
		}
	}
	return strings.TrimSpace(t)
}

func collapseSizeOffers(offers []cost.Offer) []cost.Offer {
	// Step 1: for same (store, audience, color, pack, subtitle, single-size), keep cheapest listing.
	type sizeKey struct {
		store    string
		audience string
		color    string
		pack     string
		subtitle string
		size     string
	}
	bestPerSize := make(map[sizeKey]cost.Offer)
	var unsized []cost.Offer

	for _, o := range offers {
		storeKey := strings.ToLower(o.StoreID)
		if storeKey == "" {
			storeKey = strings.ToLower(o.StoreName)
		}
		if len(o.Sizes) == 1 {
			k := sizeKey{
				store:    storeKey,
				audience: o.Audience,
				color:    strings.ToLower(o.Color),
				pack:     strings.ToLower(o.PackLabel),
				subtitle: strings.ToLower(o.Subtitle),
				size:     o.Sizes[0],
			}
			if prev, ok := bestPerSize[k]; !ok || o.ItemPrice < prev.ItemPrice {
				bestPerSize[k] = o
			}
		} else {
			unsized = append(unsized, o)
		}
	}

	// Step 2: merge same (store, audience, color, pack, subtitle, price) across sizes into 1 grouped offer.
	type groupKey struct {
		store    string
		audience string
		color    string
		pack     string
		subtitle string
		price    int64
	}
	grouped := make(map[groupKey]*cost.Offer)
	groupOrder := make([]groupKey, 0)

	for _, o := range bestPerSize {
		storeKey := strings.ToLower(o.StoreID)
		if storeKey == "" {
			storeKey = strings.ToLower(o.StoreName)
		}
		gk := groupKey{
			store:    storeKey,
			audience: o.Audience,
			color:    strings.ToLower(o.Color),
			pack:     strings.ToLower(o.PackLabel),
			subtitle: strings.ToLower(o.Subtitle),
			price:    int64(o.ItemPrice*100 + 0.5),
		}
		if existing, ok := grouped[gk]; ok {
			existing.Sizes = append(existing.Sizes, o.Sizes...)
			if existing.LinkType != "store" && o.LinkType == "store" {
				existing.URL = o.URL
				existing.LinkType = "store"
			}
			if existing.ImageURL == "" && o.ImageURL != "" {
				existing.ImageURL = o.ImageURL
			}
		} else {
			cp := o
			cp.Sizes = append([]string(nil), o.Sizes...)
			grouped[gk] = &cp
			groupOrder = append(groupOrder, gk)
		}
	}

	// Step 3: dedupe unsized offers by (store, audience, normTitle) keeping cheapest, then (store, audience, color, pack, subtitle, priceCents).
	type unsizedTitleKey struct {
		store    string
		audience string
		title    string
	}
	bestByTitle := make(map[unsizedTitleKey]cost.Offer, len(unsized))
	titleOrder := make([]unsizedTitleKey, 0, len(unsized))
	preferOffer := func(cand, prev cost.Offer) bool {
		if cand.ItemPrice != prev.ItemPrice {
			return cand.ItemPrice < prev.ItemPrice
		}
		if (cand.LinkType == "store") != (prev.LinkType == "store") {
			return cand.LinkType == "store"
		}
		return cand.ImageURL != "" && prev.ImageURL == ""
	}
	for _, o := range unsized {
		storeKey := strings.ToLower(o.StoreID)
		if storeKey == "" {
			storeKey = strings.ToLower(o.StoreName)
		}
		tk := unsizedTitleKey{store: storeKey, audience: o.Audience, title: Normalize(o.Title)}
		if prev, ok := bestByTitle[tk]; ok {
			if preferOffer(o, prev) {
				if o.ImageURL == "" && prev.ImageURL != "" {
					o.ImageURL = prev.ImageURL
				}
				bestByTitle[tk] = o
			}
		} else {
			bestByTitle[tk] = o
			titleOrder = append(titleOrder, tk)
		}
	}

	bestByPrice := make(map[groupKey]cost.Offer, len(titleOrder))
	priceOrder := make([]groupKey, 0, len(titleOrder))
	for _, tk := range titleOrder {
		o := bestByTitle[tk]
		storeKey := strings.ToLower(o.StoreID)
		if storeKey == "" {
			storeKey = strings.ToLower(o.StoreName)
		}
		pk := groupKey{
			store:    storeKey,
			audience: o.Audience,
			color:    strings.ToLower(o.Color),
			pack:     strings.ToLower(o.PackLabel),
			subtitle: strings.ToLower(o.Subtitle),
			price:    int64(o.ItemPrice*100 + 0.5),
		}
		if prev, ok := bestByPrice[pk]; ok {
			if preferOffer(o, prev) {
				if o.ImageURL == "" && prev.ImageURL != "" {
					o.ImageURL = prev.ImageURL
				}
				bestByPrice[pk] = o
			}
		} else {
			bestByPrice[pk] = o
			priceOrder = append(priceOrder, pk)
		}
	}

	out := make([]cost.Offer, 0, len(groupOrder)+len(priceOrder))
	for _, gk := range groupOrder {
		o := grouped[gk]
		o.Sizes = sortUniqueSizes(o.Sizes)
		out = append(out, *o)
	}
	for _, pk := range priceOrder {
		out = append(out, bestByPrice[pk])
	}
	return out
}

func sortUniqueSizes(sizes []string) []string {
	seen := make(map[string]bool, len(sizes))
	out := make([]string, 0, len(sizes))
	for _, s := range sizes {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		fi, ei := strconv.ParseFloat(out[i], 64)
		fj, ej := strconv.ParseFloat(out[j], 64)
		if ei == nil && ej == nil {
			return fi < fj
		}
		return out[i] < out[j]
	})
	return out
}

func collectAudiences(offers []cost.Offer) []string {
	seen := make(map[string]bool)
	for _, o := range offers {
		if o.Audience != "" {
			seen[o.Audience] = true
		}
	}
	var out []string
	for _, a := range []string{"men", "women", "kids"} {
		if seen[a] {
			out = append(out, a)
		}
	}
	return out
}

func collectSizes(offers []cost.Offer) []string {
	var all []string
	for _, o := range offers {
		all = append(all, o.Sizes...)
	}
	return sortUniqueSizes(all)
}

func collectColors(offers []cost.Offer) []string {
	seen := make(map[string]bool)
	var out []string
	for _, o := range offers {
		if o.Color != "" && !seen[o.Color] {
			seen[o.Color] = true
			out = append(out, o.Color)
		}
	}
	sort.Strings(out)
	return out
}

func collectPacks(offers []cost.Offer) []string {
	seen := make(map[string]bool)
	var out []string
	for _, o := range offers {
		if o.PackLabel != "" && !seen[o.PackLabel] {
			seen[o.PackLabel] = true
			out = append(out, o.PackLabel)
		}
	}
	sort.Strings(out)
	return out
}

func euShipsToROHint(source, urlStr, cur string, localPrice float64) string {
	dom := domainOf(urlStr)
	if dom == "google.com" || strings.HasSuffix(dom, ".google.com") {
		dom = ""
	}
	low := strings.ToLower(strings.TrimSpace(source) + " " + dom)
	if strings.Contains(low, "amazon.de") {
		if cur == "EUR" && localPrice >= 49 {
			return "Ships to RO (free >€49)"
		}
		return "Ships to RO"
	}
	for _, merchant := range []string{"thomann", "bike24", "bike-discount", "gymbeam", "shopsector", "notino"} {
		if strings.Contains(low, merchant) {
			return "Ships to RO"
		}
	}
	return "Verify RO shipping"
}

// BuildEUResult filters and converts EU Serper /shopping items into RON reference offers.
// Never applies RO stores.json rules to foreign markets.
func BuildEUResult(query string, raw *serper.RawEU, fx store.FXRates, cacheHit bool) *cost.EUResult {
	qTokens, qColors, qAcc, qRefurb, qCodes := extractDistinctiveTokens(query)
	qAudience := detectAudience(query)
	footwear := isFootwearContext(query)

	var offers []cost.EUOffer
	hidden := 0
	seen := make(map[string]bool)

	for market, items := range raw.Markets {
		mkt := strings.ToUpper(market)
		for _, it := range items {
			price, cur, ok := ParsePrice(it.Price)
			if !ok {
				hidden++
				continue
			}
			if !matchesQueryTokens(it.Title, qTokens, qColors, qAcc, qRefurb, qAudience) || codesConflict(qCodes, it.Title) {
				hidden++
				continue
			}
			pack := extractPackInfo(it.Title, price)
			color := extractPrimaryColor(it.Title)
			size := extractSize(it.Title, footwear)
			urlStr, linkType := resolveLink(it.Link, it.Source, it.Title, nil)

			dedupeKey := fmt.Sprintf("%s|%s|%.2f|%s", mkt, strings.ToLower(it.Source), price, Normalize(it.Title))
			if seen[dedupeKey] {
				continue
			}
			seen[dedupeKey] = true

			var sizes []string
			if size != "" {
				sizes = []string{size}
			}
			var noteParts []string
			if pack.label != "" {
				noteParts = append(noteParts, pack.label)
			}
			if color != "" {
				noteParts = append(noteParts, color)
			}
			note := strings.Join(noteParts, " · ")

			imgURL := strings.TrimSpace(it.ImageURL)
			if isPlaceholderImageURL(imgURL) {
				imgURL = ""
			}

			offers = append(offers, cost.EUOffer{
				Market:              mkt,
				StoreName:           strings.TrimSpace(it.Source),
				Title:               strings.TrimSpace(it.Title),
				LocalPrice:          cost.Round2(price),
				LocalCurrency:       cur,
				LocalPriceFormatted: FormatLocalPrice(price, cur),
				URL:                 urlStr,
				LinkType:            linkType,
				ImageURL:            imgURL,
				Sizes:               sizes,
				Note:                note,
				ShipsToROHint:       euShipsToROHint(it.Source, urlStr, cur, price),
			})
		}
	}

	converted := cost.ConvertEUOffers(offers, fx)

	// Apply price-cliff filter (< 0.42 * median ApproxRON) across single-pack offers when >= 4 exist.
	isMultipackOffer := make(map[int]bool, len(converted))
	var ronPrices []float64
	for i, o := range converted {
		if o.ApproxRON > 0 {
			if multipackRe.MatchString(Normalize(o.Title)) {
				isMultipackOffer[i] = true
				continue
			}
			ronPrices = append(ronPrices, o.ApproxRON)
		}
	}
	if len(ronPrices) >= 4 {
		sort.Float64s(ronPrices)
		n := len(ronPrices)
		var median float64
		if n%2 == 1 {
			median = ronPrices[n/2]
		} else {
			median = (ronPrices[n/2-1] + ronPrices[n/2]) / 2.0
		}
		if median > 0 {
			lowCut := 0.42 * median
			filtered := make([]cost.EUOffer, 0, len(converted))
			for i, o := range converted {
				if !isMultipackOffer[i] && o.ApproxRON > 0 && o.ApproxRON < lowCut {
					hidden++
					continue
				}
				filtered = append(filtered, o)
			}
			converted = filtered
		}
	}

	if len(converted) > 25 {
		converted = converted[:25]
	}

	return &cost.EUResult{
		Query:       query,
		CachedAt:    raw.FetchedAt,
		CacheHit:    cacheHit,
		Offers:      converted,
		HiddenCount: hidden,
		FXNote:      "Approx. ECB FX (" + fx.Source + ") — cross-border shipping not included",
	}
}
