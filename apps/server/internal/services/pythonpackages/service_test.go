package pythonpackages

import (
	"context"
	"encoding/json"
	"sync"
	"testing"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/openpost/backend/internal/testdb"
	"github.com/stretchr/testify/require"
)

type fakeRunner struct {
	files   map[string][]pythonrunner.Package
	removed []string
	remove  func() error
	ran     pythonrunner.RunRequest
	down    bool
}

func (f *fakeRunner) Info(context.Context) (pythonrunner.Info, error) {
	if f.down {
		return pythonrunner.Info{}, pythonrunner.ErrUnavailable
	}
	return pythonrunner.Info{Python: "3.12.16"}, nil
}

func (f *fakeRunner) Check(_ context.Context, requirement string) ([]pythonrunner.Package, error) {
	return f.files[requirement], nil
}
func (f *fakeRunner) Install(context.Context, []pythonrunner.Package) error { return nil }
func (f *fakeRunner) Remove(_ context.Context, files []pythonrunner.Package) error {
	if f.remove != nil {
		if err := f.remove(); err != nil {
			return err
		}
	}
	f.removed = append(f.removed, files[0].Version)
	return nil
}

func (f *fakeRunner) Run(_ context.Context, request pythonrunner.RunRequest) (pythonrunner.RunResult, error) {
	f.ran = request
	return pythonrunner.RunResult{}, nil
}

func file(name, version string) pythonrunner.Package {
	return pythonrunner.Package{Name: name, Version: version, SHA256: name + version}
}

func newService(t *testing.T) (*Service, *fakeRunner) {
	t.Helper()
	runner := &fakeRunner{files: map[string][]pythonrunner.Package{
		"YTScrape":        {file("ytscrape", "2.2.0"), file("requests", "2.34")},
		"ytscrape==2.2.0": {file("ytscrape", "2.2.0"), file("requests", "2.34")},
		"ytscrape==2.1.0": {file("ytscrape", "2.1.0"), file("requests", "2.30")},
		"other_pkg":       {file("Other_Pkg", "1.0"), file("Requests", "2.30")},
	}}
	return New(testdb.New(t), runner), runner
}

func install(t *testing.T, s *Service, requirement string) {
	t.Helper()
	check, err := s.Check(t.Context(), requirement)
	require.NoError(t, err)
	require.NoError(t, s.Install(t.Context(), requirement, check.Digest))
}

func TestInstallUsesOnlyTheCheckedFiles(t *testing.T) {
	t.Parallel()
	s, runner := newService(t)
	check, err := s.Check(t.Context(), " YTScrape ")
	require.NoError(t, err)
	require.Equal(t, "ytscrape", check.Name)
	require.Equal(t, []string{"requests 2.34"}, check.Needs)

	runner.files["ytscrape==2.2.0"][1].SHA256 = "changed"
	require.ErrorIs(t, s.Install(t.Context(), "ytscrape==2.2.0", check.Digest), ErrChanged)
	runner.files["ytscrape==2.2.0"][1].SHA256 = "requests2.34"
	require.NoError(t, s.Install(t.Context(), "ytscrape==2.2.0", check.Digest))
	require.NoError(t, s.Install(t.Context(), "ytscrape==2.2.0", check.Digest), "installing again repairs")
	status, err := s.Status(t.Context())
	require.NoError(t, err)
	require.True(t, status.Available)
	require.Len(t, status.Packages, 1)
	runner.down = true
	status, err = s.Status(t.Context())
	require.NoError(t, err)
	require.False(t, status.Available)
	require.Len(t, status.Packages, 1)
}

func TestVersionsCanBeSwitchedAndRemoved(t *testing.T) {
	t.Parallel()
	s, runner := newService(t)
	install(t, s, "ytscrape==2.1.0")
	install(t, s, "ytscrape==2.2.0")
	active := func() string {
		_, err := s.Run(t.Context(), []string{"ytscrape"}, "code", json.RawMessage("null"), time.Minute)
		require.NoError(t, err)
		return runner.ran.Environments[0][0].Version
	}
	require.Equal(t, "2.2.0", active())
	require.EqualValues(t, 60_000, runner.ran.TimeoutMS)
	require.NoError(t, s.Activate(t.Context(), "ytscrape", "2.1.0"))
	require.Equal(t, "2.1.0", active())
	require.ErrorIs(t, s.Activate(t.Context(), "ytscrape", "9"), ErrNotFound)
	require.Equal(t, "2.1.0", active(), "a failed switch changes nothing")

	require.ErrorIs(t, s.Remove(t.Context(), "ytscrape", "2.1.0", false), ErrActive)
	require.NoError(t, s.Remove(t.Context(), "ytscrape", "2.2.0", true), "a version not in use can go")
	require.ErrorIs(t, s.Remove(t.Context(), "ytscrape", "2.1.0", true), ErrUsed)
	require.NoError(t, s.Remove(t.Context(), "ytscrape", "2.1.0", false))
	require.ErrorIs(t, s.Remove(t.Context(), "ytscrape", "2.1.0", false), ErrNotFound)
	require.Equal(t, []string{"2.2.0", "2.1.0"}, runner.removed)
}

func TestPackageChangesTakeTurns(t *testing.T) {
	t.Parallel()
	s, runner := newService(t)
	install(t, s, "ytscrape==2.1.0")
	install(t, s, "ytscrape==2.2.0")
	switched := make(chan error, 1)
	early := false
	runner.remove = func() error {
		go func() { switched <- s.Activate(context.WithoutCancel(t.Context()), "ytscrape", "2.1.0") }()
		time.Sleep(300 * time.Millisecond)
		early = len(switched) > 0
		return nil
	}
	require.NoError(t, s.Remove(t.Context(), "ytscrape", "2.1.0", false))
	require.False(t, early, "switched to a version while it was being removed")
	select {
	case err := <-switched:
		require.ErrorIs(t, err, ErrNotFound)
	case <-time.After(10 * time.Second):
		t.Fatal("the switch never finished")
	}
	status, err := s.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, status.Packages, 1)
	require.True(t, status.Packages[0].Active)
}

func TestInstallsAtTheSameTimeLeaveOneActive(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	var group sync.WaitGroup
	for range 4 {
		for _, requirement := range []string{"ytscrape==2.1.0", "ytscrape==2.2.0"} {
			group.Go(func() {
				check, err := s.Check(t.Context(), requirement)
				if err == nil {
					err = s.Install(t.Context(), requirement, check.Digest)
				}
				if err != nil {
					t.Error(err)
				}
			})
		}
	}
	group.Wait()
	status, err := s.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, status.Packages, 2)
	require.NotEqual(t, status.Packages[0].Active, status.Packages[1].Active)
}

func TestARefusedRemovalKeepsThePackage(t *testing.T) {
	t.Parallel()
	s, runner := newService(t)
	install(t, s, "ytscrape==2.2.0")
	runner.remove = func() error { return &pythonrunner.RefusedError{Reason: "a script is running"} }
	require.ErrorContains(t, s.Remove(t.Context(), "ytscrape", "2.2.0", false), "running")
	status, err := s.Status(t.Context())
	require.NoError(t, err)
	require.Len(t, status.Packages, 1)
}

func TestRunNeedsInstalledPackagesThatFitTogether(t *testing.T) {
	t.Parallel()
	s, _ := newService(t)
	run := func(names ...string) error {
		_, err := s.Run(t.Context(), names, "code", json.RawMessage("null"), time.Minute)
		return err
	}
	require.NoError(t, run())
	require.ErrorContains(t, run("ytscrape"), "ytscrape is not installed")
	install(t, s, "ytscrape==2.2.0")
	install(t, s, "other_pkg")
	require.EqualError(t, run("ytscrape", "other-pkg"), "ytscrape and other-pkg need different versions of Requests; use them in separate steps")
	install(t, s, "ytscrape==2.1.0")
	require.NoError(t, run("ytscrape", "other-pkg"))
}
