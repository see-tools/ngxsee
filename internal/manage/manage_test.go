package manage

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// tree makes sites-available/a (linked) and sites-available/b (not linked).
func tree(t *testing.T) (enabled, avail string) {
	t.Helper()
	dir := t.TempDir()
	enabled, avail = filepath.Join(dir, "sites-enabled"), filepath.Join(dir, "sites-available")
	os.MkdirAll(enabled, 0o755)
	os.MkdirAll(avail, 0o755)
	os.WriteFile(filepath.Join(avail, "a"), []byte("server { listen 80; }\n"), 0o644)
	os.WriteFile(filepath.Join(avail, "b"), []byte("server { listen 81; }\n"), 0o644)
	if err := os.Symlink(filepath.Join(avail, "a"), filepath.Join(enabled, "a")); err != nil {
		t.Fatal(err)
	}
	return enabled, avail
}

// fake is an nginx whose -t answers ok, and records what was started.
type fake struct {
	calls []string
	fail  bool
}

func (f *fake) run(name string, args ...string) (string, error) {
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	if f.fail && strings.Contains(strings.Join(args, " "), "-t") {
		return "nginx: [emerg] unexpected \"}\"", errors.New("exit status 1")
	}
	if name == "systemctl" && len(args) > 0 && args[0] == "is-active" {
		return "", errors.New("inactive")
	}
	return "ok", nil
}

func TestDisableAndEnable(t *testing.T) {
	enabled, avail := tree(t)
	f := &fake{}
	n := Nginx{Main: "/x/nginx.conf", Run: f.run}

	ch, err := Disable(enabled, filepath.Join(enabled, "a"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Apply(ch, n); !r.Done || r.Err != nil {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Lstat(filepath.Join(enabled, "a")); !os.IsNotExist(err) {
		t.Fatal("the link must be gone")
	}
	if _, err := os.Stat(filepath.Join(avail, "a")); err != nil {
		t.Fatal("the file itself must stay")
	}
	if len(f.calls) != 1 || f.calls[0] != "nginx -t -c /x/nginx.conf" {
		t.Fatalf("only nginx -t, and no reload: %v", f.calls)
	}

	ch, err = Enable(enabled, avail, "b", filepath.Join(avail, "b"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Apply(ch, n); !r.Done {
		t.Fatalf("%+v", r)
	}
	if got, _ := os.Readlink(filepath.Join(enabled, "b")); got != filepath.Join(avail, "b") {
		t.Fatalf("link -> %q", got)
	}
}

func TestFailedTestIsUndone(t *testing.T) {
	enabled, avail := tree(t)
	n := Nginx{Main: "/x/nginx.conf", Run: (&fake{fail: true}).run}

	ch, _ := Disable(enabled, filepath.Join(enabled, "a"))
	r := Apply(ch, n)
	if !r.Undone || r.Done || !strings.Contains(r.Output, "emerg") {
		t.Fatalf("%+v", r)
	}
	if got, _ := os.Readlink(filepath.Join(enabled, "a")); got != filepath.Join(avail, "a") {
		t.Fatal("the link must be back as it was")
	}

	ch, _ = Enable(enabled, avail, "b", filepath.Join(avail, "b"))
	if r := Apply(ch, n); !r.Undone {
		t.Fatalf("%+v", r)
	}
	if _, err := os.Lstat(filepath.Join(enabled, "b")); !os.IsNotExist(err) {
		t.Fatal("the new link must be removed again")
	}
}

func TestRefusals(t *testing.T) {
	enabled, avail := tree(t)
	os.WriteFile(filepath.Join(enabled, "plain"), []byte("server {}\n"), 0o644)
	cases := map[string]func() error{
		"a file, not a link":      func() error { _, err := Disable(enabled, filepath.Join(enabled, "plain")); return err },
		"not in sites-enabled":    func() error { _, err := Disable(enabled, filepath.Join(avail, "a")); return err },
		"already enabled":         func() error { _, err := Enable(enabled, avail, "a", "x"); return err },
		"a path, not a name":      func() error { _, err := Enable(enabled, avail, "../a", "x"); return err },
		"a hidden file":           func() error { _, err := Enable(enabled, avail, ".a", "x"); return err },
		"missing file":            func() error { _, err := Enable(enabled, avail, "zzz", "x"); return err },
		"no sites-enabled at all": func() error { _, err := Enable(filepath.Join(avail, "nope"), avail, "b", "x"); return err },
	}
	for name, f := range cases {
		if f() == nil {
			t.Errorf("%s: expected a refusal", name)
		}
	}
}

func TestChangedInTheMeantime(t *testing.T) {
	enabled, avail := tree(t)
	f := &fake{}
	n := Nginx{Main: "/x/nginx.conf", Run: f.run}
	ch, _ := Disable(enabled, filepath.Join(enabled, "a"))
	os.Remove(filepath.Join(enabled, "a"))
	os.Symlink(filepath.Join(avail, "b"), filepath.Join(enabled, "a"))
	if r := Apply(ch, n); r.Err == nil || r.Done {
		t.Fatalf("a link that now points elsewhere must not be removed: %+v", r)
	}
	if got, _ := os.Readlink(filepath.Join(enabled, "a")); got != filepath.Join(avail, "b") {
		t.Fatal("it was touched")
	}
	if len(f.calls) != 0 {
		t.Fatal("nothing must run")
	}
}

func TestBusy(t *testing.T) {
	enabled, _ := tree(t)
	release, err := guard(enabled)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ch, _ := Disable(enabled, filepath.Join(enabled, "a"))
	if r := Apply(ch, Nginx{Run: (&fake{}).run}); !errors.Is(r.Err, ErrBusy) {
		t.Fatalf("%+v", r)
	}
}

func TestHangupWaitsForTheChange(t *testing.T) {
	enabled, _ := tree(t)
	seen := make(chan os.Signal, 1)
	signal.Notify(seen, syscall.SIGHUP)
	defer signal.Stop(seen)
	release, err := guard(enabled)
	if err != nil {
		t.Fatal(err)
	}
	syscall.Kill(os.Getpid(), syscall.SIGHUP)
	time.Sleep(50 * time.Millisecond)
	release()
	select {
	case <-seen:
	case <-time.After(time.Second):
		t.Fatal("the held-back SIGHUP must be delivered afterwards")
	}
}

func TestReload(t *testing.T) {
	f := &fake{}
	host := Nginx{Main: DefaultConfig, Run: f.run}
	if _, err := host.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(f.calls, "; "); got != "nginx -t -c /etc/nginx/nginx.conf; systemctl is-active --quiet nginx; nginx -s reload" {
		t.Fatalf("host: %s", got)
	}

	f = &fake{}
	box := Nginx{Container: "web", Main: "/srv/nginx/nginx.conf", Run: f.run}
	box.Reload()
	if got := strings.Join(f.calls, "; "); got != "docker exec web nginx -t; docker exec web nginx -s reload" {
		t.Fatalf("docker: %s", got)
	}

	f = &fake{fail: true}
	if _, err := (Nginx{Main: DefaultConfig, Run: f.run}).Reload(); err == nil || len(f.calls) != 1 {
		t.Fatalf("a failing nginx -t must stop the reload: %v %v", err, f.calls)
	}

	f = &fake{}
	other := Nginx{Main: "/home/me/copy/nginx.conf", Run: f.run}
	if other.CanReload() {
		t.Fatal("a copy of a configuration has no nginx to reload")
	}
	if _, err := other.Reload(); err == nil || len(f.calls) != 0 {
		t.Fatal("nothing must run")
	}
}

func TestExecUsesOnlyTrustedPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if _, err := Exec("ngxsee-no-such-program"); err == nil {
		t.Fatal("expected not found")
	}
	if out, err := Exec("true"); err != nil || out != "" {
		t.Fatalf("%q %v", out, err)
	}
}
