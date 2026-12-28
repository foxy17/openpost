// Package pythonpackages owns the Python packages an instance administrator
// installed for workflow steps, and runs scripts with them.
package pythonpackages

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/openpost/backend/internal/pythonrunner"
	"github.com/uptrace/bun"
)

var (
	ErrNotFound = errors.New("this package version is not installed")
	ErrChanged  = errors.New("the package changed since you checked it; check it again")
	ErrActive   = errors.New("switch to another version before removing this one")
	ErrUsed     = errors.New("a workflow uses this package")
)

// Runner is the separate container that installs packages and runs scripts.
type Runner interface {
	Info(ctx context.Context) (pythonrunner.Info, error)
	Check(ctx context.Context, requirement string) ([]pythonrunner.Package, error)
	Install(ctx context.Context, packages []pythonrunner.Package) error
	Remove(ctx context.Context, packages []pythonrunner.Package) error
	Run(ctx context.Context, request pythonrunner.RunRequest) (pythonrunner.RunResult, error)
}

type Service struct {
	db     *bun.DB
	runner Runner
}

func New(db *bun.DB, runner Runner) *Service { return &Service{db: db, runner: runner} }

type packageRecord struct {
	bun.BaseModel `bun:"table:python_packages"`
	Name          string                 `bun:",pk"`
	Version       string                 `bun:",pk"`
	Files         []pythonrunner.Package `bun:"type:jsonb"`
	Active        bool
	CreatedAt     time.Time
}

type PythonPackage struct {
	Name      string    `json:"name"`
	Version   string    `json:"version"`
	Active    bool      `json:"active" doc:"Steps use this version"`
	Needs     []string  `json:"needs" doc:"The packages installed along with it"`
	CreatedAt time.Time `json:"created_at"`
}

type PythonStatus struct {
	Available bool            `json:"available" doc:"The Python runner answers"`
	Python    string          `json:"python,omitempty" doc:"The runner's Python version"`
	Packages  []PythonPackage `json:"packages"`
}

// PythonPackageCheck is what an installation would add.
type PythonPackageCheck struct {
	Name    string   `json:"name"`
	Version string   `json:"version"`
	Needs   []string `json:"needs" doc:"The packages installed along with it"`
	Digest  string   `json:"digest" doc:"Send this back to install exactly these files"`
}

func (s *Service) Status(ctx context.Context) (PythonStatus, error) {
	records := []packageRecord{}
	if err := s.db.NewSelect().Model(&records).Order("name", "created_at DESC").Scan(ctx); err != nil {
		return PythonStatus{}, err
	}
	status := PythonStatus{Packages: make([]PythonPackage, 0, len(records))}
	for _, record := range records {
		status.Packages = append(status.Packages, PythonPackage{Name: record.Name, Version: record.Version, Active: record.Active, Needs: needs(record.Files), CreatedAt: record.CreatedAt})
	}
	if info, err := s.runner.Info(ctx); err == nil {
		status.Available, status.Python = true, info.Python
	}
	return status, nil
}

// needs names everything after the requested package, which comes first.
func needs(files []pythonrunner.Package) []string {
	names := make([]string, 0, len(files))
	for _, file := range files[1:] {
		names = append(names, file.Name+" "+file.Version)
	}
	return names
}

func (s *Service) Check(ctx context.Context, requirement string) (PythonPackageCheck, error) {
	files, err := s.resolve(ctx, requirement)
	if err != nil {
		return PythonPackageCheck{}, err
	}
	return PythonPackageCheck{Name: packageName(files[0].Name), Version: files[0].Version, Needs: needs(files), Digest: pythonrunner.Digest(files)}, nil
}

func (s *Service) resolve(ctx context.Context, requirement string) ([]pythonrunner.Package, error) {
	files, err := s.runner.Check(ctx, strings.TrimSpace(requirement))
	if err == nil && len(files) == 0 {
		err = errors.New("the Python runner found no package")
	}
	return files, err
}

// Install adds exactly the files that were checked and makes steps use them.
func (s *Service) Install(ctx context.Context, requirement, digest string) error {
	files, err := s.resolve(ctx, requirement)
	if err != nil {
		return err
	}
	if pythonrunner.Digest(files) != digest {
		return ErrChanged
	}
	record := packageRecord{Name: packageName(files[0].Name), Version: files[0].Version, Files: files, CreatedAt: time.Now().UTC()}
	return s.change(ctx, func(ctx context.Context, tx bun.Tx) error {
		if err := s.runner.Install(ctx, files); err != nil {
			return err
		}
		if _, err := tx.NewInsert().Model(&record).On("CONFLICT (name, version) DO UPDATE").Set("files = EXCLUDED.files").Exec(ctx); err != nil {
			return err
		}
		return activate(ctx, tx, record.Name, record.Version)
	})
}

// change runs one package change at a time, so the runner's files and the rows
// that name them always agree.
func (s *Service) change(ctx context.Context, apply func(context.Context, bun.Tx) error) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('openpost:python-packages', 0))"); err != nil {
			return err
		}
		return apply(ctx, tx)
	})
}

// Activate makes steps use another installed version from their next run.
func (s *Service) Activate(ctx context.Context, name, version string) error {
	return s.change(ctx, func(ctx context.Context, tx bun.Tx) error {
		return activate(ctx, tx, name, version)
	})
}

func activate(ctx context.Context, tx bun.Tx, name, version string) error {
	if _, err := tx.NewUpdate().Model((*packageRecord)(nil)).Set("active = false").Where("name = ? AND active", name).Exec(ctx); err != nil {
		return err
	}
	result, err := tx.NewUpdate().Model((*packageRecord)(nil)).Set("active = true").Where("name = ? AND version = ?", name, version).Exec(ctx)
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return errors.Join(ErrNotFound, err)
	}
	return nil
}

// Remove forgets one version. used says whether a workflow imports the package.
// A refusal by the runner keeps it.
func (s *Service) Remove(ctx context.Context, name, version string, used bool) error {
	return s.change(ctx, func(ctx context.Context, tx bun.Tx) error {
		versions := []packageRecord{}
		if err := tx.NewSelect().Model(&versions).Where("name = ?", name).Scan(ctx); err != nil {
			return err
		}
		index := slices.IndexFunc(versions, func(record packageRecord) bool { return record.Version == version })
		if index < 0 {
			return ErrNotFound
		}
		record := versions[index]
		if record.Active && len(versions) > 1 {
			return ErrActive
		}
		if record.Active && used {
			return ErrUsed
		}
		if _, err := tx.NewDelete().Model(&record).WherePK().Exec(ctx); err != nil {
			return err
		}
		return s.runner.Remove(ctx, record.Files)
	})
}

// Run executes a script with the active version of each named package.
func (s *Service) Run(ctx context.Context, names []string, code string, input json.RawMessage, timeout time.Duration) (pythonrunner.RunResult, error) {
	environments, err := s.environments(ctx, names)
	if err != nil {
		return pythonrunner.RunResult{}, err
	}
	return s.runner.Run(ctx, pythonrunner.RunRequest{Code: code, Input: input, Environments: environments, TimeoutMS: timeout.Milliseconds()})
}

func (s *Service) environments(ctx context.Context, names []string) ([][]pythonrunner.Package, error) {
	environments := make([][]pythonrunner.Package, 0, len(names))
	type owner struct{ name, version string }
	shared := map[string]owner{}
	for _, name := range names {
		record := packageRecord{}
		err := s.db.NewSelect().Model(&record).Where("name = ? AND active", name).Limit(1).Scan(ctx)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("the Python package %s is not installed; an instance administrator can add it in Settings", name)
		}
		if err != nil {
			return nil, err
		}
		for _, file := range record.Files {
			key := packageName(file.Name)
			if other, seen := shared[key]; seen && other.version != file.Version {
				return nil, fmt.Errorf("%s and %s need different versions of %s; use them in separate steps", other.name, name, file.Name)
			}
			shared[key] = owner{name, file.Version}
		}
		environments = append(environments, record.Files)
	}
	return environments, nil
}

var separators = regexp.MustCompile(`[-_.]+`)

// packageName writes a name the way PyPI compares names.
func packageName(name string) string {
	return separators.ReplaceAllString(strings.ToLower(name), "-")
}
