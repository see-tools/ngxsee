//go:build linux

package main

import (
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	o, err := parseArgs(nil)
	if err != nil || o.path != defaultConfig || o.status {
		t.Fatalf("defaults: %+v %v", o, err)
	}
	o, err = parseArgs([]string{"--json", "/srv/nginx"})
	if err != nil || !o.json || !o.status || o.path != "/srv/nginx" {
		t.Fatalf("--json implies --status: %+v %v", o, err)
	}
	bad := map[string][]string{
		"flag after the path": {"/etc/nginx", "--json"},
		"two paths":           {"a", "b"},
		"unknown flag":        {"-x"},
		"manage only reads":   {"--manage", "--status"},
		"manage with json":    {"-m", "--json"},
		"manage with map":     {"-m", "--map", "/etc/nginx=/tmp"},
		"container needs -d":  {"--container", "web"},
	}
	for name, args := range bad {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
	for _, h := range []string{"-h", "--help"} {
		if _, err := parseArgs([]string{h}); !errors.Is(err, flag.ErrHelp) {
			t.Errorf("%s must ask for help, got %v", h, err)
		}
	}
}

// The help text is written by hand, so it must not drift from the flags.
func TestHelpMentionsEveryFlag(t *testing.T) {
	var o options
	fs := newFlagSet(&o)
	fs.VisitAll(func(f *flag.Flag) {
		want := "--" + f.Name
		if len(f.Name) == 1 {
			want = "-" + f.Name + ","
		}
		if !strings.Contains(usageText, want) {
			t.Errorf("--%s is not in the help", f.Name)
		}
	})
	for _, l := range strings.Split(usageText, "\n") {
		if len(l) > 90 {
			t.Errorf("help line is too long: %q", l)
		}
	}
	if !strings.Contains(usageText, "Exit status") {
		t.Error("the help must list exit codes")
	}
}

func TestManageFlag(t *testing.T) {
	for _, args := range [][]string{{"-m"}, {"--manage"}, {"-dm"}, {"-md"}, {"-d", "-m", "--container", "web"}} {
		o, err := parseArgs(args)
		if err != nil || !o.manage {
			t.Errorf("%v: %+v %v", args, o, err)
		}
	}
	if o, _ := parseArgs([]string{"-dm"}); !o.docker {
		t.Error("-dm is -d -m")
	}
	if o, err := parseArgs(nil); err != nil || o.manage {
		t.Fatal("the default is read-only")
	}
	if got := splitShort([]string{"-dm", "--", "-dm"}); strings.Join(got, " ") != "-d -m -- -dm" {
		t.Errorf("nothing after -- is split: %v", got)
	}
}

func TestCheckImpliesStatus(t *testing.T) {
	o, err := parseArgs([]string{"--check", "/srv/nginx"})
	if err != nil || !o.check || !o.status || o.json {
		t.Fatalf("%+v %v", o, err)
	}
	if o, _ = parseArgs([]string{"--check", "--json"}); !o.check || !o.json {
		t.Fatalf("--check works with --json: %+v", o)
	}
	for _, want := range []string{"0 no warnings", "1 warnings", "2 it could not read"} {
		if !strings.Contains(usageText, want) {
			t.Errorf("the help must explain the exit status of --check: %q", want)
		}
	}
}

// The man page is written by hand too: every flag and key must be in it.
func TestManPageMentionsEveryFlag(t *testing.T) {
	raw, err := os.ReadFile("man/ngxsee.1")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(raw), `\-`, "-")
	for _, f := range []string{"--status", "--json", "--check", "--docker", "--container", "--map", "--version", "--help", "--manage", "-d", "-h", "-m"} {
		if !strings.Contains(page, f) {
			t.Errorf("%s is not in the man page", f)
		}
	}
	lines := strings.Split(string(raw), "\n")
	hasLine := func(want string) bool {
		for _, l := range lines {
			if l == want {
				return true
			}
		}
		return false
	}
	for _, k := range []string{"f", "e", "d", "t", "R"} {
		if !hasLine(".B " + k) {
			t.Errorf("the key %s is not in the man page", k)
		}
	}
	for _, sec := range []string{".SH EXIT STATUS", ".SH MANAGE", ".SH LOGS", ".SH TRADEMARKS"} {
		if !hasLine(sec) {
			t.Errorf("the man page lacks %q", sec)
		}
	}
}

func TestMapFlag(t *testing.T) {
	dir := t.TempDir()
	o, err := parseArgs([]string{"--map", "/etc/nginx=" + dir, "--map", "/etc/letsencrypt=" + dir, "x"})
	if err != nil || len(o.maps) != 2 || o.maps[0].To != dir {
		t.Fatalf("%+v %v", o, err)
	}
	for _, bad := range []string{"nonsense", "rel=/tmp", "/a=rel", "/=" + dir, "/etc/nginx=/no/such/dir/ngxsee"} {
		if _, err := parseArgs([]string{"--map", bad}); err == nil {
			t.Errorf("--map %q should be refused", bad)
		}
	}
}

func TestDockerArgs(t *testing.T) {
	o, err := parseArgs([]string{"-d", "--container", "web", "--json"})
	if err != nil || !o.docker || o.container != "web" || o.path != "" || !o.status {
		t.Fatalf("%+v %v", o, err)
	}
	if o, _ = parseArgs([]string{"--docker"}); o.path != "" {
		t.Fatal("with -d the path is found from the container, not defaulted")
	}
}

func TestAskDocker(t *testing.T) {
	for in, want := range map[string]bool{"y\n": true, "YES\n": true, "\n": false, "n\n": false, "": false, "yeah\n": false} {
		var out strings.Builder
		if got := askDocker(strings.NewReader(in), &out); got != want {
			t.Errorf("%q: got %v", in, got)
		}
		if !strings.Contains(out.String(), "[y/N]") {
			t.Error("the question must show that no is the default")
		}
	}
}

func TestExplicitPath(t *testing.T) {
	o, _ := parseArgs(nil)
	if explicitPath(o) != "" {
		t.Fatal("the default is not an explicit path")
	}
	o, _ = parseArgs([]string{defaultConfig})
	if explicitPath(o) != defaultConfig {
		t.Fatal("a path the user typed is explicit even if it equals the default")
	}
}

// After "yes" the default /etc/nginx/nginx.conf must not be passed on as if the
// user had typed it: it does not exist here, the container's mounts say where
// the configuration is.
func TestWithDockerForgetsTheDefaultPath(t *testing.T) {
	o, _ := parseArgs(nil)
	if o = withDocker(o); !o.docker || o.path != "" {
		t.Fatalf("%+v", o)
	}
}
