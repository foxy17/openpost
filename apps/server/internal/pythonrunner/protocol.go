// Package pythonrunner connects OpenPost to the separate container that runs
// workflow Python scripts. Only this package knows the wire format.
package pythonrunner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	// SocketPath lies on a volume that only the two containers share.
	SocketPath = "/run/openpost-python/runner.sock"

	// Protocol changes when the two sides stop understanding each other.
	Protocol = 1

	MaxDataBytes = 256 * 1024
	MaxLogBytes  = 8 * 1024
	MaxTimeout   = 5 * time.Minute

	// StartAllowance is how long a run may wait for a free slot and for its
	// packages before its own timeout begins.
	StartAllowance = 2 * time.Minute
)

// Package is one pinned wheel. The hash is what makes a later install the same.
type Package struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// Digest identifies a set of pinned packages.
func Digest(packages []Package) string {
	sum := sha256.Sum256([]byte(Requirements(packages)))
	return hex.EncodeToString(sum[:])
}

// Requirements writes the packages in pip's hash-checked format.
func Requirements(packages []Package) string {
	var text strings.Builder
	for _, item := range packages {
		fmt.Fprintf(&text, "%s==%s --hash=sha256:%s\n", item.Name, item.Version, item.SHA256)
	}
	return text.String()
}

type Info struct {
	Protocol int    `json:"protocol"`
	Python   string `json:"python"`
}

type CheckRequest struct {
	Requirement string `json:"requirement"`
}

// CheckResult lists the requested package first, then what it depends on.
type CheckResult struct {
	Packages []Package `json:"packages"`
}

type PackagesRequest struct {
	Packages []Package `json:"packages"`
}

type RunRequest struct {
	Code  string          `json:"code"`
	Input json.RawMessage `json:"input"`
	// Environments are the pinned package sets the script can import from.
	Environments [][]Package `json:"environments"`
	TimeoutMS    int64       `json:"timeout_ms"`
}

// RunResult holds either a result or the reason the script has none.
type RunResult struct {
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
	Logs   string          `json:"logs"`
}

// Failure is the body of every response that is not a success.
type Failure struct {
	Error string `json:"error"`
}
