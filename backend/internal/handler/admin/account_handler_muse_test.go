package admin

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestAccountHandlerCreateAndUpdateAcceptMetaMuse(t *testing.T) {
	gin.SetMode(gin.TestMode)
	adminSvc := newStubAdminService()
	handler := NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	router.POST("/api/v1/admin/accounts", handler.Create)
	router.PUT("/api/v1/admin/accounts/:id", handler.Update)

	createBody, err := json.Marshal(map[string]any{
		"name":     "muse-cookie",
		"platform": "meta",
		"type":     "muse",
		"credentials": map[string]any{
			"muse_session": `[{"name":"hatch_sess","value":"sess","expirationDate":1809095377.456}]`,
		},
	})
	require.NoError(t, err)

	createRec := httptest.NewRecorder()
	createReq := httptest.NewRequest(http.MethodPost, "/api/v1/admin/accounts", bytes.NewReader(createBody))
	createReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(createRec, createReq)

	require.Equal(t, http.StatusOK, createRec.Code, createRec.Body.String())
	require.NotContains(t, createRec.Body.String(), "Invalid request")
	require.Len(t, adminSvc.createdAccounts, 1)
	require.Equal(t, "meta", adminSvc.createdAccounts[0].Platform)
	require.Equal(t, "muse", adminSvc.createdAccounts[0].Type)

	updateBody, err := json.Marshal(map[string]any{
		"platform": "meta",
		"type":     "muse",
		"credentials": map[string]any{
			"muse_session": "hatch_sess=abc",
		},
	})
	require.NoError(t, err)

	updateRec := httptest.NewRecorder()
	updateReq := httptest.NewRequest(http.MethodPut, "/api/v1/admin/accounts/9", bytes.NewReader(updateBody))
	updateReq.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(updateRec, updateReq)

	require.Equal(t, http.StatusOK, updateRec.Code, updateRec.Body.String())
	require.NotContains(t, updateRec.Body.String(), "Invalid request")
	require.NotNil(t, adminSvc.lastUpdateAccountInput)
	require.Equal(t, "muse", adminSvc.lastUpdateAccountInput.Type)
	require.Equal(t, "hatch_sess=abc", adminSvc.lastUpdateAccountInput.Credentials["muse_session"])
}

func TestValidateDataAccountAcceptsMuse(t *testing.T) {
	err := validateDataAccount(DataAccount{
		Name:        "muse-import",
		Platform:    "meta",
		Type:        service.AccountTypeMuse,
		Credentials: map[string]any{"cookies": map[string]any{"hatch_sess": "abc"}},
	})
	require.NoError(t, err)

	err = validateDataAccount(DataAccount{
		Name:        "unknown",
		Platform:    "meta",
		Type:        "not-a-type",
		Credentials: map[string]any{"cookies": "x"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "account type is invalid")
}
