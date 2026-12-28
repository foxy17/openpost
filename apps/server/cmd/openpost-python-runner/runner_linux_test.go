package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/stretchr/testify/require"
)

// These tests talk to a real runner, so they only run inside its container.
// scripts/smoke-python-runner.sh starts one and runs them there.
func runner(t *testing.T) *pythonrunner.Client {
	t.Helper()
	if _, err := os.Stat(pythonrunner.SocketPath); err != nil {
		t.Skip("needs a running Python runner")
	}
	return pythonrunner.NewClient(pythonrunner.SocketPath)
}

func runScript(t *testing.T, code string, input any, environments ...[]pythonrunner.Package) pythonrunner.RunResult {
	t.Helper()
	return runFor(t, 30*time.Second, code, input, environments...)
}

func runFor(t *testing.T, timeout time.Duration, code string, input any, environments ...[]pythonrunner.Package) pythonrunner.RunResult {
	t.Helper()
	encoded, err := json.Marshal(input)
	require.NoError(t, err)
	result, err := runner(t).Run(t.Context(), pythonrunner.RunRequest{Code: code, Input: encoded, Environments: environments, TimeoutMS: timeout.Milliseconds()})
	require.NoError(t, err)
	return result
}

func requireResult(t *testing.T, expected string, result pythonrunner.RunResult) {
	t.Helper()
	require.Empty(t, result.Error, result.Logs)
	require.JSONEq(t, expected, string(result.Result))
}

func TestScriptGetsInputAndReturnsJSON(t *testing.T) {
	result := runScript(t, "def run(input):\n    print('hello <b>')\n    return {'total': sum(input['n']), 'text': '<é>', 'none': None}", map[string]any{"n": []int{1, 2}})
	requireResult(t, `{"total":3,"text":"<é>","none":null}`, result)
	require.Equal(t, "hello <b>\n", result.Logs)
}

func TestScriptErrorsNameTheLine(t *testing.T) {
	for name, test := range map[string]struct{ code, reason string }{
		"error":       {"def run(input):\n    x = 1\n    return input['nope']", "KeyError: 'nope' (line 3)"},
		"syntax":      {"def run(input:\n", "SyntaxError"},
		"no run":      {"x = 1", "Define a function named run(input)"},
		"not json":    {"def run(input):\n    return {1, 2}", "TypeError"},
		"nan":         {"def run(input):\n    return float('nan')", "ValueError"},
		"exit":        {"import sys\ndef run(input):\n    sys.exit(3)", "SystemExit: 3 (line 3)"},
		"huge number": {"def run(input):\n    return 1", "ValueError"},
		"hard exit":   {"import os\ndef run(input):\n    os._exit(0)", "stopped without a result"},
	} {
		t.Run(name, func(t *testing.T) {
			input := any(map[string]any{})
			if name == "huge number" {
				input = json.RawMessage(strings.Repeat("9", 5000))
			}
			require.Contains(t, runScript(t, test.code, input).Error, test.reason)
		})
	}
}

func TestScriptLimits(t *testing.T) {
	require.Contains(t, runScript(t, "def run(input):\n    return 'x' * 300000", nil).Error, "over 256 KB")
	require.Contains(t, runScript(t, "def run(input):\n    return len(bytearray(2 << 30))", nil).Error, "MemoryError")
	require.Contains(t, runFor(t, time.Second, "def run(input):\n    while True: pass", nil).Error, "longer than its 1 second timeout")

	forks := "import os, time\ndef run(input):\n    n = 0\n    while True:\n        try:\n            if os.fork() == 0:\n                time.sleep(60); os._exit(0)\n        except OSError: return n < 70\n        n += 1"
	requireResult(t, "true", runScript(t, forks, nil))

	logs := runScript(t, "def run(input):\n    for i in range(100000): print(i)\n    return 1", nil).Logs
	require.LessOrEqual(t, len(logs), pythonrunner.MaxLogBytes)
	require.True(t, strings.HasSuffix(logs, "99999\n"))
}

func TestScriptLeavesNothingBehind(t *testing.T) {
	leave := `
import os, stat, time
def run(input):
    os.makedirs("deep/er"); open("deep/er/secret", "w").write("x"); os.chmod("deep/er", 0); os.chmod("deep", 0)
    if os.fork() == 0:
        os.setsid()
        time.sleep(300)
    return os.getuid()`
	look := `
import os
def run(input):
    mine = [p for p in os.listdir("/proc") if p.isdigit() and os.stat("/proc/" + p).st_uid == os.getuid()]
    return {"files": os.listdir("."), "processes": len(mine)}`
	// More runs than slots, so every slot is used again.
	for range 4 {
		require.Empty(t, runScript(t, leave, nil).Error)
	}
	for range 4 {
		requireResult(t, `{"files":[],"processes":1}`, runScript(t, look, nil))
	}
}

func TestScriptCannotReachWhatItShouldNot(t *testing.T) {
	probe := `
import os, socket, urllib.request
def attempt(action):
    try:
        action()
        return "worked"
    except Exception as error:
        return "blocked"
def connect(host, port):
    return lambda: socket.create_connection((host, port), timeout=3).close()
def fetch(url):
    return lambda: urllib.request.urlopen(url, timeout=10).read(1)
def unix():
    s = socket.socket(socket.AF_UNIX); s.connect("/run/openpost-python/runner.sock")
def run(input):
    return {
        "socket": attempt(unix),
        "root": attempt(lambda: os.setuid(0)),
        "write packages": attempt(lambda: open("/packages/x", "w")),
        "list packages": attempt(lambda: os.listdir("/packages")),
        "other slot": attempt(lambda: os.listdir("/work")),
        "runner memory": attempt(lambda: open("/proc/1/environ").read()),
        "direct": attempt(connect("1.1.1.1", 443)),
        "metadata": attempt(connect("169.254.169.254", 80)),
        "metadata by proxy": attempt(fetch("https://169.254.169.254/")),
        "loopback by proxy": attempt(fetch("https://127.0.0.1/")),
        "private name by proxy": attempt(fetch("https://python-runner/")),
        "vpn by proxy": attempt(fetch("https://100.64.1.1/")),
        "other port by proxy": attempt(fetch("https://portquiz.net:8443/")),
    }`
	result := runScript(t, probe, nil)
	require.Empty(t, result.Error, result.Logs)
	var outcomes map[string]string
	require.NoError(t, json.Unmarshal(result.Result, &outcomes))
	require.Len(t, outcomes, 13)
	for name, outcome := range outcomes {
		require.Equal(t, "blocked", outcome, name)
	}
	names := runScript(t, "import os\ndef run(input):\n    return sorted(os.environ)", nil)
	requireResult(t, `["HOME","HTTPS_PROXY","LANG","PATH","TMPDIR","https_proxy"]`, names)
}

func TestScriptReachesPublicSites(t *testing.T) {
	result := runScript(t, "import urllib.request\ndef run(input):\n    return urllib.request.urlopen('https://pypi.org/simple/requests/', timeout=20).status", nil)
	requireResult(t, "200", result)
}

func TestScriptsRunSideBySide(t *testing.T) {
	var group sync.WaitGroup
	started := time.Now()
	for range 2 {
		group.Go(func() {
			result := runScript(t, "import time\ndef run(input):\n    time.sleep(3)\n    return 1", nil)
			require.Empty(t, result.Error)
		})
	}
	group.Wait()
	require.Less(t, time.Since(started), 5500*time.Millisecond)
}

func TestCancelledScriptStops(t *testing.T) {
	client := runner(t)
	for range 3 {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		_, err := client.Run(ctx, pythonrunner.RunRequest{Code: "import time\ndef run(input):\n    time.sleep(60)", Input: json.RawMessage("null"), TimeoutMS: 60_000})
		cancel()
		require.ErrorIs(t, err, context.DeadlineExceeded)
	}
	// Both slots are free again long before those scripts would have ended.
	started := time.Now()
	requireResult(t, "1", runScript(t, "def run(input):\n    return 1", nil))
	require.Less(t, time.Since(started), 5*time.Second)
}

func TestScriptsCannotLeaveMessagesForLaterOnes(t *testing.T) {
	probe := `
import ctypes, multiprocessing.shared_memory as shared, os
libc = ctypes.CDLL(None, use_errno=True)
def posix():
    shared.SharedMemory(name="left", create=True, size=64)
def attempt(action):
    try: return "blocked" if action() == -1 else "worked"
    except Exception: return "blocked"
def run(input):
    writable = [p for p in ("/dev/shm", "/dev/mqueue", "/tmp", "/var/tmp", "/run/lock") if attempt(lambda: open(p + "/left", "w").close()) == "worked"]
    return {
        "writable": writable,
        "outcomes": [attempt(posix), attempt(lambda: libc.shmget(77, 64, 0o1666)), attempt(lambda: libc.msgget(77, 0o1666)),
                     attempt(lambda: libc.semget(77, 1, 0o1666)), attempt(lambda: libc.mq_open(b"/left", 0o102, 0o666, None))],
    }`
	requireResult(t, `{"writable":[],"outcomes":["blocked","blocked","blocked","blocked","blocked"]}`, runScript(t, probe, nil))
}

func TestPackagesStayWhileAScriptRuns(t *testing.T) {
	client := runner(t)
	packages, err := client.Check(t.Context(), "idna")
	require.NoError(t, err)
	require.NoError(t, client.Install(t.Context(), packages))
	var group sync.WaitGroup
	group.Go(func() {
		result := runScript(t, "import time\ndef run(input):\n    time.sleep(3)\n    import idna\n    return 1", nil, packages)
		require.Empty(t, result.Error)
	})
	time.Sleep(time.Second)
	require.ErrorContains(t, client.Remove(t.Context(), packages), "script is running")
	group.Wait()
	require.NoError(t, client.Remove(t.Context(), packages))
	require.NoError(t, client.Remove(t.Context(), packages), "removing what is gone is fine")
}

func TestPackages(t *testing.T) {
	client := runner(t)
	packages, err := client.Check(t.Context(), "ytscrape==2.2.0")
	require.NoError(t, err)
	require.Equal(t, "ytscrape", packages[0].Name)
	require.Greater(t, len(packages), 3)
	require.NoError(t, client.Install(t.Context(), packages))

	use := "import ytscrape, requests\ndef run(input):\n    return ytscrape.InnerTubeClient.__name__"
	requireResult(t, `"InnerTubeClient"`, runScript(t, use, nil, packages))
	require.Contains(t, runScript(t, use, nil).Error, "ModuleNotFoundError")

	// A run installs what is missing, as after moving to a new server.
	require.NoError(t, client.Remove(t.Context(), packages))
	requireResult(t, `"InnerTubeClient"`, runScript(t, use, nil, packages))

	changed := append([]pythonrunner.Package{}, packages...)
	changed[0].SHA256 = strings.Repeat("0", 64)
	require.ErrorContains(t, client.Install(t.Context(), changed), "different files")

	for _, requirement := range []string{"--index-url=https://example.com", "https://example.com/x.whl", "../x", "x y", ""} {
		_, err := client.Check(t.Context(), requirement)
		require.ErrorContains(t, err, "enter a package name")
	}
	_, err = client.Check(t.Context(), "docopt==0.6.2") // only a source archive
	require.ErrorContains(t, err, "no ready-made wheel")
}
