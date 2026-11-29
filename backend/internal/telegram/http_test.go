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

func postConfirm(engine *gin.Engine, body, secret string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/crypto/confirm", strings.NewReader(body))
	req.Header.Set(confirmHeader, secret)
	rec := httptest.NewRecorder()
	engine.ServeHTTP(rec, req)
	return rec
}
