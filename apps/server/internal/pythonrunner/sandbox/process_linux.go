package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// SweepCommand makes this program clean up after a script instead of serving.
const SweepCommand = "sweep"

// command prepares a program that runs as one unprivileged user, in its own
// process group, with nothing from this process's environment.
func command(ctx context.Context, uid uint32, home string, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = home
	cmd.Env = []string{
		"PATH=/usr/local/bin:/usr/bin:/bin", "LANG=C.UTF-8", "HOME=" + home, "TMPDIR=" + home,
		"HTTPS_PROXY=" + ProxyURL, "https_proxy=" + ProxyURL,
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: uid, Gid: uid}, Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	// A process that left the group can hold the output open. Stop waiting for
	// it: the sweep that follows ends every process of this user.
	cmd.WaitDelay = time.Second
	return cmd
}

// makeFolder gives a user an empty folder, replacing one that a stopped runner
// left behind.
func makeFolder(path string, uid uint32, mode os.FileMode) error {
	if err := removeFolder(path, uid); err != nil {
		return err
	}
	return errors.Join(os.Mkdir(path, mode), os.Chown(path, int(uid), int(uid)))
}

func removeFolder(path string, uid uint32) error {
	if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return sweep(uid, path)
}

// sweep ends every process of a user and removes a folder it owns. This
// process may not read another user's files, so the user's own identity does it.
func sweep(uid uint32, folder string) error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	// A hostile script can kill the first sweeper before it acts.
	for range 5 {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		cmd := command(ctx, uid, "/", self, SweepCommand, folder)
		err = cmd.Run()
		cancel()
		if err == nil {
			return os.Remove(folder)
		}
	}
	return fmt.Errorf("clean up after user %d: %w", uid, err)
}

// Sweep is what the sweep command does, already running as the user.
func Sweep(folder string) error {
	// Minus one means every process this user may signal, except this one.
	if err := syscall.Kill(-1, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
		return err
	}
	_ = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if entry != nil && entry.IsDir() {
			return os.Chmod(path, 0o700)
		}
		return err
	})
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := os.RemoveAll(filepath.Join(folder, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

// tail keeps the end of what a script printed.
type tail struct {
	limit int
	data  []byte
}

func (t *tail) Write(data []byte) (int, error) {
	t.data = append(t.data, data...)
	if extra := len(t.data) - t.limit; extra > 0 {
		t.data = append(t.data[:0], t.data[extra:]...)
	}
	return len(data), nil
}
