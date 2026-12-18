package ui

import (
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/ttysee/ngxsee/internal/manage"
	"github.com/ttysee/ngxsee/internal/nginx"
)

// Manager is what the screen needs to change anything. Without it (the
// default) the keys below are not registered and nothing is ever started.
type Manager struct {
	Nginx manage.Nginx
	Apply func(manage.Change, manage.Nginx) manage.Result // manage.Apply; tests replace it
}

// WithManager switches the screen to --manage.
func (m Model) WithManager(g Manager) Model {
	if g.Apply == nil {
		g.Apply = manage.Apply
	}
	m.mgr = &g
	return m
}

type dialogKind int

const (
	dlgConfirm dialogKind = iota // y / n, or type a name and Enter
	dlgPick                      // choose a file from a list
	dlgResult                    // what happened; Enter or Esc closes it
)

// dialog is the one question or answer on the screen. While it is open every
// key goes to it.
type dialog struct {
	kind    dialogKind
	title   string
	lines   []string
	want    string // the text the user has to type; "" means y / n
	typed   string
	choices []string
	choice  int
	file    string              // the file the question is about: it must still be there
	yes     func(Model) tea.Cmd // what y (or the typed name) does
	reload  bool                // a result that offers to reload nginx
}

type doneMsg struct {
	what   string
	result manage.Result
	reload bool // offer a reload afterwards
}

type nginxMsg struct {
	what string
	out  string
	err  error
}

// manageKey handles the keys that exist only with --manage.
func (m Model) manageKey(k string) (Model, tea.Cmd, bool) {
	if m.mgr == nil {
		return m, nil, false
	}
	switch k {
	case "d":
		return m.askDisable(), nil, true
	case "e":
		return m.askEnable(), nil, true
	case "t":
		m.busy = "nginx -t …"
		return m, m.runNginx("nginx -t", m.mgr.Nginx.Test), true
	case "R":
		if !m.mgr.Nginx.CanReload() {
			m.note = "ngxsee does not know which nginx uses " + m.path + "; reload it yourself"
			return m, nil, true
		}
		m.dlg = &dialog{kind: dlgConfirm, title: "Reload nginx?", lines: []string{
			"nginx -t checks the configuration first; nginx is reloaded only if it passes.",
			"Reload: " + m.reloadText(),
		}, yes: func(m Model) tea.Cmd { return m.runNginx("reload", m.mgr.Nginx.Reload) }}
		return m, nil, true
	}
	return m, nil, false
}

func (m Model) reloadText() string {
	if c := m.mgr.Nginx.Container; c != "" {
		return "docker exec " + c + " nginx -s reload"
	}
	return "systemctl reload nginx (or nginx -s reload when nginx is not a systemd service)"
}

func (m Model) runNginx(what string, f func() (string, error)) tea.Cmd {
	return func() tea.Msg {
		out, err := f()
		return nginxMsg{what, out, err}
	}
}

// askDisable asks to disable the file of the selected site. Every site in
// that file goes with it, so all of them are listed, and the user types the
// name of the link to confirm.
func (m Model) askDisable() Model {
	r, ok := m.selected()
	if !ok || m.report == nil {
		return m
	}
	ch, err := manage.Disable(m.report.Config.Resolve("sites-enabled"), r.site.File)
	if err != nil {
		m.note = "cannot disable: " + err.Error()
		return m
	}
	lines := []string{"Removes the link " + ch.Link, "  (it points to " + ch.Target + "; the file itself stays).", "", "Sites in this file that nginx stops serving:"}
	for _, s := range m.report.Sites {
		if s.File == r.site.File {
			lines = append(lines, "  "+s.Name()+"  ("+filepath.Base(s.File)+":"+itoa(s.Line)+")")
		}
	}
	lines = append(lines, "", "Then nginx -t checks the configuration; if it fails, the link is put back.")
	name := filepath.Base(ch.Link)
	m.dlg = &dialog{kind: dlgConfirm, title: "Disable " + name + "?", lines: lines, want: name, file: r.site.File,
		yes: func(m Model) tea.Cmd { return m.change(ch, "disabled "+name) }}
	return m
}

// askEnable lists the files in sites-available that are not enabled.
func (m Model) askEnable() Model {
	if m.report == nil {
		return m
	}
	if len(m.report.Unlinked) == 0 {
		m.note = "nothing in " + m.report.Config.Resolve("sites-available") + " is waiting to be enabled"
		return m
	}
	m.dlg = &dialog{kind: dlgPick, title: "Enable a site from sites-available", choices: append([]string(nil), m.report.Unlinked...)}
	return m
}

// pickEnable turns the chosen file into a y / n question.
func (m Model) pickEnable(name string) Model {
	cfg := m.report.Config
	avail := cfg.Resolve("sites-available")
	target, ok := cfg.Unmap(filepath.Join(avail, name))
	if !ok {
		m.dlg, m.note = nil, "cannot enable: "+avail+" is not mounted into the container"
		return m
	}
	ch, err := manage.Enable(cfg.Resolve("sites-enabled"), avail, name, target)
	if err != nil {
		m.dlg, m.note = nil, "cannot enable: "+err.Error()
		return m
	}
	m.dlg = &dialog{kind: dlgConfirm, title: "Enable " + name + "?", lines: []string{
		"Creates the link " + ch.Link,
		"  -> " + ch.Target,
		"",
		"Then nginx -t checks the configuration; if it fails, the link is removed again.",
	}, yes: func(m Model) tea.Cmd { return m.change(ch, "enabled "+name) }}
	return m
}

func (m Model) change(ch manage.Change, what string) tea.Cmd {
	g := *m.mgr
	return func() tea.Msg {
		return doneMsg{what: what, result: g.Apply(ch, g.Nginx), reload: g.Nginx.CanReload()}
	}
}

// dialogKey handles a key while a dialog is open.
func (m Model) dialogKey(k tea.KeyMsg) (Model, tea.Cmd) {
	d := *m.dlg
	key := k.String()
	if key == "ctrl+c" {
		return m, tea.Quit
	}
	switch d.kind {
	case dlgResult:
		switch key {
		case "y":
			if d.reload {
				m.dlg, m.busy = nil, "reloading nginx …"
				return m, m.runNginx("reload", m.mgr.Nginx.Reload)
			}
		case "n", "esc", "enter", "q":
			m.dlg = nil
		}
		return m, nil
	case dlgPick:
		switch key {
		case "up", "k":
			d.choice = max(d.choice-1, 0)
		case "down", "j":
			d.choice = min(d.choice+1, len(d.choices)-1)
		case "enter":
			return m.pickEnable(d.choices[d.choice]), nil
		case "esc", "q":
			m.dlg = nil
			return m, nil
		}
		m.dlg = &d
		return m, nil
	}
	// a question
	if d.want == "" {
		switch key {
		case "y":
			m.dlg, m.busy = nil, "working …"
			return m, d.yes(m)
		case "n", "esc", "q":
			m.dlg, m.note = nil, "nothing was changed"
		}
		return m, nil
	}
	switch key {
	case "esc":
		m.dlg, m.note = nil, "nothing was changed"
		return m, nil
	case "enter":
		if d.typed != d.want {
			return m, nil
		}
		m.dlg, m.busy = nil, "working …"
		return m, d.yes(m)
	case "backspace":
		if r := []rune(d.typed); len(r) > 0 {
			d.typed = string(r[:len(r)-1])
		}
	default:
		if k.Type == tea.KeyRunes {
			if r := []rune(d.typed + printable(string(k.Runes))); len(r) <= 128 {
				d.typed = string(r)
			}
		}
	}
	m.dlg = &d
	return m, nil
}

// result shows what a change did, and offers a reload when it worked.
func (m Model) result(msg doneMsg) Model {
	res := msg.result
	d := &dialog{kind: dlgResult}
	switch {
	case res.Done:
		d.title = "Done: " + msg.what
		d.lines = []string{"nginx -t accepts the configuration."}
		if msg.reload {
			d.reload = true
			d.lines = append(d.lines, "nginx uses the change after a reload. Reload now? y / n")
		} else {
			d.lines = append(d.lines, "nginx uses the change after its next reload.")
		}
	case res.Undone:
		d.title = "Undone: nginx -t refused the change"
		d.lines = []string{"Nothing was changed. What nginx -t said:"}
	default:
		d.title = "Not done"
		d.lines = []string{res.Err.Error()}
	}
	if res.Output != "" && !res.Done {
		d.lines = append(d.lines, "")
		d.lines = append(d.lines, strings.Split(res.Output, "\n")...)
	}
	m.dlg = d
	m.events = record(m.events, event{at: timeNow(), warn: !res.Done, text: eventText(msg.what, res)})
	return m
}

func eventText(what string, res manage.Result) string {
	switch {
	case res.Done:
		return "you " + what
	case res.Undone:
		return "undone (nginx -t failed): " + what
	}
	return "not done: " + what
}

func (m Model) nginxResult(msg nginxMsg) Model {
	d := &dialog{kind: dlgResult, title: msg.what + ": ok"}
	if msg.err != nil {
		d.title = msg.what + ": failed"
		d.lines = []string{msg.err.Error()}
	}
	if msg.out != "" {
		d.lines = append(d.lines, strings.Split(msg.out, "\n")...)
	}
	if msg.what == "reload" {
		w := msg.err != nil
		text := "you reloaded nginx"
		if w {
			text = "reload failed"
		}
		m.events = record(m.events, event{at: timeNow(), warn: w, text: text})
	}
	m.dlg = d
	return m
}

// dialogStillValid closes a question about a file that is no longer read.
func (m *Model) dialogStillValid(r *nginx.Report) {
	if m.dlg == nil || m.dlg.file == "" || r == nil {
		return
	}
	for _, s := range r.Sites {
		if s.File == m.dlg.file {
			return
		}
	}
	m.dlg, m.note = nil, "the site changed while the question was open; nothing was changed"
}

func (m Model) dialogView(width, height int) string {
	d := m.dlg
	inner := max(width-4, 10)
	var lines []string
	for _, l := range d.lines {
		if strings.TrimSpace(l) == "" {
			lines = append(lines, "")
			continue
		}
		indent := strings.Repeat(" ", len(l)-len(strings.TrimLeft(l, " ")))
		for _, w := range wrapWords(printable(l), max(inner-len(indent), 10)) {
			lines = append(lines, " "+indent+w)
		}
	}
	switch d.kind {
	case dlgPick:
		for i, c := range d.choices {
			line := "   " + printable(c)
			if i == d.choice {
				line = styleBold.Render(" ▸ " + printable(c))
			}
			lines = append(lines, line)
		}
		lines = append(lines, "", styleDim.Render(" ↑↓ choose · Enter next · Esc cancel"))
	case dlgConfirm:
		lines = append(lines, "")
		if d.want != "" {
			lines = append(lines, " Type "+styleBold.Render(printable(d.want))+" and press Enter (Esc cancels):",
				" > "+printable(d.typed)+"▏")
		} else {
			lines = append(lines, styleWarn.Render(" y yes · n no"))
		}
	case dlgResult:
		if d.reload {
			lines = append(lines, "", styleWarn.Render(" y reload · n not now"))
		} else {
			lines = append(lines, "", styleDim.Render(" Enter or Esc closes"))
		}
	}
	if len(lines) > height-2 { // keep the question at the bottom visible
		lines = lines[len(lines)-(height-2):]
	}
	return panel(printable(d.title), lines, width, height, colBorder)
}
