// Package sandbox is the inside of the Python runner container. It runs scripts
// as throwaway users that hold no OpenPost secrets and can only reach the
// public internet, through the proxy.
package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
)

const (
	packagesFolder = "/packages"
	workFolder     = "/work"
	// openPostGID is the group of the OpenPost process, the only caller.
	openPostGID     = 1000
	maxRequestBytes = 4 * pythonrunner.MaxDataBytes
)

type Runner struct {
	python    string
	version   string
	packages  string
	work      string
	slots     chan uint32
	installer chan struct{}
	scripts   sync.RWMutex
}

// refusal is a reason the caller may show to a person.
type refusal string

func (r refusal) Error() string { return string(r) }

func refuse(reason string) error { return refusal(reason) }

func New(python string) (*Runner, error) {
	version, err := exec.Command(python, "-I", "-c", "import platform; print(platform.python_version())").Output()
	if err != nil {
		return nil, fmt.Errorf("read the Python version: %w", err)
	}
	runner := &Runner{
		python: python, version: strings.TrimSpace(string(version)), packages: packagesFolder, work: workFolder,
		slots: make(chan uint32, slotCount), installer: make(chan struct{}, 1),
	}
	for slot := range slotCount {
		runner.slots <- uint32(firstSlotUID + slot)
	}
	// Scripts may pass through these folders but not list or change them.
	return runner, errors.Join(os.Chmod(runner.packages, 0o711), os.Chmod(runner.work, 0o711))
}

// Serve answers OpenPost on a socket that scripts cannot open.
func (r *Runner) Serve(socket string) error {
	folder := filepath.Dir(socket)
	if err := errors.Join(os.Chown(folder, 0, openPostGID), os.Chmod(folder, 0o750)); err != nil {
		return err
	}
	if err := os.RemoveAll(socket); err != nil {
		return err
	}
	listener, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	if err := errors.Join(os.Chown(socket, 0, openPostGID), os.Chmod(socket, 0o660)); err != nil {
		return err
	}
	log.Printf("Python %s runner is ready", r.version)
	server := &http.Server{Handler: r.routes(), ReadHeaderTimeout: 10 * time.Second}
	return server.Serve(listener)
}

func (r *Runner) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/info", handle(func(context.Context, struct{}) (any, error) {
		return pythonrunner.Info{Protocol: pythonrunner.Protocol, Python: r.version}, nil
	}))
	mux.HandleFunc("POST /v1/check", handle(func(ctx context.Context, request pythonrunner.CheckRequest) (any, error) {
		packages, err := r.Check(ctx, request.Requirement)
		return pythonrunner.CheckResult{Packages: packages}, err
	}))
	mux.HandleFunc("POST /v1/install", handle(func(ctx context.Context, request pythonrunner.PackagesRequest) (any, error) {
		return struct{}{}, r.Install(ctx, request.Packages)
	}))
	mux.HandleFunc("POST /v1/remove", handle(func(ctx context.Context, request pythonrunner.PackagesRequest) (any, error) {
		return struct{}{}, r.Remove(ctx, request.Packages)
	}))
	mux.HandleFunc("POST /v1/run", handle(func(ctx context.Context, request pythonrunner.RunRequest) (any, error) {
		return r.Run(ctx, request)
	}))
	return mux
}

func handle[Request any](action func(context.Context, Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var request Request
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes)).Decode(&request); err != nil {
			reply(w, http.StatusBadRequest, pythonrunner.Failure{Error: "the request could not be read"})
			return
		}
		result, err := action(r.Context(), request)
		var reason refusal
		switch {
		case errors.As(err, &reason):
			reply(w, http.StatusUnprocessableEntity, pythonrunner.Failure{Error: reason.Error()})
		case err != nil:
			log.Printf("%s: %v", r.URL.Path, err)
			reply(w, http.StatusInternalServerError, pythonrunner.Failure{Error: "the Python runner failed; its container log has the reason"})
		default:
			reply(w, http.StatusOK, result)
		}
	}
}

func reply(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(body); err != nil {
		log.Printf("answer OpenPost: %v", err)
	}
}
