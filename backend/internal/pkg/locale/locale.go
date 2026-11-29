// Package locale is the shared language contract between this app and the
// public marketing pages (see docs/language-preference.md).
//
// Cookie and localStorage values are exactly "zh", "zh-Hant", and "en".
// Public paths are "/", "/zh/", "/zh-hant/", and "/en/". App URLs stay unprefixed.
package locale

import (
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	// Simplified is canonical Simplified Chinese.
	Simplified = "zh"
	// Traditional is the shared Traditional Chinese set for Taiwan, Hong Kong, and Macau.
	Traditional = "zh-Hant"
	// English is the fallback language.
	English = "en"

	// CookieName is the public preference cookie shared with the marketing site.
	// It is SuJin-branded so the response does not advertise the Sub2API stack.
	CookieName = "sujin_lang"
	// LegacyCookieName is the previous public name. It is read only when
	// CookieName is missing, then copied into CookieName.
	LegacyCookieName = "sub2api_locale"
	// CookieMaxAge is one year, in seconds.
	CookieMaxAge = 60 * 60 * 24 * 365
	// SharedSiteDomain is set on the cookie for the apex host and www, so the
	// preference is visible on both. Other hosts stay host-only.
	SharedSiteDomain = "sujinai.com"
)

// CookieDomain returns sujinai.com when host is the apex or www, so one cookie
// is sent to both. Any other host, including local development, returns "" and
// the cookie stays host-only. host may include a port.
func CookieDomain(host string) string {
	host = strings.ToLower(strings.TrimSpace(host))
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	host = strings.TrimSuffix(host, ".")
	if host == SharedSiteDomain || host == "www."+SharedSiteDomain {
		return SharedSiteDomain
	}
	return ""
}

// HTMLLang is the document language for a preference value.
func HTMLLang(code string) string {
	switch code {
	case Traditional:
		return "zh-Hant"
	case Simplified:
		return "zh-Hans"
	default:
		return "en"
	}
}

// Canonical accepts the three preference values in any casing and returns the
// canonical spelling. Anything else is not a saved preference.
func Canonical(value string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "zh":
		return Simplified, true
	case "zh-hant":
		return Traditional, true
	case "en":
		return English, true
	default:
		return "", false
	}
}

// Normalize maps an Accept-Language header, or a single language tag, to a
// preference value. Empty and unrecognized lists fall back to English.
// Traditional Chinese (zh-Hant, zh-TW, zh-HK, zh-MO) does not collapse into
// Simplified. Quality values are honored; equal quality keeps the earlier tag.
func Normalize(raw string) string {
	tags := ParseAcceptLanguage(raw)
	for _, tag := range tags {
		if code, ok := MatchTag(tag); ok {
			return code
		}
	}
	return English
}

// ParseAcceptLanguage returns language tags ordered by quality, highest first.
func ParseAcceptLanguage(raw string) []string {
	type ranked struct {
		tag   string
		q     float64
		index int
	}
	parts := strings.Split(raw, ",")
	rankedTags := make([]ranked, 0, len(parts))
	for index, part := range parts {
		tag, params, _ := strings.Cut(part, ";")
		tag = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-")))
		if tag == "" || tag == "*" {
			continue
		}
		quality := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
			if err != nil || parsed <= 0 {
				continue
			}
			quality = parsed
		}
		rankedTags = append(rankedTags, ranked{tag: tag, q: quality, index: index})
	}
	sort.SliceStable(rankedTags, func(i, j int) bool {
		if rankedTags[i].q == rankedTags[j].q {
			return rankedTags[i].index < rankedTags[j].index
		}
		return rankedTags[i].q > rankedTags[j].q
	})
	out := make([]string, len(rankedTags))
	for i, tag := range rankedTags {
		out[i] = tag.tag
	}
	return out
}

// MatchTag classifies one language tag. Unrecognized tags return false so the
// caller can try the next Accept-Language entry.
func MatchTag(tag string) (string, bool) {
	tag = strings.ToLower(strings.TrimSpace(strings.ReplaceAll(tag, "_", "-")))
	if tag == "" || tag == "*" {
		return "", false
	}
	if tag == "cn" {
		return Simplified, true
	}
	primary, _, _ := strings.Cut(tag, "-")
	switch primary {
	case "zh":
		if traditionalChinese(tag) {
			return Traditional, true
		}
		return Simplified, true
	case "en":
		return English, true
	default:
		return "", false
	}
}

func traditionalChinese(tag string) bool {
	parts := strings.Split(tag, "-")
	for _, part := range parts {
		switch part {
		case "hant":
			return true
		case "hans":
			return false
		}
	}
	for _, part := range parts[1:] {
		switch part {
		case "tw", "hk", "mo":
			return true
		}
	}
	return false
}

// NormalizePath drops a trailing slash except on the root path.
func NormalizePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if query := strings.IndexAny(path, "?#"); query >= 0 {
		path = path[:query]
	}
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	if len(path) > 1 {
		path = strings.TrimRight(path, "/")
	}
	if path == "" {
		return "/"
	}
	return path
}

// ExplicitPublicLocale reports the language selected by /zh, /zh-hant, and /en.
// The canonical Simplified URL "/" is not explicit: it follows the saved preference.
func ExplicitPublicLocale(path string) (string, bool) {
	switch NormalizePath(path) {
	case "/zh":
		return Simplified, true
	case "/zh-hant":
		return Traditional, true
	case "/en":
		return English, true
	default:
		return "", false
	}
}

// PublicPath is the canonical URL for a preference value.
// Simplified stays on "/"; Traditional and English use a trailing slash.
func PublicPath(code string) string {
	switch code {
	case Traditional:
		return "/zh-hant/"
	case English:
		return "/en/"
	default:
		return "/"
	}
}

// searchCrawler matches major search-engine and link-preview crawlers.
// A generic "bot" token is intentionally not enough.
var searchCrawler = regexp.MustCompile(`(?i)(googlebot|google-inspectiontool|adsbot-google|storebot-google|googleother|bingbot|baiduspider|yandexbot|duckduckbot|slurp|applebot|petalbot|bytespider|sogou|exabot|ia_archiver|semrushbot|ahrefsbot|mj12bot|dotbot|amazonbot|facebookexternalhit|facebot|twitterbot|linkedinbot|embedly|pinterestbot|slackbot|telegrambot|whatsapp|discordbot|yisouspider|360spider|haosouspider|seznambot|qwantify|coccocbot)`)

// IsSearchCrawler reports whether this user agent must not be language-redirected on "/".
func IsSearchCrawler(userAgent string) bool {
	return searchCrawler.MatchString(userAgent)
}

// Decision is what to do with one request path.
type Decision struct {
	Locale     string
	HTMLLang   string
	RedirectTo string
	SetCookie  bool
}

// ResolvePublic chooses how the embedded frontend should answer one full page load.
//
// The server can see the cookie, not localStorage. It therefore redirects "/"
// only when the cookie is already set, so a returning visitor skips a flash and
// an older localStorage-only preference is not overwritten before the page's
// script can copy it into the cookie. A first visit (no cookie) is served at
// the requested URL; the browser script performs Accept-Language detection,
// localStorage migration, and the "/" redirect. See docs/language-preference.md.
//
// Explicit /zh, /zh-hant, and /en URLs always select that language. Crawlers
// are never language-redirected on "/" and never receive a preference cookie.
func ResolvePublic(path, cookieValue, acceptLanguage, userAgent string) Decision {
	normalized := NormalizePath(path)
	saved, hasSaved := Canonical(cookieValue)
	crawler := IsSearchCrawler(userAgent)

	if explicit, ok := ExplicitPublicLocale(normalized); ok {
		return decision(explicit, "", !crawler && (!hasSaved || saved != explicit))
	}

	if normalized == "/" || normalized == "/home" {
		if crawler {
			redirectTo := ""
			if normalized == "/home" {
				redirectTo = "/"
			}
			return decision(Simplified, redirectTo, false)
		}
		if !hasSaved {
			// Keep the canonical Simplified document in place. The client moves
			// first-time and localStorage-only visitors before painting the UI.
			redirectTo := ""
			if normalized == "/home" {
				redirectTo = "/"
			}
			return decision(Simplified, redirectTo, false)
		}
		canonical := PublicPath(saved)
		redirectTo := ""
		if normalized == "/home" || canonical != "/" {
			redirectTo = canonical
		}
		return decision(saved, redirectTo, false)
	}

	// App URLs stay unprefixed. Without a cookie the document language follows
	// Accept-Language for the first paint, and the client persists the preference
	// after it has had a chance to read localStorage.
	code := saved
	if !hasSaved {
		code = Normalize(acceptLanguage)
	}
	return decision(code, "", false)
}

func decision(code, redirectTo string, setCookie bool) Decision {
	if _, ok := Canonical(code); !ok {
		code = English
	}
	return Decision{
		Locale:     code,
		HTMLLang:   HTMLLang(code),
		RedirectTo: redirectTo,
		SetCookie:  setCookie,
	}
}

var htmlOpenTag = regexp.MustCompile(`(?i)<html\b([^>]*)>`)
var htmlLangAttr = regexp.MustCompile(`(?i)\s+lang\s*=\s*(?:"[^"]*"|'[^']*')`)

// InjectHTMLLang sets the document language on the first html start tag.
func InjectHTMLLang(html []byte, lang string) []byte {
	switch lang {
	case "zh-Hans", "zh-Hant", "en":
	default:
		return html
	}
	return htmlOpenTag.ReplaceAllFunc(html, func(tag []byte) []byte {
		if htmlLangAttr.Match(tag) {
			return htmlLangAttr.ReplaceAll(tag, []byte(` lang="`+lang+`"`))
		}
		return append(tag[:len(tag)-1], []byte(` lang="`+lang+`">`)...)
	})
}
