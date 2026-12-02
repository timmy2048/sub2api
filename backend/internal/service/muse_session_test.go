package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestParseMuseSessionAcceptsExtensionJSONAndCookieHeader(t *testing.T) {
	imported, err := ParseMuseSession(`{"cookies":{"hatch_sess":"sess","hatch_vml":"vml"},"expires":{"hatch_vml":1790312800}}`)
	require.NoError(t, err)
	require.Equal(t, "sess", imported.Cookies["hatch_sess"])
	require.Equal(t, int64(1790312800), imported.Expires["hatch_vml"])
	require.Empty(t, imported.EssentialMiss)

	header, err := ParseMuseSession("hatch_sess=abc; hatch_vml=def")
	require.NoError(t, err)
	require.Equal(t, "abc", header.Cookies["hatch_sess"])
	require.Equal(t, "def", header.Cookies["hatch_vml"])
}

func TestParseMuseSessionRequiresCookies(t *testing.T) {
	_, err := ParseMuseSession("   ")
	require.Error(t, err)
}

func TestParseMuseSessionCookieEditorJSONArray(t *testing.T) {
	imported, err := ParseMuseSession(`[
		{"name":"hatch_sess","value":"sess-value","expirationDate":1809095377.456,"domain":".meta.ai"},
		{"name":"hatch_vml","value":"vml-value","expires":1790312800},
		{"name":"session_only","value":"no-expiry"},
		{"name":"","value":"skipped"},
		{"name":"   ","value":"also-skipped"},
		{"value":"missing-name"}
	]`)
	require.NoError(t, err)
	require.Equal(t, "sess-value", imported.Cookies["hatch_sess"])
	require.Equal(t, "vml-value", imported.Cookies["hatch_vml"])
	require.Equal(t, "no-expiry", imported.Cookies["session_only"])
	require.NotContains(t, imported.Cookies, "")
	require.Equal(t, int64(1809095377), imported.Expires["hatch_sess"])
	require.Equal(t, int64(1790312800), imported.Expires["hatch_vml"])
	_, hasSessionExpiry := imported.Expires["session_only"]
	require.False(t, hasSessionExpiry)
	require.Empty(t, imported.EssentialMiss)

	withoutExpiry, err := ParseMuseSession(`[{"name":"hatch_sess","value":"abc","domain":".meta.ai"}]`)
	require.NoError(t, err)
	require.Equal(t, "abc", withoutExpiry.Cookies["hatch_sess"])
	require.Empty(t, withoutExpiry.Expires)
	require.Empty(t, withoutExpiry.EssentialMiss)

	// expirationDate is present but not positive, so expires must not be used.
	ignoredFallback, err := ParseMuseSession(`[{"name":"hatch_sess","value":"abc","expirationDate":0,"expires":1790312800}]`)
	require.NoError(t, err)
	require.Empty(t, ignoredFallback.Expires)

	fromInt := museImportFromCookieEditor([]map[string]any{{
		"name":           "hatch_sess",
		"value":          "from-int",
		"expirationDate": int64(1809095377),
	}})
	require.Equal(t, "from-int", fromInt.Cookies["hatch_sess"])
	require.Equal(t, int64(1809095377), fromInt.Expires["hatch_sess"])

	missing, err := ParseMuseSession(`[{"name":"hatch_vml","value":"only-vml","expirationDate":1790312800}]`)
	require.NoError(t, err)
	require.Equal(t, []string{"hatch_sess"}, missing.EssentialMiss)
	require.NotContains(t, missing.Cookies, "hatch_sess")

	_, err = ParseMuseSession(`[{"name":"hatch_sess"`)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cookie JSON is invalid")

	_, err = ParseMuseSession(`[`)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cookie JSON is invalid")
}

func TestNormalizeMuseCredentialsAcceptsCookieEditorArray(t *testing.T) {
	creds, err := NormalizeMuseCredentials(map[string]any{
		"muse_session": `[{"name":"hatch_sess","value":"abc","expirationDate":1809095377.456}]`,
	})
	require.NoError(t, err)
	cookies := creds["cookies"].(map[string]string)
	require.Equal(t, "abc", cookies["hatch_sess"])
	expires := creds["expires"].(map[string]any)
	require.Equal(t, int64(1809095377), expires["hatch_sess"])
	_, kept := creds["muse_session"]
	require.False(t, kept)
}

func TestClassifyMuseFailureOwnsCooldown(t *testing.T) {
	require.Equal(t, MusePoolRateLimit, ClassifyMuseFailure(429, "Image queue is full"))
	require.Equal(t, MusePoolQuotaSleep, ClassifyMuseFailure(502, "账号额度不足"))
	require.Equal(t, MusePoolAuthError, ClassifyMuseFailure(401, "session invalid"))
	require.Equal(t, MusePoolGeoWarning, ClassifyMuseFailure(403, "访问被拒绝，请检查地区"))
	require.Equal(t, MusePoolNone, ClassifyMuseFailure(500, "temporary upstream error"))
}

func TestMuseProxyRejectsHTTPSAndKeepsSOCKS5H(t *testing.T) {
	_, err := MuseProxyFromServiceProxy(&Proxy{Protocol: "https", Host: "example.com", Port: 443})
	require.Error(t, err)

	proxy, err := MuseProxyFromURL("socks5h://user:p%40ss@10.0.0.8:1080")
	require.NoError(t, err)
	require.Equal(t, "socks5h://10.0.0.8:1080", proxy.Server)
	require.Equal(t, "user", proxy.Username)
	require.Equal(t, "p@ss", proxy.Password)
}

func TestMuseWeeklyResetAndQuotaSnapshot(t *testing.T) {
	now := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)
	reset := MuseWeeklyResetTime("Sep 30", now)
	require.Equal(t, time.September, reset.Month())
	require.True(t, reset.After(now))

	extra := map[string]any{}
	ApplyMuseQuotaSnapshot(extra, map[string]any{"weekly_used_pct": 88, "weekly_reset": "Sep 30"}, now)
	require.Equal(t, 88, extra["muse_weekly_used_percent"])
	require.NotEmpty(t, extra["muse_weekly_reset_at"])
}

func TestNormalizeMuseCredentialsStripsRawSession(t *testing.T) {
	creds, err := NormalizeMuseCredentials(map[string]any{"muse_session": `{"cookies":{"hatch_sess":"abc"}}`})
	require.NoError(t, err)
	cookies := creds["cookies"].(map[string]string)
	require.Equal(t, "abc", cookies["hatch_sess"])
	_, kept := creds["muse_session"]
	require.False(t, kept)
}
