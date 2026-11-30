package telegram

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestConfirmEndpointCreditsOnceAndDoesNotCreateKey(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newHarness(t)
	runner := &Runner{
		cfg:     Config{Enabled: true, ConfirmSecret: "confirm-secret-value"},
		service: h.svc,
	}
	engine := gin.New()
	runner.mount(engine)

	body := `{"order_id":4,"transaction_ref":"tx-1"}`
	denied := postConfirm(engine, body, "wrong-secret-value")
	require.Equal(t, http.StatusUnauthorized, denied.Code)
	require.Zero(t, h.topups.confirms)

	ok := postConfirm(engine, body, "confirm-secret-value")
	require.Equal(t, http.StatusOK, ok.Code)
	require.Equal(t, 1, h.topups.confirms)
	require.Empty(t, h.keys.created)

	again := postConfirm(engine, body, "confirm-secret-value")
	require.Equal(t, http.StatusOK, again.Code)
	require.Equal(t, 2, h.topups.confirms)
	require.Empty(t, h.keys.created)
}

func TestWebsiteBindRoutesAreNotMounted(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := newHarness(t)
	runner := &Runner{cfg: Config{Enabled: true}, service: h.svc}
	engine := gin.New()
	runner.mount(engine)

	for _, target := range []struct {
		method string
		path   string
	}{
		{method: http.MethodPost, path: "/api/v1/user/telegram/bind-code"},
		{method: http.MethodGet, path: "/api/v1/user/telegram/binding"},
	} {
		req := httptest.NewRequest(target.method, target.path, nil)
		rec := httptest.NewRecorder()
		engine.ServeHTTP(rec, req)
		require.Equal(t, http.StatusNotFound, rec.Code, target.method+" "+target.path)
	}
	require.Empty(t, h.users.created)
}

func postConfirm(engine *gin.Engine, body, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/crypto/confirm", strings.NewReader(body))
	req.Header.Set(confirmHeader, secret)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}
