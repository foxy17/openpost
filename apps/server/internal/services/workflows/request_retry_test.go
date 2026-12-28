package workflows

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

// answering replies with each status in turn. Status 0 is a dropped connection.
func answering(calls *int, headers http.Header, statuses ...int) *Service {
	s := NewService(nil, nil, nil)
	s.client = &http.Client{Transport: responseTransport(func(*http.Request) (*http.Response, error) {
		status := statuses[min(*calls, len(statuses)-1)]
		*calls++
		if status == 0 {
			return nil, errors.New("connection reset")
		}
		return &http.Response{StatusCode: status, Header: headers, Body: io.NopCloser(strings.NewReader("page"))}, nil
	})}
	return s
}

func TestRequestRetriesOnlyTemporaryFailures(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		method   string
		retries  any
		timeout  float64
		headers  http.Header
		statuses []int
		calls    int
		waited   time.Duration
		status   any
		fails    bool
	}{
		"recovers":                 {"GET", 5.0, 60, nil, []int{503, 0, 200}, 3, 3 * time.Second, 200, false},
		"gives up after retries":   {"GET", 2.0, 60, nil, []int{503}, 3, 3 * time.Second, 503, true},
		"off by default":           {"GET", nil, 60, nil, []int{503}, 1, 0, 503, true},
		"permanent error":          {"GET", 5.0, 60, nil, []int{404}, 1, 0, 404, true},
		"never repeats a write":    {"POST", 5.0, 60, nil, []int{503}, 1, 0, 503, true},
		"waits as long as asked":   {"GET", 1.0, 60, http.Header{"Retry-After": {"20"}}, []int{429, 200}, 2, 20 * time.Second, 200, false},
		"stays within the timeout": {"GET", 5.0, 5, nil, []int{503}, 3, 3 * time.Second, 503, true},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				calls := 0
				s := answering(&calls, test.headers, test.statuses...)
				started := time.Now()
				output, err := s.request(t.Context(), "ws", "key", map[string]any{"url": "https://8.8.8.8/feed", "method": test.method, "timeout": test.timeout, "retries": test.retries})
				require.Equal(t, test.fails, err != nil, "%v", err)
				require.Equal(t, test.calls, calls)
				require.Equal(t, test.waited, time.Since(started))
				require.Equal(t, test.status, output["status"])
			})
		})
	}
}

func TestRequestCanContinueWithAnEmptyResult(t *testing.T) {
	t.Parallel()
	for name, status := range map[string]int{"error page": 503, "dropped connection": 0} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			s := answering(&calls, nil, status)
			output, err := s.request(t.Context(), "ws", "key", map[string]any{"url": "https://8.8.8.8/feed", "method": "GET", "on_error": "continue"})
			require.NoError(t, err)
			require.Equal(t, map[string]any{"status": status, "body": "", "headers": map[string]string{}}, output)
		})
	}
	t.Run("a wrong setup still stops", func(t *testing.T) {
		t.Parallel()
		_, err := NewService(nil, nil, nil).request(t.Context(), "ws", "key", map[string]any{"url": "https://127.0.0.1/feed", "method": "GET", "on_error": "continue"})
		require.Error(t, err)
	})
}

func TestRequestOptionsAreChecked(t *testing.T) {
	t.Parallel()
	for name, inputs := range map[string]map[string]Value{
		"too many retries":    {"method": literal("GET"), "retries": literal(6)},
		"part of a retry":     {"method": literal("GET"), "retries": literal(1.5)},
		"retries from a feed": {"method": literal("GET"), "retries": reference("source.body")},
		"unknown choice":      {"method": literal("GET"), "on_error": literal("ignore")},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			require.Error(t, validateRequestOptions(Step{ID: "get", Name: "Get", Kind: KindHTTP, Inputs: inputs}))
		})
	}
	require.NoError(t, validateRequestOptions(Step{ID: "get", Name: "Get", Kind: KindHTTP, Inputs: map[string]Value{"method": literal("GET"), "retries": literal(5), "on_error": literal("continue")}}))
	require.NoError(t, validateRequestOptions(Step{ID: "send", Name: "Send", Kind: KindHTTP, Inputs: map[string]Value{"method": literal("POST"), "retries": literal(""), "on_error": literal("stop")}}))
}
