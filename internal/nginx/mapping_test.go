package nginx

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestUnmap(t *testing.T) {
	c := &Config{Maps: sortMaps([]Mapping{{"/etc/nginx", "/srv/conf"}, {"/etc/nginx/sites-available", "/srv/avail"}})}
	cases := map[string]string{
		"/srv/avail/x":     "/etc/nginx/sites-available/x",
		"/srv/conf/x.conf": "/etc/nginx/x.conf",
		"/srv/conf":        "/etc/nginx",
	}
	for in, want := range cases {
		if got, ok := c.Unmap(in); !ok || got != want {
			t.Errorf("%s: %q %v, want %q", in, got, ok, want)
		}
	}
	if _, ok := c.Unmap("/srv/other/x"); ok {
		t.Error("a path no mapping covers cannot be seen in the container")
	}
	if got, ok := (&Config{}).Unmap("/a/b"); !ok || got != "/a/b" {
		t.Error("without mappings the path is the same")
	}
}

// In Docker a link in sites-enabled points to the path inside the container.
// On this machine it is followed through the mappings, and the site is still
// named by the link.
func TestContainerLinkIsFollowedThroughTheMapping(t *testing.T) {
	dir := t.TempDir()
	conf, avail := filepath.Join(dir, "conf"), filepath.Join(dir, "avail")
	os.MkdirAll(filepath.Join(conf, "sites-enabled"), 0o755)
	os.MkdirAll(avail, 0o755)
	os.WriteFile(filepath.Join(conf, "nginx.conf"), []byte("http { include /etc/nginx/sites-enabled/*; }\n"), 0o644)
	os.WriteFile(filepath.Join(avail, "x"), []byte("server { listen 80; server_name x.test; }\n"), 0o644)
	link := filepath.Join(conf, "sites-enabled", "x")
	if err := os.Symlink("/etc/nginx/sites-available/x", link); err != nil {
		t.Fatal(err)
	}
	c, err := Load(filepath.Join(conf, "nginx.conf"), Mapping{"/etc/nginx", conf}, Mapping{"/etc/nginx/sites-available", avail})
	if err != nil {
		t.Fatal(err)
	}
	r := Inspect(c, time.Now())
	if len(r.Sites) != 1 || r.Sites[0].Name() != "x.test" || r.Sites[0].File != link {
		t.Fatalf("sites: %+v problems: %+v", r.Sites, c.Problems)
	}
}
