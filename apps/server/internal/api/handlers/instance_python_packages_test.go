package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/services/pythonpackages"
	"github.com/stretchr/testify/require"
)

type stubPythonRunner struct{ err error }

func (r stubPythonRunner) Info(context.Context) (pythonrunner.Info, error) {
	return pythonrunner.Info{Python: "3.12.16"}, r.err
}

func (r stubPythonRunner) Check(context.Context, string) ([]pythonrunner.Package, error) {
	return []pythonrunner.Package{{Name: "ytscrape", Version: "2.2.0", SHA256: "a"}}, r.err
}
func (r stubPythonRunner) Install(context.Context, []pythonrunner.Package) error { return r.err }
func (r stubPythonRunner) Remove(context.Context, []pythonrunner.Package) error  { return r.err }
func (r stubPythonRunner) Run(context.Context, pythonrunner.RunRequest) (pythonrunner.RunResult, error) {
	return pythonrunner.RunResult{}, r.err
}

const pythonPackagesPath = "/api/v1/admin/python-packages"

func TestInstancePythonPackages(t *testing.T) {
	t.Parallel()
	srv := newInstanceAdminTestServer(t, true, browserSessionTestAuthenticator())
	srv.handler.python = pythonpackages.New(srv.db, stubPythonRunner{})
	check := srv.send(t, http.MethodPost, pythonPackagesPath+"/check", `{"requirement":"ytscrape"}`)
	require.Equal(t, http.StatusOK, check.Code, check.Body.String())
	var found pythonpackages.PythonPackageCheck
	require.NoError(t, json.Unmarshal(check.Body.Bytes(), &found))

	require.Equal(t, http.StatusConflict, srv.send(t, http.MethodPost, pythonPackagesPath, `{"requirement":"ytscrape","digest":"other"}`).Code)
	installed := srv.send(t, http.MethodPost, pythonPackagesPath, `{"requirement":"ytscrape","digest":"`+found.Digest+`"}`)
	require.Equal(t, http.StatusOK, installed.Code, installed.Body.String())
	var status pythonpackages.PythonStatus
	require.NoError(t, json.Unmarshal(installed.Body.Bytes(), &status))
	require.True(t, status.Available)
	require.Equal(t, "ytscrape", status.Packages[0].Name)
	require.True(t, status.Packages[0].Active)

	require.Equal(t, http.StatusOK, srv.send(t, http.MethodPut, pythonPackagesPath+"/ytscrape?version=2.2.0", "").Code)
	require.Equal(t, http.StatusNotFound, srv.send(t, http.MethodPut, pythonPackagesPath+"/ytscrape?version=1", "").Code)
	_, err := srv.db.ExecContext(t.Context(), `INSERT INTO workflows (id,workspace_id,name,draft_json,published_json,revision,published_revision,enabled,source_fingerprint,authority_json,created_at,updated_at) VALUES ('w','workspace-1','Shorts','{"steps":[{"id":"s","kind":"python","inputs":{"packages":{"literal":["ytscrape"]}}}]}','{}',1,0,false,'','{}',now(),now())`)
	require.NoError(t, err)
	require.Equal(t, http.StatusConflict, srv.send(t, http.MethodDelete, pythonPackagesPath+"/ytscrape?version=2.2.0", "").Code)
	_, err = srv.db.ExecContext(t.Context(), `DELETE FROM workflows`)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, srv.send(t, http.MethodDelete, pythonPackagesPath+"/ytscrape?version=2.2.0", "").Code)

	srv.handler.python = pythonpackages.New(srv.db, stubPythonRunner{err: &pythonrunner.RefusedError{Reason: "no such package"}})
	refused := srv.send(t, http.MethodPost, pythonPackagesPath+"/check", `{"requirement":"nope"}`)
	require.Equal(t, http.StatusBadRequest, refused.Code)
	require.Contains(t, refused.Body.String(), "no such package")
	srv.handler.python = pythonpackages.New(srv.db, stubPythonRunner{err: pythonrunner.ErrUnavailable})
	require.Equal(t, http.StatusServiceUnavailable, srv.send(t, http.MethodPost, pythonPackagesPath+"/check", `{"requirement":"x"}`).Code)
	require.Equal(t, http.StatusOK, srv.send(t, http.MethodGet, pythonPackagesPath, "").Code)
}

func TestInstancePythonPackagesPermissions(t *testing.T) {
	t.Parallel()
	for _, srv := range []*instanceAdminTestServer{
		newInstanceAdminTestServer(t, false, browserSessionTestAuthenticator()),
		newInstanceAdminTestServer(t, true, unboundCLIFullTestAuthenticator()),
	} {
		srv.handler.python = pythonpackages.New(srv.db, stubPythonRunner{})
		for _, call := range [][3]string{
			{http.MethodGet, "", ""},
			{http.MethodPost, "/check", `{"requirement":"x"}`},
			{http.MethodPost, "", `{"requirement":"x","digest":"y"}`},
			{http.MethodPut, "/x?version=1", ""},
			{http.MethodDelete, "/x?version=1", ""},
		} {
			require.Equal(t, http.StatusForbidden, srv.send(t, call[0], pythonPackagesPath+call[1], call[2]).Code, call)
		}
	}
}
