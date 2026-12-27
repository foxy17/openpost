package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/openpost/backend/internal/services/aiprices"
	"github.com/stretchr/testify/require"
)

func (s *instanceAdminTestServer) send(t *testing.T, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer web-token")
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	return rec
}

func TestInstanceAIPrices(t *testing.T) {
	t.Parallel()
	const path = "/api/v1/admin/ai-prices"
	srv := newInstanceAdminTestServer(t, true, browserSessionTestAuthenticator())
	_, err := srv.db.ExecContext(t.Context(), `INSERT INTO workflow_ai_usage (id,workspace_id,user_id,workflow_id,run_id,step_id,kind,model,input_tokens,output_tokens,state,created_at) VALUES
 ('run:text','workspace-1','user-3','workflow','run','text','ai_text','maker/model',1000000,1000000,'succeeded',?)`, time.Now().UTC())
	require.NoError(t, err)
	send := func(method, path, body string) aiprices.AIPriceStatus {
		t.Helper()
		resp := srv.send(t, method, path, body)
		require.Equal(t, http.StatusOK, resp.Code, resp.Body.String())
		require.Equal(t, "no-store", resp.Header().Get("Cache-Control"))
		var status aiprices.AIPriceStatus
		require.NoError(t, json.Unmarshal(resp.Body.Bytes(), &status))
		return status
	}
	status := send(http.MethodGet, path, "")
	require.True(t, status.Automatic)
	require.Empty(t, status.Models[0].Source)
	require.False(t, send(http.MethodPut, path+"/settings", `{"automatic":false}`).Automatic)

	status = send(http.MethodPut, path+"/model", `{"model":"maker/model","input":1,"output":2}`)
	require.Equal(t, "manual", status.Models[0].Source)
	require.Equal(t, 1, status.Fillable)
	require.Zero(t, send(http.MethodPost, path+"/fill", "").Fillable)
	require.Empty(t, send(http.MethodDelete, path+"/model?model=maker/model", "").Models[0].Source)
	var cost float64
	require.NoError(t, srv.db.NewRaw("SELECT cost_usd FROM workflow_ai_usage").Scan(t.Context(), &cost))
	require.InDelta(t, 3, cost, 1e-9, "removing a price keeps what calls cost")

	require.Equal(t, http.StatusBadRequest, srv.send(t, http.MethodPut, path+"/model", `{"model":"m","input":0,"output":0}`).Code)
	require.Equal(t, http.StatusUnprocessableEntity, srv.send(t, http.MethodPut, path+"/model", `{"model":"m","input":-1,"output":0}`).Code)
}

func TestInstanceAIPricesPermissions(t *testing.T) {
	t.Parallel()
	for _, srv := range []*instanceAdminTestServer{
		newInstanceAdminTestServer(t, false, browserSessionTestAuthenticator()),
		newInstanceAdminTestServer(t, true, unboundCLIFullTestAuthenticator()),
	} {
		for _, call := range [][3]string{
			{http.MethodGet, "", ""},
			{http.MethodPut, "/settings", `{"automatic":false}`},
			{http.MethodPut, "/model", `{"model":"m","input":1,"output":1}`},
			{http.MethodDelete, "/model?model=m", ""},
			{http.MethodPost, "/fill", ""},
		} {
			require.Equal(t, http.StatusForbidden, srv.send(t, call[0], "/api/v1/admin/ai-prices"+call[1], call[2]).Code, call)
		}
	}
}
