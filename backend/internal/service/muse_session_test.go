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
