package sandbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/openpost/backend/internal/pythonrunner"
)

const installerUID = 2000

var (
	requirementPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(\[[A-Za-z0-9._,-]+\])?(==[A-Za-z0-9.!+_-]+)?$`)
	namePattern        = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	versionPattern     = regexp.MustCompile(`^[A-Za-z0-9.!+_-]+$`)
	hashPattern        = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// pipReport is the part of pip's installation report that pins a wheel.
type pipReport struct {
	Install []struct {
		Requested bool `json:"requested"`
		Metadata  struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"metadata"`
		Download struct {
			Archive struct {
				Hashes map[string]string `json:"hashes"`
			} `json:"archive_info"`
		} `json:"download_info"`
	} `json:"install"`
}

// Check lists the wheels a package needs. Only wheels are allowed, because
// building anything else would run the package's own code during installation.
func (r *Runner) Check(ctx context.Context, requirement string) ([]pythonrunner.Package, error) {
	if !requirementPattern.MatchString(requirement) {
		return nil, refuse("enter a package name, such as requests or requests==2.32.5")
	}
	if err := r.lockInstaller(ctx); err != nil {
		return nil, err
	}
	defer r.unlockInstaller()
	output, err := r.pip(ctx, "--dry-run", "--ignore-installed", "--report", "-", "--", requirement)
	if err != nil {
		return nil, err
	}
	var report pipReport
	if err := json.Unmarshal(output, &report); err != nil {
		return nil, err
	}
	var requested, needed []pythonrunner.Package
	for _, item := range report.Install {
		pinned := pythonrunner.Package{Name: item.Metadata.Name, Version: item.Metadata.Version, SHA256: item.Download.Archive.Hashes["sha256"]}
		if item.Requested {
			requested = append(requested, pinned)
		} else {
			needed = append(needed, pinned)
		}
	}
	slices.SortFunc(needed, func(a, b pythonrunner.Package) int { return strings.Compare(a.Name, b.Name) })
	packages := append(requested, needed...)
	return packages, validatePackages(packages)
}

func validatePackages(packages []pythonrunner.Package) error {
	if len(packages) == 0 {
		return refuse("no packages to install")
	}
	for _, item := range packages {
		if !namePattern.MatchString(item.Name) || !versionPattern.MatchString(item.Version) || !hashPattern.MatchString(item.SHA256) {
			return refuse("a package has no exact version and hash")
		}
	}
	return nil
}

// ensure returns the folder of a pinned package set and installs it when it is
// missing, such as after the runner moved to another server or Python version.
func (r *Runner) ensure(ctx context.Context, packages []pythonrunner.Package) (string, error) {
	if err := validatePackages(packages); err != nil {
		return "", err
	}
	folder := r.folder(packages)
	if exists(folder) {
		return folder, nil
	}
	if err := r.lockInstaller(ctx); err != nil {
		return "", err
	}
	defer r.unlockInstaller()
	if exists(folder) {
		return folder, nil
	}
	// The finished folder appears in one step, so a script never sees half of it.
	staging := filepath.Join(r.packages, "installing")
	if err := makeFolder(staging, installerUID, 0o755); err != nil {
		return "", err
	}
	requirements := filepath.Join(r.packages, "requirements.txt")
	if err := os.WriteFile(requirements, []byte(pythonrunner.Requirements(packages)), 0o644); err != nil {
		return "", err
	}
	if _, err := r.pip(ctx, "--no-deps", "--require-hashes", "--target", staging, "-r", requirements); err != nil {
		r.clean(staging)
		return "", err
	}
	return folder, os.Rename(staging, folder)
}

func (r *Runner) Install(ctx context.Context, packages []pythonrunner.Package) error {
	_, err := r.ensure(ctx, packages)
	return err
}

func (r *Runner) Remove(ctx context.Context, packages []pythonrunner.Package) error {
	if err := validatePackages(packages); err != nil {
		return err
	}
	if err := r.lockInstaller(ctx); err != nil {
		return err
	}
	defer r.unlockInstaller()
	if !r.scripts.TryLock() {
		return refuse("a Python script is running; try again when it has finished")
	}
	defer r.scripts.Unlock()
	// Out of the way first, so stopping halfway cannot leave a broken folder.
	removing := filepath.Join(r.packages, "removing")
	if err := removeFolder(removing, installerUID); err != nil {
		return err
	}
	if err := os.Rename(r.folder(packages), removing); errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	return removeFolder(removing, installerUID)
}

// folder depends on the Python version, because some wheels only fit one.
func (r *Runner) folder(packages []pythonrunner.Package) string {
	return filepath.Join(r.packages, "py"+r.version+"-"+pythonrunner.Digest(packages))
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func (r *Runner) lockInstaller(ctx context.Context) error {
	select {
	case r.installer <- struct{}{}:
		return nil
	case <-ctx.Done():
		return refuse("another package is still being installed; try again")
	}
}

func (r *Runner) unlockInstaller() { <-r.installer }

// clean ends what the installer left. Its folders are emptied again before use,
// so a problem here does not change the answer.
func (r *Runner) clean(folder string) {
	if err := sweep(installerUID, folder); err != nil {
		log.Printf("clean up after an installation: %v", err)
	}
}

// pip runs one installer command. The caller holds the installer lock.
func (r *Runner) pip(ctx context.Context, args ...string) ([]byte, error) {
	home := filepath.Join(r.packages, "pip")
	if err := makeFolder(home, installerUID, 0o700); err != nil {
		return nil, err
	}
	defer r.clean(home)
	args = append([]string{"-I", "-m", "pip", "install", "--quiet", "--isolated", "--no-input", "--no-cache-dir", "--disable-pip-version-check", "--only-binary=:all:"}, args...)
	var output bytes.Buffer
	problems := &tail{limit: 2000}
	cmd := command(ctx, installerUID, home, r.python, args...)
	cmd.Stdout, cmd.Stderr = &output, problems
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, refuse("the installation took too long; try again")
	}
	if err != nil {
		return nil, refuse(pipReason(string(problems.data)))
	}
	return output.Bytes(), nil
}

// pipReason turns pip's output into one sentence.
func pipReason(output string) string {
	for line := range strings.Lines(output) {
		line = strings.TrimSpace(line)
		if strings.Contains(line, "DO NOT MATCH THE HASHES") {
			return "PyPI now offers different files for this package; check it again."
		}
		if strings.Contains(line, "No matching distribution found") {
			return "PyPI has no ready-made wheel for this package and version. Packages that must be built during installation are not supported."
		}
	}
	lines := strings.Split(strings.TrimSpace(output), "\n")
	return "pip could not finish: " + strings.TrimPrefix(strings.TrimSpace(lines[len(lines)-1]), "ERROR: ")
}
