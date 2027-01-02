package passage

// View is the reading page: the list of a source's articles, or one Article with what the learner
// knows of it.
type View struct {
	Sources       []Source
	Feed          Feed
	Article       *Article
	SentenceAudio []string
	AIAllowed     bool
	ShadowEnabled bool
	ShadowDue     map[string][]int
	ReviewShadow  bool
	DailyShadow   []int
	Known         map[string]KnownWords `json:",omitempty"`
	Frequent      []Word                `json:",omitempty"`
	Story         *StoryOffer           `json:",omitempty"`
}

// StoryOffer says how many words the learner has mastered, and how many the AI needs for a story.
type StoryOffer struct {
	Words  int
	Needed int
}

// KnownWords is how much of a text the learner knows. Next are the keys waiting to be learned first.
type KnownWords struct {
	Words    int
	Known    int
	Pct      int
	Readable bool
	New      int
	Next     []string
}

// Word is a word found in a sentence, where it stands as Surface. Key is its progress key, empty
// when the learner cannot study it.
type Word struct {
	Key        string
	Surface    string
	Text       string
	Reading    string
	Summary    string
	Level      string
	DetailHref string
	State      WordState `json:",omitempty"`
	Count      int       `json:",omitempty"`
}

// WordState is how far the learner is with a word.
type WordState string

const (
	WordNew WordState = "new"
	// WordNext comes before the learner's other new words.
	WordNext WordState = "next"
	WordMet  WordState = "met"
)

// Words are those of a sentence.
type Words struct {
	Words []Word
}

// SavedText is the article made of a text just saved, or empty after one was deleted.
type SavedText struct {
	ID string
}
