package web

import (
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/locale"
	"github.com/gin-gonic/gin"
)

const publicHTMLLangKey = "public_html_lang"

// negotiatePublicLanguage applies the shared language contract to a full page
// load. It returns true when it has already written a redirect.
func negotiatePublicLanguage(c *gin.Context) bool {
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		return false
	}
	cookieValue, migrated := publicLocaleCookie(c)
	decision := locale.ResolvePublic(
		c.Request.URL.Path,
		cookieValue,
		c.GetHeader("Accept-Language"),
		c.Request.UserAgent(),
	)
	c.Set(publicHTMLLangKey, decision.HTMLLang)
	if decision.SetCookie || (migrated && !locale.IsSearchCrawler(c.Request.UserAgent())) {
		setPublicLocaleCookie(c, decision.Locale)
	}
	if decision.RedirectTo == "" {
		return false
	}
	target := decision.RedirectTo
	if raw := c.Request.URL.RawQuery; raw != "" {
		target += "?" + raw
	}
	c.Redirect(http.StatusFound, target)
	c.Abort()
	return true
}

func publicLocaleCookie(c *gin.Context) (string, bool) {
	if value, ok := validLocaleCookie(c, locale.CookieName); ok {
		return value, false
	}
	if value, ok := validLocaleCookie(c, locale.LegacyCookieName); ok {
		return value, true
	}
	return "", false
}

func validLocaleCookie(c *gin.Context, name string) (string, bool) {
	cookie, err := c.Request.Cookie(name)
	if err != nil {
		return "", false
	}
	if _, ok := locale.Canonical(cookie.Value); !ok {
		return "", false
	}
	return cookie.Value, true
}

func setPublicLocaleCookie(c *gin.Context, value string) {
	secure := c.Request.TLS != nil
	if !secure {
		proto := strings.TrimSpace(strings.Split(c.GetHeader("X-Forwarded-Proto"), ",")[0])
		secure = strings.EqualFold(proto, "https")
	}
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     locale.CookieName,
		Value:    value,
		Path:     "/",
		Domain:   locale.CookieDomain(c.Request.Host),
		MaxAge:   locale.CookieMaxAge,
		SameSite: http.SameSiteLaxMode,
		Secure:   secure,
		HttpOnly: false,
	})
}

func requestHTMLLang(c *gin.Context) string {
	if value, ok := c.Get(publicHTMLLangKey); ok {
		if lang, ok := value.(string); ok && lang != "" {
			return lang
		}
	}
	cookieValue, _ := publicLocaleCookie(c)
	return locale.ResolvePublic(
		c.Request.URL.Path,
		cookieValue,
		c.GetHeader("Accept-Language"),
		c.Request.UserAgent(),
	).HTMLLang
}

func etagForLang(etag, lang string) string {
	if etag == "" || lang == "" {
		return etag
	}
	if strings.HasPrefix(etag, `"`) && strings.HasSuffix(etag, `"`) && len(etag) >= 2 {
		return etag[:len(etag)-1] + "-" + lang + `"`
	}
	return `"` + strings.Trim(etag, `"`) + "-" + lang + `"`
}
