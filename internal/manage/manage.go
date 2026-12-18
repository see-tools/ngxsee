// Package manage holds the only code in ngxsee that changes anything. It is
// used only when ngxsee is started with --manage.
//
// It never edits a file. Enabling a site creates a link in sites-enabled that
// points to a file in sites-available; disabling it removes that link. After
// each change nginx checks the configuration (nginx -t), and if the check
// fails the change is undone. nginx is reloaded only when the user asks.
package manage

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// TrustedPath is where nginx, systemctl and docker are looked up. ngxsee
// often runs as root, so the caller's PATH is not used.
const TrustedPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/snap/bin"

// DefaultConfig is the configuration that the nginx on this machine uses
// unless told otherwise. Reloading is offered on the host only for it.
const DefaultConfig = "/etc/nginx/nginx.conf"

// ErrBusy means another ngxsee is changing the same configuration.
var ErrBusy = errors.New("another ngxsee is changing this configuration, try again")

// Runner starts a program and returns what it printed. Tests replace it.
type Runner func(name string, args ...string) (string, error)

// Exec is the Runner that really starts programs, found only in TrustedPath.
func Exec(name string, args ...string) (string, error) {
	path := ""
	for _, dir := range filepath.SplitList(TrustedPath) {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() && st.Mode()&0o111 != 0 {
			path = p
			break
		}
	}
	if path == "" {
		return "", fmt.Errorf("%s not found in %s", name, TrustedPath)
	}
	cmd := exec.Command(path, args...)
	cmd.Env = []string{"PATH=" + TrustedPath, "LANG=C"}
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	done := make(chan error, 1)
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return strings.TrimSpace(out.String()), err
	case <-time.After(30 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		return strings.TrimSpace(out.String()), fmt.Errorf("%s did not finish in 30 seconds", name)
	}
}

// Nginx says how to reach the nginx that uses the configuration.
type Nginx struct {
	Container string // "" for nginx on this machine
	Main      string // the main file, on this machine
	Run       Runner
}

func (n Nginx) nginx(args ...string) (string, error) {
	if n.Container != "" {
		return n.Run("docker", append([]string{"exec", n.Container, "nginx"}, args...)...)
	}
	return n.Run("nginx", args...)
}

// Test runs nginx -t and returns its output.
func (n Nginx) Test() (string, error) {
	if n.Container != "" {
		return n.nginx("-t")
	}
	return n.nginx("-t", "-c", n.Main)
}

// CanReload reports whether ngxsee knows how to reload this nginx: the one
// in the chosen container, or the one on this machine when the configuration
// is its default one. For a copy of a configuration somewhere else there is
// no nginx to reload.
func (n Nginx) CanReload() bool {
	return n.Container != "" || filepath.Clean(n.Main) == DefaultConfig
}

// Reload checks the configuration and, only if it is good, reloads nginx:
// through systemd when nginx runs as its service, otherwise nginx -s reload.
func (n Nginx) Reload() (string, error) {
	if !n.CanReload() {
		return "", fmt.Errorf("%s is not the configuration of a running nginx that ngxsee knows; reload it yourself", n.Main)
	}
	if out, err := n.Test(); err != nil {
		return out, fmt.Errorf("nginx -t failed, nothing was reloaded: %w", err)
	}
	if n.Container == "" {
		if _, err := n.Run("systemctl", "is-active", "--quiet", "nginx"); err == nil {
			return n.Run("systemctl", "reload", "nginx")
		}
	}
	return n.nginx("-s", "reload")
}

// Change is one enable or disable, prepared from what the user saw.
type Change struct {
	Enable bool
	Link   string // the link in sites-enabled
	Target string // what the link points to, as nginx sees it
	File   string // the file in sites-available, on this machine
}

func (c Change) String() string {
	if c.Enable {
		return "link " + c.Link + " -> " + c.Target
	}
	return "remove link " + c.Link + " (it points to " + c.Target + ")"
}

// Disable prepares removing the link through which nginx reads file. It is
// refused when file is not a link in enabledDir: ngxsee does not move or
// rename files.
func Disable(enabledDir, file string) (Change, error) {
	if filepath.Dir(filepath.Clean(file)) != filepath.Clean(enabledDir) {
		return Change{}, fmt.Errorf("%s is not in %s; ngxsee only enables and disables sites through sites-enabled", file, enabledDir)
	}
	st, err := os.Lstat(file)
	if err != nil {
		return Change{}, err
	}
	if st.Mode()&os.ModeSymlink == 0 {
		return Change{}, fmt.Errorf("%s is a file, not a link; ngxsee removes only links (move the file to sites-available yourself)", file)
	}
	target, err := os.Readlink(file)
	if err != nil {
		return Change{}, err
	}
	return Change{Link: file, Target: target}, nil
}

// Enable prepares a link in enabledDir to the file name in availableDir.
// target is the path nginx will follow: the file's path as nginx sees it.
func Enable(enabledDir, availableDir, name, target string) (Change, error) {
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return Change{}, fmt.Errorf("%q is not a file name in sites-available", name)
	}
	file := filepath.Join(availableDir, name)
	if st, err := os.Stat(file); err != nil || !st.Mode().IsRegular() {
		return Change{}, fmt.Errorf("%s is not a file", file)
	}
	if st, err := os.Stat(enabledDir); err != nil || !st.IsDir() {
		return Change{}, fmt.Errorf("there is no directory %s", enabledDir)
	}
	link := filepath.Join(enabledDir, name)
	if _, err := os.Lstat(link); err == nil {
		return Change{}, fmt.Errorf("%s already exists", link)
	}
	return Change{Enable: true, Link: link, Target: target, File: file}, nil
}

// Result is what happened to a change.
type Result struct {
	Done   bool   // the change is on disk and nginx -t accepts it
	Undone bool   // the change was made, nginx -t refused it, and it was undone
	Output string // what nginx -t printed
	Err    error
}

// Apply makes the change, checks it with nginx -t and undoes it when the
// check fails. The directory is locked while it works, and a dropped SSH
// session (SIGHUP) does not stop it half way.
func Apply(c Change, n Nginx) Result {
	release, err := guard(filepath.Dir(c.Link))
	if err != nil {
		return Result{Err: err}
	}
	defer release()
	if err := c.still(); err != nil {
		return Result{Err: err}
	}
	if err := c.do(); err != nil {
		return Result{Err: err}
	}
	out, err := n.Test()
	if err == nil {
		return Result{Done: true, Output: out}
	}
	if uerr := c.undo(); uerr != nil {
		return Result{Output: out, Err: fmt.Errorf("nginx -t failed (%v) and the change could not be undone: %v; fix it by hand: %s", err, uerr, c.undoText())}
	}
	return Result{Undone: true, Output: out, Err: fmt.Errorf("nginx -t refused the change, so it was undone")}
}

// still checks that nothing changed since the change was prepared.
func (c Change) still() error {
	if c.Enable {
		if _, err := os.Lstat(c.Link); err == nil {
			return fmt.Errorf("%s appeared in the meantime; nothing was changed", c.Link)
		}
		if st, err := os.Stat(c.File); err != nil || !st.Mode().IsRegular() {
			return fmt.Errorf("%s is gone; nothing was changed", c.File)
		}
		return nil
	}
	t, err := os.Readlink(c.Link)
	if err != nil || t != c.Target {
		return fmt.Errorf("%s changed in the meantime; nothing was changed", c.Link)
	}
	return nil
}

func (c Change) do() error {
	if c.Enable {
		return os.Symlink(c.Target, c.Link)
	}
	return os.Remove(c.Link)
}

func (c Change) undo() error {
	if c.Enable {
		return os.Remove(c.Link)
	}
	return os.Symlink(c.Target, c.Link)
}

func (c Change) undoText() string {
	if c.Enable {
		return "rm " + c.Link
	}
	return "ln -s " + c.Target + " " + c.Link
}

// guard locks dir against another ngxsee and holds back SIGHUP until the
// returned function is called.
func guard(dir string) (func(), error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrBusy
		}
		return nil, fmt.Errorf("lock %s: %w", dir, err)
	}
	hup := make(chan os.Signal, 1)
	signal.Notify(hup, syscall.SIGHUP)
	return func() {
		f.Close()
		signal.Stop(hup)
		select {
		case <-hup:
			_ = syscall.Kill(os.Getpid(), syscall.SIGHUP)
		default:
		}
	}, nil
}
