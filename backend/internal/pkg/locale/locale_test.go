package locale

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestCookieDomainIsSharedOnlyOnApexAndWWW(t *testing.T) {
	require.Equal(t, SharedSiteDomain, CookieDomain("sujinai.com"))
	require.Equal(t, SharedSiteDomain, CookieDomain("www.sujinai.com"))
	require.Equal(t, SharedSiteDomain, CookieDomain("WWW.SUJINAI.COM"))
	require.Equal(t, SharedSiteDomain, CookieDomain("sujinai.com:443"))
	require.Equal(t, SharedSiteDomain, CookieDomain("www.sujinai.com:443"))
	require.Empty(t, CookieDomain("localhost"))
	require.Empty(t, CookieDomain("localhost:3000"))
	require.Empty(t, CookieDomain("127.0.0.1:8080"))
	require.Empty(t, CookieDomain("preview.sujinai.com"))
	require.Empty(t, CookieDomain("example.com"))
	require.Empty(t, CookieDomain(""))
}

func TestNormalizeDoesNotCollapseTraditionalChinese(t *testing.T) {
	cases := []struct {
		header string
		want   string
	}{
		{"zh-CN", Simplified},
		{"zh-Hans", Simplified},
		{"zh-SG", Simplified},
		{"zh", Simplified},
		{"zh-TW", Traditional},
		{"zh-HK", Traditional},
		{"zh-MO", Traditional},
		{"zh-Hant", Traditional},
		{"zh-Hant-TW", Traditional},
		{"zh-TW,zh;q=0.9,en;q=0.8", Traditional},
		{"zh-CN,zh-TW;q=0.8", Simplified},
		{"en;q=0.2,zh-HK;q=0.9", Traditional},
		{"en-US,en;q=0.8", English},
		{"en", English},
		{"ja", English},
		{"fr,de", English},
		{"", English},
		{"zh-Hans-TW", Simplified},
	}
	for _, tc := range cases {
		t.Run(tc.header, func(t *testing.T) {
			require.Equal(t, tc.want, Normalize(tc.header))
		})
	}
}

func TestResolvePublicLanguagePaths(t *testing.T) {
	t.Run("first visit to root is left for the browser script", func(t *testing.T) {
		// The server cannot see localStorage, so it must not redirect or set a
		// cookie from Accept-Language alone. The client migrates storage and
		// applies the browser language before paint.
		for _, header := range []string{"zh-TW,zh;q=0.9,en;q=0.8", "zh-CN", "en-US", "ja-JP", ""} {
			decision := ResolvePublic("/", "", header, "Mozilla/5.0")
			require.Equal(t, Simplified, decision.Locale, header)
			require.Empty(t, decision.RedirectTo, header)
			require.Equal(t, "zh-Hans", decision.HTMLLang, header)
			require.False(t, decision.SetCookie, header)
		}
	})

	t.Run("saved preference beats the browser on root", func(t *testing.T) {
		decision := ResolvePublic("/", "en", "zh-CN,zh;q=0.9", "Mozilla/5.0")
		require.Equal(t, English, decision.Locale)
		require.Equal(t, "/en/", decision.RedirectTo)
		require.False(t, decision.SetCookie)

		simplified := ResolvePublic("/", "zh", "zh-TW", "Mozilla/5.0")
		require.Equal(t, Simplified, simplified.Locale)
		require.Empty(t, simplified.RedirectTo)
		require.False(t, simplified.SetCookie)
	})

	t.Run("explicit public paths stay and are remembered", func(t *testing.T) {
		for _, path := range []string{"/en", "/en/"} {
			decision := ResolvePublic(path, "", "zh-CN", "Mozilla/5.0")
			require.Equal(t, English, decision.Locale, path)
			require.Empty(t, decision.RedirectTo, path)
			require.Equal(t, "en", decision.HTMLLang)
			require.True(t, decision.SetCookie)
		}
		traditional := ResolvePublic("/zh-hant/", "en", "en-US", "Mozilla/5.0")
		require.Equal(t, Traditional, traditional.Locale)
		require.Empty(t, traditional.RedirectTo)
		require.True(t, traditional.SetCookie)

		simplified := ResolvePublic("/zh", "", "en-US", "Mozilla/5.0")
		require.Equal(t, Simplified, simplified.Locale)
		require.Empty(t, simplified.RedirectTo)
		require.Equal(t, "zh-Hans", simplified.HTMLLang)
	})

	t.Run("crawlers are not language-redirected on root", func(t *testing.T) {
		decision := ResolvePublic("/", "", "en-US,en;q=0.8", "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)")
		require.Equal(t, Simplified, decision.Locale)
		require.Empty(t, decision.RedirectTo)
		require.Equal(t, "zh-Hans", decision.HTMLLang)
		require.False(t, decision.SetCookie)

		withCookie := ResolvePublic("/", "en", "en-US", "Mozilla/5.0 AppleWebKit (KHTML, like Gecko) Chrome Safari Bingbot/2.0")
		require.Empty(t, withCookie.RedirectTo)
		require.Equal(t, Simplified, withCookie.Locale)
		require.False(t, withCookie.SetCookie)
	})

	t.Run("app paths stay unprefixed and keep the saved language", func(t *testing.T) {
		decision := ResolvePublic("/login", "zh-Hant", "en-US", "Mozilla/5.0")
		require.Equal(t, Traditional, decision.Locale)
		require.Empty(t, decision.RedirectTo)
		require.False(t, decision.SetCookie)

		first := ResolvePublic("/register", "", "zh-HK", "Mozilla/5.0")
		require.Equal(t, Traditional, first.Locale)
		require.Empty(t, first.RedirectTo)
		require.False(t, first.SetCookie)
	})

	t.Run("legacy home path joins the canonical public url", func(t *testing.T) {
		decision := ResolvePublic("/home", "zh-Hant", "zh-CN", "Mozilla/5.0")
		require.Equal(t, "/zh-hant/", decision.RedirectTo)
		require.Equal(t, Traditional, decision.Locale)
	})
}

func TestInjectHTMLLang(t *testing.T) {
	html := []byte(`<!doctype html><html lang="zh-CN"><head></head></html>`)
	require.Contains(t, string(InjectHTMLLang(html, "zh-Hant")), `<html lang="zh-Hant">`)
	require.Contains(t, string(InjectHTMLLang(html, "en")), `<html lang="en">`)
	require.Contains(t, string(InjectHTMLLang([]byte(`<HTML><body></body></HTML>`), "zh-Hans")), `<HTML lang="zh-Hans">`)
	require.Equal(t, string(html), string(InjectHTMLLang(html, "zh-TW")))
}
