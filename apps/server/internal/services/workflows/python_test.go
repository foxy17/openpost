package workflows

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/openpost/backend/internal/models"
	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/services/pythonpackages"
	"github.com/openpost/backend/internal/services/workspaceaccess"
	"github.com/stretchr/testify/require"
)

type fakePython struct {
	packages []string
	code     string
	input    string
	timeout  time.Duration
	result   pythonrunner.RunResult
	err      error
}

func (f *fakePython) Run(_ context.Context, packages []string, code string, input json.RawMessage, timeout time.Duration) (pythonrunner.RunResult, error) {
	f.packages, f.code, f.input, f.timeout = packages, code, string(input), timeout
	return f.result, f.err
}

func (f *fakePython) Status(context.Context) (pythonpackages.PythonStatus, error) {
	return pythonpackages.PythonStatus{Available: true, Python: "3.12.16"}, nil
}

func pythonStep(extra map[string]Value) Step {
	inputs := map[string]Value{"code": literal("def run(input):\n    return input")}
	for name, value := range extra {
		inputs[name] = value
	}
	return Step{ID: "script", Kind: KindPython, Name: "Script", Inputs: inputs}
}

func TestPythonStepRunsWithItsPackagesAndPassesDataOn(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	python := &fakePython{result: pythonrunner.RunResult{Result: json.RawMessage(`{"titles":["One","Two"]}`), Logs: "read 2\n"}}
	s.SetPython(python)
	code := "def run(input):\n    return '{{source.title}}'"
	workflow := saveTestWorkflow(t, s, actor, []Step{
		pythonStep(map[string]Value{"code": literal(code), "data": literal(map[string]any{"title": "{{source.title}}"}), "packages": literal([]any{"ytscrape"}), "timeout": literal(90)}),
		{ID: "text", Kind: KindFields, Inputs: map[string]Value{"fields": literal(map[string]any{"first": "{{script.data.titles.0}}", "logs": "{{script.logs}}"})}},
	})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{"title": `a "quote"`}, workflow.Revision)
	require.NoError(t, err)
	runJob(t, s, run.ID)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateSucceeded, final.State, final.Error)
	require.Equal(t, code, python.code, "run data never becomes code")
	require.JSONEq(t, `{"title":"a \"quote\""}`, python.input)
	require.Equal(t, []string{"ytscrape"}, python.packages)
	require.Equal(t, 90*time.Second, python.timeout)
	require.Equal(t, map[string]any{"first": "One", "logs": "read 2\n"}, final.Steps[1].Output)
}

func TestPythonStepFailureKeepsItsLogs(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	s.SetPython(&fakePython{result: pythonrunner.RunResult{Error: "KeyError: 'x' (line 3)", Logs: "got here\n"}})
	workflow := saveTestWorkflow(t, s, actor, []Step{pythonStep(nil)})
	run, err := s.TestNode(t.Context(), actor, "ws", workflow.ID, WorkflowNodeTestRequest{ExpectedRevision: workflow.Revision, StepID: "script", Data: map[string]any{"source": map[string]any{}}})
	require.NoError(t, err)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateFailed, final.State)
	require.Contains(t, final.Error, "KeyError: 'x' (line 3)")
	require.Equal(t, "got here\n", final.Steps[0].Output["logs"])
}

func TestPythonOutputWithNULIsKept(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	s.SetPython(&fakePython{result: pythonrunner.RunResult{Result: json.RawMessage(`"a\u0000b"`), Logs: "x\x00y"}})
	workflow := saveTestWorkflow(t, s, actor, []Step{pythonStep(nil)})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	runJob(t, s, run.ID)
	final, err := s.GetRun(t.Context(), actor, "ws", run.ID)
	require.NoError(t, err)
	require.Equal(t, StateSucceeded, final.State, final.Error)
	require.Equal(t, map[string]any{"data": "ab", "logs": "xy"}, final.Steps[0].Output)
}

func TestUncertainRoutesCannotRunPython(t *testing.T) {
	t.Parallel()
	check := Step{ID: "check", Kind: KindCondition, Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}, Then: []Step{pythonStep(nil)}}
	require.NotNil(t, findStep([]Step{check}, unsafeFallbackAction))
}

func TestPythonStepWithoutARunnerSaysSo(t *testing.T) {
	t.Parallel()
	s := &Service{}
	_, err := s.runPython(t.Context(), map[string]any{"code": "x"})
	require.ErrorIs(t, err, pythonrunner.ErrUnavailable)
}

func TestPythonStepValidation(t *testing.T) {
	t.Parallel()
	validate := func(extra map[string]Value) error {
		return Validate(Definition{Schema: 1, Source: Source{Kind: "manual"}, Steps: []Step{pythonStep(extra)}}, true)
	}
	require.NoError(t, validate(nil))
	require.NoError(t, validate(map[string]Value{"packages": literal([]any{}), "timeout": literal(300)}))
	for name, test := range map[string]struct {
		inputs map[string]Value
		reason string
	}{
		"no code":            {map[string]Value{"code": literal("")}, "code"},
		"code from run data": {map[string]Value{"code": reference("source.body")}, "authored directly"},
		"packages from data": {map[string]Value{"packages": reference("source.body")}, "entered directly"},
		"package template":   {map[string]Value{"packages": literal([]any{"{{source.body}}"})}, "entered directly"},
		"packages text":      {map[string]Value{"packages": literal("ytscrape")}, "at most 5"},
		"too many":           {map[string]Value{"packages": literal([]any{"a", "b", "c", "d", "e", "f"})}, "at most 5"},
		"repeated":           {map[string]Value{"packages": literal([]any{"a", "a"})}, "once"},
		"long timeout":       {map[string]Value{"timeout": literal(301)}, "between 1 and 300"},
	} {
		require.ErrorContains(t, validate(test.inputs), test.reason, name)
	}
	require.NotContains(t, repeatableKinds, KindPython)
}

func TestOnlyWorkspaceAdminsWritePython(t *testing.T) {
	t.Parallel()
	s, admin := workflowTestService(t, nil)
	now := time.Now().UTC()
	for _, row := range []any{
		&models.User{ID: "editor", Email: "editor@example.com", PasswordHash: "hash", CreatedAt: now},
		&models.OrganizationMember{OrganizationID: "org", UserID: "editor", Role: models.OrganizationRoleMember, CreatedAt: now},
		&models.WorkspaceMember{WorkspaceID: "ws", UserID: "editor", Role: models.WorkspaceRoleEditor, Status: models.WorkspaceMemberStatusActive, CreatedAt: now},
		&models.UserSession{ID: "editor-session", UserID: "editor", CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour)},
	} {
		_, err := s.db.NewInsert().Model(row).Exec(t.Context())
		require.NoError(t, err)
	}
	editor := workspaceaccess.ActorFacts{UserID: "editor", SessionID: "editor-session"}
	workflow := saveTestWorkflow(t, s, admin, []Step{{ID: "text", Kind: KindFields, Inputs: map[string]Value{"fields": literal(map[string]any{"a": "b"})}}})
	save := func(actor workspaceaccess.ActorFacts, steps ...Step) error {
		saved, err := s.Save(t.Context(), actor, "ws", workflow.ID, SaveRequest{Name: "Release", ExpectedRevision: workflow.Revision, Definition: Definition{Schema: 1, Source: Source{Kind: "manual"}, Steps: steps}})
		if err == nil {
			workflow = saved
		}
		return err
	}
	require.NoError(t, save(editor, workflow.Definition.Steps...))
	branch := Step{ID: "check", Kind: KindCondition, Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")}, Then: []Step{pythonStep(nil)}}
	require.ErrorIs(t, save(editor, branch), ErrAccess)
	require.NoError(t, save(admin, branch))
}

func TestPythonPackageUsedFindsStepsInBranches(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	saveTestWorkflow(t, s, actor, []Step{{
		ID: "check", Kind: KindCondition, Inputs: map[string]Value{"left": literal("a"), "operator": literal("equals"), "right": literal("a")},
		Else: []Step{pythonStep(map[string]Value{"packages": literal([]any{"ytscrape"})})},
	}})
	used, err := PythonPackageUsed(t.Context(), s.db, "ytscrape")
	require.NoError(t, err)
	require.True(t, used)
	used, err = PythonPackageUsed(t.Context(), s.db, "requests")
	require.NoError(t, err)
	require.False(t, used)
}

func TestPythonPackageUsedByAnUnfinishedRun(t *testing.T) {
	t.Parallel()
	s, actor := workflowTestService(t, nil)
	wait := Step{ID: "wait", Kind: KindWait, Inputs: map[string]Value{"minutes": literal(10)}}
	workflow := saveTestWorkflow(t, s, actor, []Step{wait, pythonStep(map[string]Value{"packages": literal([]any{"ytscrape"})})})
	run, err := s.Start(t.Context(), actor, "ws", workflow.ID, ModeLive, map[string]any{}, workflow.Revision)
	require.NoError(t, err)
	_, err = s.Save(t.Context(), actor, "ws", workflow.ID, SaveRequest{Name: "Release", ExpectedRevision: workflow.Revision, Definition: Definition{Schema: 1, Source: Source{Kind: "manual"}, Steps: []Step{wait}}})
	require.NoError(t, err)
	used, err := PythonPackageUsed(t.Context(), s.db, "ytscrape")
	require.NoError(t, err)
	require.True(t, used)
	_, err = s.Cancel(t.Context(), actor, "ws", run.ID, run.Revision)
	require.NoError(t, err)
	used, err = PythonPackageUsed(t.Context(), s.db, "ytscrape")
	require.NoError(t, err)
	require.False(t, used)
}
