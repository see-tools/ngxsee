package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ttysee/ngxsee/internal/manage"
)

// debian makes nginx.conf that includes sites-enabled/*, with "one" enabled
// through a link and "two" only in sites-available.
func debian(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{"sites-available", "sites-enabled"} {
		os.MkdirAll(filepath.Join(dir, d), 0o755)
	}
	os.WriteFile(filepath.Join(dir, "nginx.conf"), []byte("events {}\nhttp { include sites-enabled/*; }\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "sites-available/one"), []byte("server { listen 80; server_name one.test; }\nserver { listen 81; server_name one-b.test; }\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "sites-available/two"), []byte("server { listen 80; server_name two.test; }\n"), 0o644)
	if err := os.Symlink(filepath.Join(dir, "sites-available/one"), filepath.Join(dir, "sites-enabled/one")); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, "nginx.conf")
}

type recorder struct{ calls []string }

func (r *recorder) run(name string, args ...string) (string, error) {
	r.calls = append(r.calls, name+" "+strings.Join(args, " "))
	if name == "systemctl" {
		return "", os.ErrNotExist
	}
	return "syntax is ok", nil
}

func managed(t *testing.T, path string, main string) (Model, *recorder) {
	t.Helper()
	rec := &recorder{}
	m := ready(t, path, 120, 40)
	m = m.WithManager(Manager{Nginx: manage.Nginx{Main: main, Run: rec.run}})
	return m, rec
}

// run executes a command the way Bubble Tea would and feeds its message back.
func run(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	for cmd != nil {
		msg := cmd()
		if _, ok := msg.(loadedMsg); ok || msg == nil {
			mod, _ := m.Update(msg)
			return mod.(Model)
		}
		var mod tea.Model
		mod, cmd = m.Update(msg)
		m = mod.(Model)
	}
	return m
}

func press(t *testing.T, m Model, k string) Model {
	t.Helper()
	m = key(m, k)
	return m
}

func pressRun(t *testing.T, m Model, k string) Model {
	t.Helper()
	var msg tea.KeyMsg
	switch k {
	case "enter":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
	}
	mod, cmd := m.Update(msg)
	return run(t, mod.(Model), cmd)
}

func selectSite(t *testing.T, m Model, name string) Model {
	t.Helper()
	for i, r := range m.rows {
		if r.site.Name() == name {
			m.moveTo(i)
			return m
		}
	}
	t.Fatalf("no site %s", name)
	return m
}

func TestReadOnlyHasNoManageKeys(t *testing.T) {
	p := debian(t)
	m := ready(t, p, 120, 40)
	for _, k := range []string{"d", "e", "t", "R"} {
		m = key(m, k)
		if m.dlg != nil || m.busy != "" {
			t.Fatalf("%s opened something in read-only mode", k)
		}
	}
	if strings.Contains(m.View(), "disable") || !strings.Contains(m.View(), "read-only") {
		t.Fatal("read-only must say so and show no manage keys")
	}
	if _, err := os.Lstat(filepath.Join(filepath.Dir(p), "sites-enabled/one")); err != nil {
		t.Fatal("the link must stay")
	}
}

func TestDisableNeedsTheTypedName(t *testing.T) {
	p := debian(t)
	dir := filepath.Dir(p)
	m, rec := managed(t, p, p)
	if !strings.Contains(m.View(), "ngxsee · manage") {
		t.Fatal("the title must say manage")
	}
	m = selectSite(t, m, "one.test")
	m = press(t, m, "d")
	if m.dlg == nil || m.dlg.want != "one" {
		t.Fatalf("dialog: %+v", m.dlg)
	}
	v := m.View()
	if !strings.Contains(v, "one-b.test") {
		t.Fatal("every site of the file must be listed")
	}
	// y is not enough, a wrong name is not enough
	m = pressRun(t, m, "y")
	m = pressRun(t, m, "enter")
	if len(rec.calls) != 0 {
		t.Fatal("nothing may run before the name is typed")
	}
	for _, r := range "y" { // clear what was typed
		_ = r
		m = key(m, "backspace")
	}
	for _, r := range "one" {
		m = key(m, string(r))
	}
	m = pressRun(t, m, "enter")
	if _, err := os.Lstat(filepath.Join(dir, "sites-enabled/one")); !os.IsNotExist(err) {
		t.Fatal("the link must be removed")
	}
	if len(rec.calls) != 1 || !strings.HasPrefix(rec.calls[0], "nginx -t") {
		t.Fatalf("only nginx -t: %v", rec.calls)
	}
	if m.dlg == nil || m.dlg.kind != dlgResult || m.dlg.reload {
		t.Fatalf("a copy of a configuration offers no reload: %+v", m.dlg)
	}
	if !strings.Contains(eventTexts(m), "you disabled one") {
		t.Fatalf("events: %s", eventTexts(m))
	}
	m = key(m, "esc")
	if got := strings.Join(names(m), " "); strings.Contains(got, "one.test") {
		t.Fatalf("after the change the site is gone from the list: %s", got)
	}
	if !strings.Contains(eventTexts(m), "site gone: one.test") {
		t.Fatal("and the next reading notices it")
	}
}

func TestEnableFromThePickerAndReload(t *testing.T) {
	p := debian(t)
	dir := filepath.Dir(p)
	m, rec := managed(t, p, p)
	m.mgr.Nginx.Container = "web" // so that a reload is offered
	m = press(t, m, "e")
	if m.dlg == nil || m.dlg.kind != dlgPick || len(m.dlg.choices) != 1 || m.dlg.choices[0] != "two" {
		t.Fatalf("picker: %+v", m.dlg)
	}
	m = pressRun(t, m, "enter")
	if m.dlg == nil || m.dlg.kind != dlgConfirm {
		t.Fatal("a question must follow the choice")
	}
	m = pressRun(t, m, "n")
	if m.dlg != nil || len(rec.calls) != 0 {
		t.Fatal("n changes nothing")
	}
	m = pressRun(t, pressRun(t, press(t, m, "e"), "enter"), "y")
	if got, _ := os.Readlink(filepath.Join(dir, "sites-enabled/two")); got == "" {
		t.Fatal("the link must exist")
	}
	if m.dlg == nil || !m.dlg.reload {
		t.Fatalf("a reload must be offered: %+v", m.dlg)
	}
	m = pressRun(t, m, "y")
	if got := strings.Join(rec.calls, "; "); !strings.Contains(got, "docker exec web nginx -s reload") {
		t.Fatalf("calls: %s", got)
	}
	if got := strings.Join(names(m), " "); !strings.Contains(got, "two.test") {
		t.Fatalf("the new site must be in the list: %s", got)
	}
}

func TestRefusedDisableExplains(t *testing.T) {
	p := fixture(t) // sites written straight into nginx.conf
	m, rec := managed(t, p, p)
	m = press(t, m, "d")
	if m.dlg != nil || !strings.Contains(m.note, "cannot disable") {
		t.Fatalf("note %q", m.note)
	}
	m = press(t, m, "e")
	if m.dlg != nil || !strings.Contains(m.note, "nothing in") {
		t.Fatalf("note %q", m.note)
	}
	if len(rec.calls) != 0 {
		t.Fatal("nothing may run")
	}
}

func TestReloadAsksFirst(t *testing.T) {
	p := debian(t)
	m, rec := managed(t, p, p)
	m = press(t, m, "R")
	if m.dlg != nil || !strings.Contains(m.note, "reload it yourself") {
		t.Fatal("a copy of a configuration has no nginx to reload")
	}
	m.mgr.Nginx.Container = "web"
	m = pressRun(t, press(t, m, "R"), "n")
	if len(rec.calls) != 0 {
		t.Fatal("n must not reload")
	}
	m = pressRun(t, press(t, m, "R"), "y")
	if len(rec.calls) != 2 {
		t.Fatalf("nginx -t, then reload: %v", rec.calls)
	}
	if !strings.Contains(eventTexts(m), "you reloaded nginx") {
		t.Fatal("a reload is an event")
	}
}

func TestNginxTestShowsItsOutput(t *testing.T) {
	p := debian(t)
	m, _ := managed(t, p, p)
	m = pressRun(t, m, "t")
	if m.dlg == nil || !strings.Contains(m.View(), "syntax is ok") {
		t.Fatalf("view:\n%s", m.View())
	}
}

func TestKeysWaitWhileBusy(t *testing.T) {
	p := debian(t)
	m, _ := managed(t, p, p)
	m.busy = "working …"
	for _, k := range []string{"q", "d", "e", "down"} {
		mod, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)})
		m = mod.(Model)
		if cmd != nil || m.dlg != nil {
			t.Fatalf("%s did something while busy", k)
		}
	}
	if !strings.Contains(m.View(), "keys wait") {
		t.Fatal("the footer must say why keys do nothing")
	}
}

func TestQuestionIsCancelledWhenTheSiteGoes(t *testing.T) {
	p := debian(t)
	dir := filepath.Dir(p)
	m, rec := managed(t, p, p)
	m = press(t, selectSite(t, m, "one.test"), "d")
	os.Remove(filepath.Join(dir, "sites-enabled/one"))
	m = reread(t, m, p)
	if m.dlg != nil || !strings.Contains(m.note, "nothing was changed") {
		t.Fatalf("dialog %+v note %q", m.dlg, m.note)
	}
	if len(rec.calls) != 0 {
		t.Fatal("nothing may run")
	}
}
