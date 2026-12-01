package matcher

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	numGroupRe    = regexp.MustCompile(`\d+(?:[ \x{00a0}\x{202f}.]\d{3})*(?:[.,]\d+)?|\d+(?:[.,]\d+)?`)
	eurWordRe     = regexp.MustCompile(`(?:^|[^a-z])eur(?:[^a-z]|$)`)
	ftWordRe      = regexp.MustCompile(`(?:^|[^a-z])(?:ft|huf)(?:[^a-z]|$)`)
	plnWordRe     = regexp.MustCompile(`(?:^|[^a-z])(?:zl|pln)(?:[^a-z]|$)`)
	czkWordRe     = regexp.MustCompile(`(?:^|[^a-z])(?:kc|czk)(?:[^a-z]|$)`)
	bgnWordRe     = regexp.MustCompile(`(?:^|[^a-z])bgn(?:[^a-z]|$)`)
	usdWordRe     = regexp.MustCompile(`(?:^|[^a-z])usd(?:[^a-z]|$)`)
	gbpWordRe     = regexp.MustCompile(`(?:^|[^a-z])gbp(?:[^a-z]|$)`)
	chfWordRe     = regexp.MustCompile(`(?:^|[^a-z])chf(?:[^a-z]|$)`)
	sekWordRe     = regexp.MustCompile(`(?:^|[^a-z])sek(?:[^a-z]|$)`)
	nokWordRe     = regexp.MustCompile(`(?:^|[^a-z])nok(?:[^a-z]|$)`)
	dkkWordRe     = regexp.MustCompile(`(?:^|[^a-z])dkk(?:[^a-z]|$)`)
	rsdWordRe     = regexp.MustCompile(`(?:^|[^a-z])rsd(?:[^a-z]|$)`)
	mdlWordRe     = regexp.MustCompile(`(?:^|[^a-z])mdl(?:[^a-z]|$)`)
	uahWordRe     = regexp.MustCompile(`(?:^|[^a-z])uah(?:[^a-z]|$)`)
	tryWordRe     = regexp.MustCompile(`(?:^|[^a-z])try(?:[^a-z]|$)`)
	alphaCurrRe   = regexp.MustCompile(`(?:^|[\s\d.,])([A-Za-z]{3})(?:$|[\s\d.,])`)
	nonCurrWords  = map[string]bool{
		"ron": true, "lei": true, "din": true, "sau": true, "cca": true,
		"per": true, "est": true, "min": true, "max": true, "the": true,
		"for": true, "and": true, "pre": true, "tva": true, "vat": true,
	}
)

// ParsePrice parses localized Romanian and EU prices (including NBSP thousands).
func ParsePrice(raw string) (float64, string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, "", false
	}

	low := strings.ToLower(s)
	currency := ""
	switch {
	case strings.Contains(low, "ron") || strings.Contains(low, "lei"):
		currency = "RON"
	case strings.Contains(low, "€") || eurWordRe.MatchString(low):
		currency = "EUR"
	case ftWordRe.MatchString(low):
		currency = "HUF"
	case strings.Contains(low, "zł") || plnWordRe.MatchString(low):
		currency = "PLN"
	case strings.Contains(low, "kč") || czkWordRe.MatchString(low):
		currency = "CZK"
	case strings.Contains(low, "лв") || bgnWordRe.MatchString(low):
		currency = "BGN"
	case strings.Contains(low, "$") || usdWordRe.MatchString(low):
		currency = "USD"
	case strings.Contains(low, "£") || gbpWordRe.MatchString(low):
		currency = "GBP"
	case chfWordRe.MatchString(low):
		currency = "CHF"
	case sekWordRe.MatchString(low):
		currency = "SEK"
	case nokWordRe.MatchString(low):
		currency = "NOK"
	case dkkWordRe.MatchString(low):
		currency = "DKK"
	case rsdWordRe.MatchString(low):
		currency = "RSD"
	case mdlWordRe.MatchString(low):
		currency = "MDL"
	case strings.Contains(low, "₴") || uahWordRe.MatchString(low):
		currency = "UAH"
	case strings.Contains(low, "₺") || tryWordRe.MatchString(low):
		currency = "TRY"
	}

	if currency == "" {
		for _, m := range alphaCurrRe.FindAllStringSubmatch(low, -1) {
			tok := m[1]
			if !nonCurrWords[tok] {
				currency = strings.ToUpper(tok)
				break
			}
		}
	}

	// Replace NBSP/narrow-NBSP with regular space so regex matches "25 350 Ft".
	clean := strings.ReplaceAll(s, "\u00a0", " ")
	clean = strings.ReplaceAll(clean, "\u202f", " ")
	m := numGroupRe.FindString(clean)
	if m == "" {
		return 0, "", false
	}

	token := strings.ReplaceAll(m, " ", "")
	hasDot := strings.Contains(token, ".")
	hasComma := strings.Contains(token, ",")

	if hasDot && hasComma {
		if strings.LastIndex(token, ",") > strings.LastIndex(token, ".") {
			token = strings.ReplaceAll(token, ".", "")
			token = strings.ReplaceAll(token, ",", ".")
		} else {
			token = strings.ReplaceAll(token, ",", "")
		}
	} else if hasComma {
		parts := strings.Split(token, ",")
		if len(parts) > 2 {
			token = strings.Join(parts, "")
		} else if len(parts[1]) == 3 && len(parts[0]) <= 3 && parts[0] != "0" {
			token = parts[0] + parts[1]
		} else {
			token = parts[0] + "." + parts[1]
		}
	} else if hasDot {
		parts := strings.Split(token, ".")
		if len(parts) > 2 {
			token = strings.Join(parts, "")
		} else if len(parts[1]) == 3 && len(parts[0]) <= 3 && parts[0] != "0" {
			token = parts[0] + parts[1]
		}
	}

	val, err := strconv.ParseFloat(token, 64)
	if err != nil || val <= 0 {
		return 0, "", false
	}
	if currency == "" {
		currency = "RON"
	}
	return val, currency, true
}

// FormatLocalPrice formats an EU currency price cleanly for display.
func FormatLocalPrice(amount float64, currency string) string {
	switch currency {
	case "HUF":
		return strconv.FormatInt(int64(amount+0.5), 10) + " Ft"
	case "EUR":
		return strings.ReplaceAll(strconv.FormatFloat(amount, 'f', 2, 64), ".", ",") + " €"
	case "PLN":
		return strings.ReplaceAll(strconv.FormatFloat(amount, 'f', 2, 64), ".", ",") + " zł"
	case "CZK":
		return strconv.FormatFloat(amount, 'f', 0, 64) + " Kč"
	default:
		return strconv.FormatFloat(amount, 'f', 2, 64) + " " + currency
	}
}
