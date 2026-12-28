package workflows

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/services/pythonpackages"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/uptrace/bun"
)

const (
	defaultPythonTimeout = time.Minute
	maxPythonPackages    = 5
	stepOptionPackages   = "packages"
)

// PythonRunner runs a script away from this process. An error means the script
// never ran; a script that failed reports it in the result.
type PythonRunner interface {
	Run(ctx context.Context, packages []string, code string, input json.RawMessage, timeout time.Duration) (pythonrunner.RunResult, error)
	Status(ctx context.Context) (pythonpackages.PythonStatus, error)
}

func (s *Service) SetPython(runner PythonRunner) { s.python = runner }

// Python tells workflow editors whether Python steps can run and with which
// packages.
func (s *Service) Python(ctx context.Context, actor workspaceaccess.ActorFacts, workspaceID string) (pythonpackages.PythonStatus, error) {
	if _, err := s.authorize(ctx, actor, workspaceID, workspaceaccess.LevelRead); err != nil {
		return pythonpackages.PythonStatus{}, err
	}
	if s.python == nil {
		return pythonpackages.PythonStatus{Packages: []pythonpackages.PythonPackage{}}, nil
	}
	return s.python.Status(ctx)
}

type pythonOptions struct {
	Packages []string
	Timeout  time.Duration
}

func parsePythonOptions(inputs map[string]any) (pythonOptions, error) {
	timeout, err := secondsOption(inputs[stepOptionTimeout], defaultPythonTimeout, pythonrunner.MaxTimeout)
	if err != nil {
		return pythonOptions{}, err
	}
	options := pythonOptions{Timeout: timeout}
	if inputs[stepOptionPackages] == nil {
		return options, nil
	}
	list, ok := inputs[stepOptionPackages].([]any)
	if !ok || len(list) > maxPythonPackages {
		return pythonOptions{}, fmt.Errorf("choose at most %d Python packages", maxPythonPackages)
	}
	for _, item := range list {
		name, ok := item.(string)
		if !ok || name == "" || len(name) > 100 || slices.Contains(options.Packages, name) {
			return pythonOptions{}, errors.New("choose each Python package once")
		}
		options.Packages = append(options.Packages, name)
	}
	return options, nil
}

// validatePythonStep requires authored options, so run data never chooses which
// packages load or how long a script may take.
func validatePythonStep(step Step) error {
	if step.Kind != KindPython {
		return nil
	}
	inputs := map[string]any{}
	for _, name := range []string{stepOptionPackages, stepOptionTimeout} {
		binding := step.Inputs[name]
		if binding.Reference != "" || strings.Contains(fmt.Sprint(binding.Literal), "{{") {
			return invalid(step.Name + ": " + name + " must be entered directly")
		}
		inputs[name] = binding.Literal
	}
	if _, err := parsePythonOptions(inputs); err != nil {
		return invalid(step.Name + ": " + err.Error())
	}
	return nil
}

func isPython(step Step) bool { return step.Kind == KindPython }

func (s *Service) runPython(ctx context.Context, inputs map[string]any) (map[string]any, error) {
	if s.python == nil {
		return nil, pythonrunner.ErrUnavailable
	}
	options, err := parsePythonOptions(inputs)
	if err != nil {
		return nil, err
	}
	input, err := json.Marshal(inputs["data"])
	if err != nil || len(input) > pythonrunner.MaxDataBytes {
		return nil, fmt.Errorf("the script's input is over %d KB", pythonrunner.MaxDataBytes/1024)
	}
	ctx, cancel := context.WithTimeout(ctx, options.Timeout+pythonrunner.StartAllowance)
	defer cancel()
	result, err := s.python.Run(ctx, options.Packages, textInput(inputs, "code"), input, options.Timeout)
	if err != nil {
		return nil, err
	}
	output := map[string]any{"logs": result.Logs}
	if result.Error != "" {
		return output, errors.New(result.Error)
	}
	var data any
	if err := json.Unmarshal(result.Result, &data); err != nil {
		return output, err
	}
	output["data"] = data
	return output, nil
}

// PythonPackageUsed reports whether a workflow, or a run that has not finished,
// has a step that imports a package.
func PythonPackageUsed(ctx context.Context, db bun.IDB, name string) (bool, error) {
	var workflows []workflowRecord
	if err := db.NewSelect().Model(&workflows).Column("draft_json", "published_json").Scan(ctx); err != nil {
		return false, err
	}
	var runs []runRecord
	if err := db.NewSelect().Model(&runs).Column("definition_json").Where("state IN (?)", bun.List(activeRunStates)).Scan(ctx); err != nil {
		return false, err
	}
	definitions := make([]string, 0, 2*len(workflows)+len(runs))
	for _, record := range workflows {
		definitions = append(definitions, record.DraftJSON, record.PublishedJSON)
	}
	for _, run := range runs {
		definitions = append(definitions, run.DefinitionJSON)
	}
	imports := func(step Step) bool {
		packages, _ := step.Inputs[stepOptionPackages].Literal.([]any)
		return isPython(step) && slices.Contains(packages, any(name))
	}
	for _, encoded := range definitions {
		var definition Definition
		if err := json.Unmarshal([]byte(encoded), &definition); err != nil {
			return false, err
		}
		if findStep(definition.Steps, imports) != nil {
			return true, nil
		}
	}
	return false, nil
}
