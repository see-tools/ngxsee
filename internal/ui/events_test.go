package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ttysee/ngxsee/internal/nginx"
)

func reread(t *testing.T, m Model, path string) Model {
	t.Helper()
	r, err := Load(path, time.Now())
	mod, _ := m.Update(loadedMsg{r, err})
	return mod.(Model)
}

func eventTexts(m Model) string {
	var out []string
	for _, e := range m.events {
		out = append(out, e.text)
	}
	return strings.Join(out, "\n")
}

func TestNoEventsWhenNothingChanged(t *testing.T) {
	p := fixture(t)
	m := ready(t, p, 120, 40)
	m = reread(t, reread(t, m, p), p)
	if len(m.events) != 0 {
		t.Fatalf("the first reading and an equal one are not changes:\n%s", eventTexts(m))
	}
	if strings.Contains(m.View(), "Events · since") {
		t.Fatal("the Events panel appears only when there are events")
	}
}

func TestEventsForSitesCertsAndFiles(t *testing.T) {
	p := fixture(t)
	dir := filepath.Dir(p)
	m := ready(t, p, 120, 50)

	conf, _ := os.ReadFile(p)
	// a new site in a new file, one site gone, and a renewed certificate
	os.WriteFile(filepath.Join(dir, "extra.conf"), []byte("server { listen 8080; server_name new.test; }\n"), 0o644)
	s := strings.Replace(string(conf), "http {", "http {\n  include "+dir+"/extra.conf;", 1)
	s = strings.Replace(s, "  server { listen 443 ssl; server_name nocert.test; }\n", "", 1)
	os.WriteFile(p, []byte(s), 0o644)
	makeCert(t, filepath.Join(dir, "ssl/soon.crt"), 90, "soon.test")

	m = reread(t, m, p)
	got := eventTexts(m)
	for _, want := range []string{"site added: new.test", "site gone: nocert.test", "certificate renewed: soon.test", "file now read: " + filepath.Join(dir, "extra.conf")} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "good.test") {
		t.Errorf("a site that only moved down in its file did not change:\n%s", got)
	}
	if !strings.Contains(m.View(), "Events · since ngxsee started") {
		t.Error("the Events panel must be shown")
	}
}

func TestEventsForReadErrors(t *testing.T) {
	p := fixture(t)
	m := ready(t, p, 120, 40)
	conf, _ := os.ReadFile(p)
	os.Remove(p)
	m = reread(t, m, p)
	m = reread(t, m, p) // the same error twice is one event
	os.WriteFile(p, conf, 0o644)
	m = reread(t, m, p)
	got := eventTexts(m)
	if strings.Count(got, "cannot be read") != 1 || !strings.Contains(got, "can be read again") {
		t.Fatalf("%s", got)
	}
}

func TestEventListIsBoundedAndNeverShared(t *testing.T) {
	var list, older []event
	for i := 0; i < maxEvents*2; i++ {
		list = record(list, event{text: itoa(i)})
		if i == maxEvents/2 {
			older = list
		}
	}
	if len(list) != maxEvents || list[len(list)-1].text != itoa(maxEvents*2-1) {
		t.Fatalf("%d events", len(list))
	}
	if len(older) != maxEvents/2+1 || older[0].text != "0" {
		t.Fatal("an older list was changed")
	}
}

func TestChangesIgnoresNil(t *testing.T) {
	if changes(nil, &nginx.Report{}) != nil || changes(&nginx.Report{}, nil) != nil {
		t.Fatal("no reading, no change")
	}
}

// On a window of ordinary height the events must be visible even when the
// certificates would fill the rest.
func TestEventsShownBeforeCertificates(t *testing.T) {
	p := fixture(t)
	m := ready(t, p, 120, 30)
	m.events = record(m.events, event{at: timeNow(), text: "certificate renewed: soon.test"})
	v := m.View()
	if !strings.Contains(v, "Events · since ngxsee started") || !strings.Contains(v, "certificate renewed") {
		t.Fatalf("events must be on screen:\n%s", v)
	}
}
