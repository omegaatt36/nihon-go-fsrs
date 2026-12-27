package course

type LessonCanDo struct {
	Sentences  int
	Understood int
	Words      int
	Known      int
	Done       bool
}

func (c Course) CanDo(lesson int, keyOf EntryKey, knowsWord, knowsSentence func(key string) bool) LessonCanDo {
	var d LessonCanDo
	for _, key := range c.Keys(lesson, true, keyOf) {
		d.Words++
		if knowsWord(key) {
			d.Known++
		}
	}
	for _, s := range c.Sentences(lesson, true) {
		d.Sentences++
		if knowsSentence(s.ItemKey()) {
			d.Understood++
		}
	}
	d.Done = d.Sentences+d.Words > 0 && d.Understood == d.Sentences && d.Known == d.Words
	return d
}
