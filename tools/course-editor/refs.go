package main

import (
	"reflect"
	"sync"

	"github.com/omegaatt36/nihon-go-fsrs/tools/course-editor/editor"
)

type ref[T any] struct {
	session *editor.Session
	get     func(*editor.View) T
	set     func(T)
}

func show[T any](session *editor.Session, get func(*editor.View) T) *ref[T] {
	return &ref[T]{session: session, get: get}
}

func (r *ref[T]) Get() T { return r.get(r.session.View()) }

func (r *ref[T]) Set(value T) {
	if r.set != nil && !reflect.DeepEqual(value, r.Get()) {
		r.set(value)
	}
}

func (r *ref[T]) Watch(fn func(T)) (cancel func()) {
	var mu sync.Mutex
	last := r.Get()
	return r.session.Watch(func() {
		mu.Lock()
		now := r.Get()
		changed := !reflect.DeepEqual(last, now)
		last = now
		mu.Unlock()
		if changed {
			fn(now)
		}
	})
}

type place [3]int

type typedText struct {
	mu      sync.Mutex
	text    string
	stored  string
	at      place
	landing bool
}

func (t *typedText) pending(stored string, at place) (string, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.text, t.text != stored && (t.landing || t.at == at && t.stored == stored)
}

func (t *typedText) begin(text string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.text, t.landing = text, true
}

func (t *typedText) end(stored string, at place) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.stored, t.at, t.landing = stored, at, false
}

func parsed(session *editor.Session, typed *typedText, at func(*editor.View) place, format func(*editor.View) string, apply func(string)) *ref[string] {
	return &ref[string]{
		session: session,
		get: func(v *editor.View) string {
			stored := format(v)
			if text, ok := typed.pending(stored, at(v)); ok {
				return text
			}
			return stored
		},
		set: func(text string) {
			typed.begin(text)
			apply(text)
			v := session.View()
			typed.end(format(v), at(v))
			session.Notify()
		},
	}
}

func atLesson(v *editor.View) place { return place{v.Opened, v.Selection.Lesson, -1} }

func atPoint(v *editor.View) place { return place{v.Opened, v.Selection.Lesson, v.Selection.Point} }

func atBook(v *editor.View) place { return place{v.Opened, -1, -1} }
