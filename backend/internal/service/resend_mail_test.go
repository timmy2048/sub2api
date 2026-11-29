//go:build unit

package service

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSendResendEmailUsesConfiguredFromAndDoesNotEchoTheCode(t *testing.T) {
	t.Setenv(resendAPIEnv, "re_test_placeholder")

	var got resendEmailPayload
	var idempotency string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "Bearer re_test_placeholder", r.Header.Get("Authorization"))
		idempotency = r.Header.Get("Idempotency-Key")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &got))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"id":"email_123"}`))
	}))
	t.Cleanup(server.Close)

	resendClientMu.Lock()
	previous := resendHTTPClient
	resendHTTPClient = server.Client()
	resendClientMu.Unlock()
	t.Cleanup(func() {
		resendClientMu.Lock()
		resendHTTPClient = previous
		resendClientMu.Unlock()
	})

	// Point the client at the test server by wrapping the transport.
	resendClientMu.Lock()
	resendHTTPClient = &http.Client{Transport: rewriteHostTransport{base: server.URL}}
	resendClientMu.Unlock()

	const code = "246810"
	err := sendResendEmail(context.Background(), "user@example.com", "Code", "<p>"+code+"</p>")
	require.NoError(t, err)
	require.Equal(t, resendFromAddress, got.From)
	require.Equal(t, []string{"user@example.com"}, got.To)
	require.Contains(t, got.HTML, code)
	require.True(t, strings.HasPrefix(idempotency, "auth-email/"))
	require.NotContains(t, idempotency, code)
}

func TestSendResendEmailRequiresTheEnvironmentKey(t *testing.T) {
	t.Setenv(resendAPIEnv, "  ")
	err := sendResendEmail(context.Background(), "user@example.com", "Code", "<p>135790</p>")
	require.ErrorIs(t, err, ErrEmailNotConfigured)
	require.NotContains(t, err.Error(), "135790")
}

func TestSendResendEmailErrorOmitsTheMessageBody(t *testing.T) {
	t.Setenv(resendAPIEnv, "re_test_placeholder")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"domain is not verified"}`))
	}))
	t.Cleanup(server.Close)

	resendClientMu.Lock()
	previous := resendHTTPClient
	resendHTTPClient = &http.Client{Transport: rewriteHostTransport{base: server.URL}}
	resendClientMu.Unlock()
	t.Cleanup(func() {
		resendClientMu.Lock()
		resendHTTPClient = previous
		resendClientMu.Unlock()
	})

	err := sendResendEmail(context.Background(), "user@example.com", "Code", "<p>135790</p>")
	require.Error(t, err)
	require.Contains(t, err.Error(), "domain is not verified")
	require.NotContains(t, err.Error(), "135790")
	require.NotContains(t, err.Error(), "re_test_placeholder")
}

func TestEmailLocalePrefersHeaderThenSujinCookie(t *testing.T) {
	require.Equal(t, "zh-TW,zh;q=0.8", EmailLocale("zh-TW,zh;q=0.8", "en", "zh"))
	require.Equal(t, "zh-Hant", EmailLocale("", "zh-hant", "en"))
	require.Equal(t, "zh", EmailLocale(" ", "", "zh"))
	require.Equal(t, "", EmailLocale("", "fr", "ru"))
}

type rewriteHostTransport struct {
	base string
}

func (t rewriteHostTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = strings.TrimPrefix(strings.TrimPrefix(t.base, "http://"), "https://")
	clone.Host = clone.URL.Host
	return http.DefaultTransport.RoundTrip(clone)
}
