package workflows

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxRequestRetries   = 5
	requestInputRetries = "retries"
	requestInputOnError = "on_error"
	requestStop         = "stop"
	requestContinue     = "continue"
)

var (
	errRequestIncomplete  = errors.New("request did not complete; inspect the remote service before starting another run")
	errResponseUnreadable = errors.New("request response could not be read within the 256 KB limit")
	temporaryStatuses     = []int{http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout}
)

type requestOptions struct {
	Retries  int
	Continue bool
}

func parseRequestOptions(inputs map[string]any) (requestOptions, error) {
	var options requestOptions
	if value := inputs[requestInputRetries]; !emptyOption(value) {
		retries, err := number(value)
		if err != nil || retries < 0 || retries > maxRequestRetries || retries != float64(int(retries)) {
			return options, fmt.Errorf("retries must be a whole number between 0 and %d", maxRequestRetries)
		}
		options.Retries = int(retries)
	}
	if value := inputs[requestInputOnError]; !emptyOption(value) {
		if value != requestStop && value != requestContinue {
			return options, errors.New("choose whether a failed request stops the run or continues")
		}
		options.Continue = value == requestContinue
	}
	return options, nil
}

// repeatable reports whether sending the request twice is harmless.
func repeatable(method string) bool {
	return method == http.MethodGet || method == http.MethodHead
}

// validateRequestOptions requires authored values, like validateAIStepOptions.
func validateRequestOptions(step Step) error {
	if step.Kind != KindHTTP {
		return nil
	}
	inputs := map[string]any{}
	for _, name := range []string{requestInputRetries, requestInputOnError} {
		binding := step.Inputs[name]
		text, _ := binding.Literal.(string)
		if binding.Reference != "" || strings.Contains(text, "{{") {
			return invalid(step.Name + ": " + name + " must be entered directly")
		}
		inputs[name] = binding.Literal
	}
	if _, err := parseRequestOptions(inputs); err != nil {
		return invalid(step.Name + ": " + err.Error())
	}
	return nil
}

// request sends an HTTP step's request, with its retries, within the step's
// timeout. Retries are ignored for writes, so nothing is sent twice. A step set to continue turns a failed request into an empty result.
func (s *Service) request(ctx context.Context, workspaceID, key string, inputs map[string]any) (map[string]any, error) {
	options, err := parseRequestOptions(inputs)
	if err != nil {
		return nil, err
	}
	timeout, err := requestTimeout(inputs)
	if err != nil {
		return nil, err
	}
	if !repeatable(textInput(inputs, "method")) {
		options.Retries = 0
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	output, err := s.sendRequest(ctx, workspaceID, key, inputs)
	for attempt := 0; attempt < options.Retries && temporaryFailure(output, err) && waitToRetry(ctx, attempt, output); attempt++ {
		output, err = s.sendRequest(ctx, workspaceID, key, inputs)
	}
	remote := output != nil || errors.Is(err, errRequestIncomplete) || errors.Is(err, errResponseUnreadable)
	if err != nil && options.Continue && remote {
		status, _ := output["status"].(int)
		return map[string]any{"status": status, "body": "", "headers": map[string]string{}}, nil
	}
	return output, err
}

func temporaryFailure(output map[string]any, err error) bool {
	status, _ := output["status"].(int)
	return errors.Is(err, errRequestIncomplete) || (err != nil && slices.Contains(temporaryStatuses, status))
}

// waitToRetry doubles the wait each time, from one second, or waits as long as
// the server asks. It reports false when the wait would outlast the step.
func waitToRetry(ctx context.Context, attempt int, output map[string]any) bool {
	wait := time.Second << attempt
	headers, _ := output["headers"].(map[string]string)
	if seconds, err := strconv.Atoi(headers["Retry-After"]); err == nil {
		wait = max(wait, time.Duration(min(seconds, int(maxHTTPTimeout.Seconds())))*time.Second)
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= wait {
		return false
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(wait):
		return true
	}
}
