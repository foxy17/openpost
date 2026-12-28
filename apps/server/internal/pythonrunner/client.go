package pythonrunner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"
)

const (
	infoTimeout    = 3 * time.Second
	installTimeout = 5 * time.Minute
	removeTimeout  = 30 * time.Second
	// maxResponseBytes leaves room for JSON escapes around a full result and log.
	maxResponseBytes = 2 * (MaxDataBytes + MaxLogBytes)
)

// ErrUnavailable means no runner answered, or one from another version did.
var ErrUnavailable = errors.New("Python is not set up on this server")

// RefusedError is a reason from the runner that is safe to show.
type RefusedError struct{ Reason string }

func (e *RefusedError) Error() string { return e.Reason }

type Client struct{ http *http.Client }

func NewClient(socket string) *Client {
	dialer := &net.Dialer{Timeout: infoTimeout}
	return &Client{http: &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return dialer.DialContext(ctx, "unix", socket)
		},
	}}}
}

func (c *Client) Info(ctx context.Context) (Info, error) {
	ctx, cancel := context.WithTimeout(ctx, infoTimeout)
	defer cancel()
	var info Info
	if err := c.call(ctx, http.MethodGet, "/v1/info", nil, &info); err != nil {
		return Info{}, err
	}
	if info.Protocol != Protocol {
		return Info{}, ErrUnavailable
	}
	return info, nil
}

// Check asks PyPI which wheels a package needs, without installing them.
func (c *Client) Check(ctx context.Context, requirement string) ([]Package, error) {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	var result CheckResult
	err := c.call(ctx, http.MethodPost, "/v1/check", CheckRequest{Requirement: requirement}, &result)
	return result.Packages, err
}

func (c *Client) Install(ctx context.Context, packages []Package) error {
	ctx, cancel := context.WithTimeout(ctx, installTimeout)
	defer cancel()
	return c.call(ctx, http.MethodPost, "/v1/install", PackagesRequest{Packages: packages}, nil)
}

func (c *Client) Remove(ctx context.Context, packages []Package) error {
	ctx, cancel := context.WithTimeout(ctx, removeTimeout)
	defer cancel()
	return c.call(ctx, http.MethodPost, "/v1/remove", PackagesRequest{Packages: packages}, nil)
}

func (c *Client) Run(ctx context.Context, request RunRequest) (RunResult, error) {
	var result RunResult
	err := c.call(ctx, http.MethodPost, "/v1/run", request, &result)
	return result, err
}

func (c *Client) call(ctx context.Context, method, path string, body, result any) error {
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, method, "http://runner"+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	response, err := c.http.Do(request)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return ErrUnavailable
	}
	defer response.Body.Close()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("read Python runner response: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		var failure Failure
		if json.Unmarshal(content, &failure) != nil || failure.Error == "" {
			return fmt.Errorf("the Python runner answered with status %d", response.StatusCode)
		}
		return &RefusedError{Reason: failure.Error}
	}
	if result == nil {
		return nil
	}
	return json.Unmarshal(content, result)
}
