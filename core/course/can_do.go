package course

// LessonCanDo is what a learner can already do with one lesson: the share of
// its example sentences they understand and of its words they know.
type LessonCanDo struct {
	// Sentences counts the lesson's distinct translated example sentences;
	// Understood counts those learned in the sentence drill.
	Sentences  int
	Understood int
	// Words counts the lesson's drillable words; Known counts those learned
	// or marked as known.
	Words int
	Known int
	// Done is true once every sentence and word is in hand. A lesson with
	// nothing to drill is never done.
	Done bool
}

// CanDo measures lesson of c with knowsWord and knowsSentence, which report
// whether the learner has a word or a sentence (by item key) in hand.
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
