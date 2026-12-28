package handlers

import (
	"context"
	"errors"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/services/pythonpackages"
	"github.com/openpost/backend/internal/services/workflows"
)

type InstancePythonPackagesOutput struct {
	CacheControl string `header:"Cache-Control"`
	Body         pythonpackages.PythonStatus
}

type InstancePythonPackageCheckInput struct {
	Body struct {
		Requirement string `json:"requirement" minLength:"1" maxLength:"200" doc:"A PyPI package name, optionally with ==version"`
	}
}

type InstancePythonPackageCheckOutput struct {
	Body pythonpackages.PythonPackageCheck
}

type InstancePythonPackageInstallInput struct {
	Body struct {
		Requirement string `json:"requirement" minLength:"1" maxLength:"200" doc:"The checked name and version"`
		Digest      string `json:"digest" minLength:"1" maxLength:"100" doc:"The digest the check returned"`
	}
}

type InstancePythonPackageVersionInput struct {
	Name    string `path:"name" maxLength:"200"`
	Version string `query:"version" required:"true" minLength:"1" maxLength:"100"`
}

func (h *InstanceAdminHandler) registerPythonPackages(api huma.API, middlewares huma.Middlewares) {
	operation := func(id, method, path, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description + " Requires an instance administrator browser session.", Tags: []string{"Admin"}, Middlewares: middlewares, Errors: []int{400, 401, 403, 404, 409, 503}}
	}
	huma.Register(api, operation("get-instance-python-packages", http.MethodGet, "/admin/python-packages", "List Python packages", "Lists the packages workflow Python steps can import and whether the Python runner answers."), h.getPythonPackages)
	huma.Register(api, operation("check-instance-python-package", http.MethodPost, "/admin/python-packages/check", "Check a Python package", "Finds what installing a PyPI package would add. Installs nothing."), h.checkPythonPackage)
	huma.Register(api, operation("install-instance-python-package", http.MethodPost, "/admin/python-packages", "Install a checked Python package", "Installs exactly the checked files and makes steps use this version."), h.installPythonPackage)
	huma.Register(api, operation("activate-instance-python-package", http.MethodPut, "/admin/python-packages/{name}", "Switch a Python package to an installed version", "Steps use the chosen version from their next run."), h.activatePythonPackage)
	huma.Register(api, operation("remove-instance-python-package", http.MethodDelete, "/admin/python-packages/{name}", "Remove a Python package version", "The version in use stays while a workflow uses the package or another version is installed."), h.removePythonPackage)
}

func (h *InstanceAdminHandler) getPythonPackages(ctx context.Context, _ *struct{}) (*InstancePythonPackagesOutput, error) {
	return h.changePythonPackages(ctx, func() error { return nil })
}

func (h *InstanceAdminHandler) checkPythonPackage(ctx context.Context, input *InstancePythonPackageCheckInput) (*InstancePythonPackageCheckOutput, error) {
	if err := requireBrowserSessionInstanceAdmin(ctx, h.db); err != nil {
		return nil, err
	}
	check, err := h.python.Check(ctx, input.Body.Requirement)
	if err != nil {
		return nil, pythonPackageHTTPError(err)
	}
	return &InstancePythonPackageCheckOutput{Body: check}, nil
}

func (h *InstanceAdminHandler) installPythonPackage(ctx context.Context, input *InstancePythonPackageInstallInput) (*InstancePythonPackagesOutput, error) {
	return h.changePythonPackages(ctx, func() error {
		return h.python.Install(ctx, input.Body.Requirement, input.Body.Digest)
	})
}

func (h *InstanceAdminHandler) activatePythonPackage(ctx context.Context, input *InstancePythonPackageVersionInput) (*InstancePythonPackagesOutput, error) {
	return h.changePythonPackages(ctx, func() error {
		return h.python.Activate(ctx, input.Name, input.Version)
	})
}

func (h *InstanceAdminHandler) removePythonPackage(ctx context.Context, input *InstancePythonPackageVersionInput) (*InstancePythonPackagesOutput, error) {
	return h.changePythonPackages(ctx, func() error {
		used, err := workflows.PythonPackageUsed(ctx, h.db, input.Name)
		if err != nil {
			return err
		}
		return h.python.Remove(ctx, input.Name, input.Version, used)
	})
}

// changePythonPackages answers every request with the packages as they are afterwards.
func (h *InstanceAdminHandler) changePythonPackages(ctx context.Context, change func() error) (*InstancePythonPackagesOutput, error) {
	if err := requireBrowserSessionInstanceAdmin(ctx, h.db); err != nil {
		return nil, err
	}
	if err := change(); err != nil {
		return nil, pythonPackageHTTPError(err)
	}
	status, err := h.python.Status(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("failed to load Python packages")
	}
	return &InstancePythonPackagesOutput{CacheControl: "no-store", Body: status}, nil
}

func pythonPackageHTTPError(err error) error {
	var refused *pythonrunner.RefusedError
	switch {
	case errors.As(err, &refused):
		return huma.Error400BadRequest(err.Error())
	case errors.Is(err, pythonpackages.ErrNotFound):
		return huma.Error404NotFound(err.Error())
	case errors.Is(err, pythonpackages.ErrChanged), errors.Is(err, pythonpackages.ErrActive), errors.Is(err, pythonpackages.ErrUsed):
		return huma.Error409Conflict(err.Error())
	case errors.Is(err, pythonrunner.ErrUnavailable):
		return huma.Error503ServiceUnavailable(err.Error())
	}
	return huma.Error500InternalServerError("failed to change Python packages")
}
