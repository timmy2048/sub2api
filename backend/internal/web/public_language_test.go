package web

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/locale"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestNegotiatePublicLanguage(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("saved english preference redirects the canonical root", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/?from=home", nil)
		req.Header.Set("Accept-Language", "zh-CN,zh;q=0.9")
		req.AddCookie(&http.Cookie{Name: locale.CookieName, Value: "en"})
		c.Request = req

		require.True(t, negotiatePublicLanguage(c))
		require.Equal(t, http.StatusFound, w.Code)
		require.Equal(t, "/en/?from=home", w.Header().Get("Location"))
	})

	t.Run("first visit is not redirected from accept-language", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "zh-TW,zh;q=0.9,en;q=0.8")
		c.Request = req

		require.False(t, negotiatePublicLanguage(c))
		require.Equal(t, http.StatusOK, w.Code)
		require.Empty(t, w.Header().Get("Set-Cookie"))
		require.Equal(t, "zh-Hans", requestHTMLLang(c))
	})

	t.Run("crawler on root is not redirected", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "en-US")
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)")
		c.Request = req

		require.False(t, negotiatePublicLanguage(c))
		require.Empty(t, w.Header().Get("Location"))
		require.Empty(t, w.Header().Get("Set-Cookie"))
	})

	t.Run("explicit traditional path is remembered", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/zh-hant/", nil)
		req.Header.Set("Accept-Language", "en-US")
		c.Request = req

		require.False(t, negotiatePublicLanguage(c))
		require.Equal(t, "zh-Hant", requestHTMLLang(c))
		response := w.Result()
		defer response.Body.Close()
		setCookie := response.Cookies()
		require.Len(t, setCookie, 1)
		require.Equal(t, locale.CookieName, setCookie[0].Name)
		require.Equal(t, locale.Traditional, setCookie[0].Value)
		require.Equal(t, "/", setCookie[0].Path)
		require.Empty(t, setCookie[0].Domain)
		require.False(t, setCookie[0].HttpOnly)
		require.False(t, setCookie[0].Secure)
		require.Equal(t, http.SameSiteLaxMode, setCookie[0].SameSite)
	})

	t.Run("www and apex share one cookie domain", func(t *testing.T) {
		for _, host := range []string{"sujinai.com", "www.sujinai.com"} {
			w := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(w)
			req := httptest.NewRequest(http.MethodGet, "/en/", nil)
			req.Host = host
			req.Header.Set("X-Forwarded-Proto", "https")
			c.Request = req

			require.False(t, negotiatePublicLanguage(c))
			response := w.Result()
			defer response.Body.Close()
			setCookie := response.Cookies()
			require.Len(t, setCookie, 1, host)
			require.Equal(t, locale.SharedSiteDomain, setCookie[0].Domain, host)
			require.Equal(t, locale.English, setCookie[0].Value)
			require.True(t, setCookie[0].Secure, host)
			require.False(t, setCookie[0].HttpOnly)
			require.Equal(t, "/", setCookie[0].Path)
			require.Equal(t, 365*24*60*60, setCookie[0].MaxAge)
		}
	})

	t.Run("a leftover sub2api_locale cookie is copied to sujin_lang", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("Accept-Language", "en-US")
		req.AddCookie(&http.Cookie{Name: locale.LegacyCookieName, Value: "zh-Hant"})
		c.Request = req

		require.True(t, negotiatePublicLanguage(c))
		require.Equal(t, "/zh-hant/", w.Header().Get("Location"))
		response := w.Result()
		defer response.Body.Close()
		setCookie := response.Cookies()
		require.Len(t, setCookie, 1)
		require.Equal(t, locale.CookieName, setCookie[0].Name)
		require.Equal(t, "sujin_lang", setCookie[0].Name)
		require.Equal(t, locale.Traditional, setCookie[0].Value)
	})

	t.Run("sujin_lang wins over a leftover cookie", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		req.AddCookie(&http.Cookie{Name: locale.CookieName, Value: "en"})
		req.AddCookie(&http.Cookie{Name: locale.LegacyCookieName, Value: "zh-Hant"})
		c.Request = req

		require.False(t, negotiatePublicLanguage(c))
		require.Equal(t, "en", requestHTMLLang(c))
		require.Empty(t, w.Header().Get("Set-Cookie"))
	})

	t.Run("login stays on its url", func(t *testing.T) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		req := httptest.NewRequest(http.MethodGet, "/login", nil)
		req.AddCookie(&http.Cookie{Name: locale.CookieName, Value: "zh-Hant"})
		c.Request = req

		require.False(t, negotiatePublicLanguage(c))
		require.Empty(t, w.Header().Get("Location"))
		require.Equal(t, "zh-Hant", requestHTMLLang(c))
	})
}
