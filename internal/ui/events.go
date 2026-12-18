package ui

import (
	"sort"
	"strings"
	"time"

	"github.com/ttysee/ngxsee/internal/nginx"
)

// event is something that changed between two readings while ngxsee was
// watching. Events are kept in memory only and start empty each time.
type event struct {
	at   time.Time
	warn bool
	text string
}

const maxEvents = 50

// siteID is what makes a site the same site from one reading to the next. The
// file and line are left out: editing a file above a server block moves it,
// and that is not a change of the site.
func siteID(s nginx.Site) string {
	return s.Kind + " " + strings.Join(s.Names, " ") + " @ " + listens(s)
}

// changes lists what differs between two readings: sites that appeared or
// went away, certificates that were renewed, replaced or became unreadable,
// and files that are read now or no longer.
func changes(old, cur *nginx.Report) []event {
	if old == nil || cur == nil {
		return nil
	}
	at := cur.At
	var out []event
	add := func(warn bool, text string) { out = append(out, event{at: at, warn: warn, text: text}) }

	before, now := map[string]bool{}, map[string]bool{}
	for _, s := range old.Sites {
		before[siteID(s)] = true
	}
	for _, s := range cur.Sites {
		now[siteID(s)] = true
	}
	for _, s := range cur.Sites {
		if id := siteID(s); !before[id] {
			before[id] = true // the same site twice is one event
			add(false, "site added: "+s.Name()+" ("+portsOf(s)+")")
		}
	}
	for _, s := range old.Sites {
		if id := siteID(s); !now[id] {
			now[id] = true
			add(true, "site gone: "+s.Name()+" ("+portsOf(s)+")")
		}
	}

	certs := map[string]nginx.Cert{}
	for _, c := range old.Certs {
		certs[c.Path] = c
	}
	for _, c := range cur.Certs {
		o, ok := certs[c.Path]
		switch {
		case !ok:
		case o.Err == "" && c.Err != "":
			add(true, "certificate unreadable: "+c.Path)
		case o.Err != "" && c.Err == "":
			add(false, "certificate readable again: "+c.Subject)
		case c.Err == "" && c.NotAfter.After(o.NotAfter):
			add(false, "certificate renewed: "+c.Subject+", now until "+c.NotAfter.Local().Format("2006-01-02"))
		case c.Err == "" && !c.NotAfter.Equal(o.NotAfter):
			add(true, "certificate replaced: "+c.Subject+", now until "+c.NotAfter.Local().Format("2006-01-02"))
		}
	}

	files := func(r *nginx.Report) map[string]bool {
		m := map[string]bool{}
		if r.Config != nil {
			for _, f := range r.Config.Files {
				m[f] = true
			}
		}
		return m
	}
	of, nf := files(old), files(cur)
	var added, gone []string
	for f := range nf {
		if !of[f] {
			added = append(added, f)
		}
	}
	for f := range of {
		if !nf[f] {
			gone = append(gone, f)
		}
	}
	sort.Strings(added)
	sort.Strings(gone)
	for _, f := range added {
		add(false, "file now read: "+f)
	}
	for _, f := range gone {
		add(false, "file no longer read: "+f)
	}
	return out
}

// record adds events and keeps the newest maxEvents. It never changes the
// slice an older Model holds.
func record(list []event, fresh ...event) []event {
	if len(fresh) == 0 {
		return list
	}
	all := append(append([]event(nil), list...), fresh...)
	return all[max(len(all)-maxEvents, 0):]
}
