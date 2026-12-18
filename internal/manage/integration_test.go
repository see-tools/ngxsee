//go:build integration

package manage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestIntegration disables and enables a site with a real nginx -t, and
// checks that a site nginx refuses is undone. CI runs it as root:
//
//	go test -c -tags integration -o /tmp/manage.test ./internal/manage
//	sudo /tmp/manage.test -test.run Integration -test.v
func TestIntegration(t *testing.T) {
	if _, err := Exec("nginx", "-v"); err != nil {
		t.Skip("nginx is not installed:", err)
	}
	dir := t.TempDir()
	enabled, avail := filepath.Join(dir, "sites-enabled"), filepath.Join(dir, "sites-available")
	os.MkdirAll(enabled, 0o755)
	os.MkdirAll(avail, 0o755)
	main := filepath.Join(dir, "nginx.conf")
	conf := "pid " + dir + "/nginx.pid;\nerror_log " + dir + "/error.log;\nevents {}\nhttp {\n  access_log off;\n  include " + enabled + "/*;\n}\n"
	os.WriteFile(main, []byte(conf), 0o644)
	os.WriteFile(filepath.Join(avail, "good"), []byte("server { listen 127.0.0.1:18080; server_name good.test; }\n"), 0o644)
	os.WriteFile(filepath.Join(avail, "broken"), []byte("server { listen 127.0.0.1:18081; nonsense_directive on; }\n"), 0o644)
	n := Nginx{Main: main, Run: Exec}

	ch, err := Enable(enabled, avail, "good", filepath.Join(avail, "good"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Apply(ch, n); !r.Done {
		t.Fatalf("enable good: %+v", r)
	}

	ch, _ = Enable(enabled, avail, "broken", filepath.Join(avail, "broken"))
	r := Apply(ch, n)
	if !r.Undone || !strings.Contains(r.Output, "nonsense_directive") {
		t.Fatalf("a broken site must be undone: %+v", r)
	}
	if _, err := os.Lstat(filepath.Join(enabled, "broken")); !os.IsNotExist(err) {
		t.Fatal("the broken link must be gone")
	}

	ch, err = Disable(enabled, filepath.Join(enabled, "good"))
	if err != nil {
		t.Fatal(err)
	}
	if r := Apply(ch, n); !r.Done {
		t.Fatalf("disable good: %+v", r)
	}
	if out, err := n.Test(); err != nil {
		t.Fatalf("the configuration must still pass: %v\n%s", err, out)
	}
}
