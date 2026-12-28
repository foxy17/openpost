package sandbox

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
)

const (
	// Each slot runs one script as its own user, so scripts that run at the
	// same time cannot read or stop each other.
	slotCount    = 2
	firstSlotUID = 2001
)

//go:embed harness.py
var harness string

// scriptLimits are per process, except the process count, which is per user.
var scriptLimits = map[string]int64{
	"RLIMIT_AS":     768 << 20,
	"RLIMIT_FSIZE":  64 << 20,
	"RLIMIT_NOFILE": 256,
	"RLIMIT_NPROC":  64,
	"RLIMIT_CORE":   0,
}

type job struct {
	Code   string           `json:"code"`
	Input  json.RawMessage  `json:"input"`
	Paths  []string         `json:"paths"`
	Limits map[string]int64 `json:"limits"`
}

// Run waits for a slot and for the script's packages, then runs the script.
// An error means the script never started.
func (r *Runner) Run(ctx context.Context, request pythonrunner.RunRequest) (pythonrunner.RunResult, error) {
	timeout := time.Duration(request.TimeoutMS) * time.Millisecond
	if timeout <= 0 || timeout > pythonrunner.MaxTimeout || len(request.Input) > pythonrunner.MaxDataBytes {
		return pythonrunner.RunResult{}, refuse("the script's timeout or input is out of range")
	}
	// Packages stay in place while a script may still import from them.
	r.scripts.RLock()
	defer r.scripts.RUnlock()
	waiting, cancel := context.WithTimeout(ctx, pythonrunner.StartAllowance)
	defer cancel()
	paths := make([]string, 0, len(request.Environments))
	for _, packages := range request.Environments {
		path, err := r.ensure(waiting, packages)
		if err != nil {
			return pythonrunner.RunResult{}, err
		}
		paths = append(paths, path)
	}
	var uid uint32
	select {
	case uid = <-r.slots:
	case <-waiting.Done():
		return pythonrunner.RunResult{}, refuse("other scripts kept the Python runner busy; try again")
	}
	home := filepath.Join(r.work, strconv.Itoa(int(uid)))
	if err := makeFolder(home, uid, 0o700); err != nil {
		r.slots <- uid
		return pythonrunner.RunResult{}, err
	}
	defer func() {
		if err := sweep(uid, home); err != nil {
			// A slot with leftovers from one script must never run another.
			log.Printf("retire Python slot: %v", err)
			return
		}
		r.slots <- uid
	}()
	input, err := json.Marshal(job{Code: request.Code, Input: request.Input, Paths: paths, Limits: scriptLimits})
	if err != nil {
		return pythonrunner.RunResult{}, err
	}
	return r.execute(ctx, uid, home, input, timeout)
}

func (r *Runner) execute(ctx context.Context, uid uint32, home string, input []byte, timeout time.Duration) (pythonrunner.RunResult, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	answer, answerWriter, err := os.Pipe()
	if err != nil {
		return pythonrunner.RunResult{}, err
	}
	defer answer.Close()
	logs := &tail{limit: pythonrunner.MaxLogBytes}
	cmd := command(ctx, uid, home, r.python, "-I", "-B", "-u", "-c", harness)
	cmd.Stdin = bytes.NewReader(input)
	cmd.Stdout, cmd.Stderr = logs, logs
	cmd.ExtraFiles = []*os.File{answerWriter}
	err = cmd.Start()
	answerWriter.Close()
	if err != nil {
		return pythonrunner.RunResult{}, err
	}
	reply := make(chan []byte, 1)
	go func() {
		data, _ := io.ReadAll(io.LimitReader(answer, pythonrunner.MaxDataBytes+1))
		if len(data) > pythonrunner.MaxDataBytes {
			cancel()
		}
		reply <- data
	}()
	waitErr := cmd.Wait()
	// A leftover process can keep the pipe open after the script ends.
	_ = answer.SetReadDeadline(time.Now().Add(time.Second))
	data := <-reply
	result := readAnswer(data)
	switch {
	case len(data) > pythonrunner.MaxDataBytes:
		result = failed(fmt.Sprintf("The result is over %d KB. Return less data.", pythonrunner.MaxDataBytes/1024))
	case waitErr != nil && errors.Is(ctx.Err(), context.DeadlineExceeded):
		result = failed(fmt.Sprintf("The script ran longer than its %g second timeout.", timeout.Seconds()))
	}
	result.Logs = strings.ToValidUTF8(string(logs.data), "")
	return result, nil
}

func readAnswer(data []byte) pythonrunner.RunResult {
	var result pythonrunner.RunResult
	if json.Unmarshal(data, &result) != nil || (result.Result == nil && result.Error == "") {
		return failed("The script stopped without a result. It may have used too much memory.")
	}
	return pythonrunner.RunResult{Result: result.Result, Error: result.Error}
}

func failed(reason string) pythonrunner.RunResult {
	return pythonrunner.RunResult{Error: reason}
}
