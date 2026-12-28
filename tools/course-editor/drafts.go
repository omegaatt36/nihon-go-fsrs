package main

import (
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

const draftDelay = 2 * time.Second

type drafts struct {
	session *editor.Session
	store   *editor.DraftStore
	failed  func(error)

	mu    sync.Mutex
	timer *time.Timer
	kept  map[string]bool
}

func newDrafts(session *editor.Session, store *editor.DraftStore, failed func(error)) *drafts {
	d := &drafts{session: session, store: store, failed: failed, kept: map[string]bool{}}
	if store != nil {
		session.Watch(d.keepSoon)
	}
	return d
}

func (d *drafts) keepSoon() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.timer != nil {
		return
	}
	d.timer = time.AfterFunc(draftDelay, func() {
		if err := d.keepNow(); err != nil {
			d.failed(err)
		}
	})
}

func (d *drafts) keepNow() error {
	if d.store == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
	v := d.session.View()
	name := v.DraftName()
	if v.Dirty() {
		d.kept[name] = true
		return d.store.Keep(&v.Workspace)
	}
	if !d.kept[name] {
		return nil
	}
	delete(d.kept, name)
	return d.store.Drop(name)
}

func (d *drafts) discard(name string) error {
	if d.store == nil {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.stop()
	delete(d.kept, name)
	return d.store.Drop(name)
}

func (d *drafts) stop() {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
}

func (d *drafts) restore(withGrammar bool) (*editor.Draft, error) {
	if d.store == nil {
		return nil, nil
	}
	v := d.session.View()
	draft, err := d.store.Find(v.DraftName())
	if draft == nil || err != nil {
		return nil, err
	}
	if !withGrammar {
		draft.Grammar = nil
	}
	if !d.session.Restore(draft) {
		return nil, nil
	}
	d.mu.Lock()
	d.kept[v.DraftName()] = true
	d.mu.Unlock()
	return draft, nil
}
