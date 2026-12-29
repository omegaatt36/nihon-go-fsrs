package jpquiz

import (
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
	"github.com/omegaatt36/nihon-go-fsrs/internal/service/practice"
)

type VerbQuestion struct {
	Form    domain.VerbForm
	Set     domain.WordSet
	Prompt  string
	Answer  string
	Options []string
	Word    domain.Word
	Class   domain.VerbClass
}

type VerbQuiz struct {
	verbs   []domain.Word
	classes map[string]domain.VerbClass
}

func NewVerbQuiz(words []domain.Word) *VerbQuiz {
	verbs := make([]domain.Word, 0, len(words))
	for _, w := range words {
		if domain.IsVerb(w) {
			verbs = append(verbs, w)
		}
	}
	if len(verbs) == 0 {
		panic("verbquiz: need at least one verb")
	}
	classes := make(map[string]domain.VerbClass, len(verbs))
	for _, w := range verbs {
		classes[w.ItemKey()] = domain.Classify(w.Kanji, w.Kana)
	}
	return &VerbQuiz{verbs: verbs, classes: classes}
}

func (q *VerbQuiz) classify(w domain.Word) domain.VerbClass {
	return q.classes[w.ItemKey()]
}

func (q *VerbQuiz) Generate(form domain.VerbForm, set domain.WordSet, pick ...practice.PickFunc[domain.Word]) VerbQuestion {
	question, _, _ := q.generate(form, set, false, pick...)
	return question
}

func (q *VerbQuiz) GeneratePlanned(form domain.VerbForm, set domain.WordSet, pick practice.PickFunc[domain.Word]) (VerbQuestion, bool, error) {
	return q.generate(form, set, true, pick)
}

func (q *VerbQuiz) generate(form domain.VerbForm, set domain.WordSet, requirePick bool, pick ...practice.PickFunc[domain.Word]) (VerbQuestion, bool, error) {
	form = form.Default()
	if !set.Valid() {
		set = domain.SetAllWords
	}

	pool := verbsWithForm(filterWordsBySet(q.verbs, set), form)
	if len(pool) == 0 {
		pool = verbsWithForm(q.verbs, form)
	}
	if len(pool) == 0 {
		return VerbQuestion{}, false, nil
	}

	forced := -1
	if len(pick) > 0 && pick[0] != nil {
		var err error
		if forced, err = pick[0](pool); err != nil {
			return VerbQuestion{}, false, err
		}
	}
	if requirePick && (forced < 0 || forced >= len(pool)) {
		return VerbQuestion{}, false, nil
	}

	correct := pool[resolveCorrect(len(pool), forced)]
	class := q.classify(correct)
	answer := domain.Conjugate(correct.Kanji, correct.Kana, class, form)
	options := verbOptions(correct, class, form, answer)

	prompt := correct.Kanji
	if prompt == "" {
		prompt = correct.Kana
	}

	return VerbQuestion{
		Form:    form,
		Set:     set,
		Prompt:  prompt,
		Answer:  answer,
		Options: options,
		Word:    correct,
		Class:   class,
	}, true, nil
}

func verbsWithForm(words []domain.Word, form domain.VerbForm) []domain.Word {
	out := make([]domain.Word, 0, len(words))
	for _, w := range words {
		if domain.HasForm(w.Kanji, w.Kana, form) {
			out = append(out, w)
		}
	}
	return out
}

func (q *VerbQuiz) PoolKeys(set domain.WordSet) []string {
	pool := filterWordsBySet(q.verbs, set)
	keys := make([]string, len(pool))
	for i, w := range pool {
		keys[i] = w.ItemKey()
	}
	return keys
}

func verbOptions(w domain.Word, class domain.VerbClass, form domain.VerbForm, answer string) []string {
	runes := []rune(w.Kana)
	stem := string(runes[:len(runes)-1])
	var candidates []string
	switch form {
	case domain.FormMasu:
		candidates = []string{stem + "ます", stem + "ります", w.Kana + "ます", stem + "います"}
	case domain.FormTe:
		candidates = []string{stem + "て", stem + "って", stem + "いて", stem + "いで", stem + "んで", stem + "して", w.Kana + "て"}
	case domain.FormTa:
		candidates = []string{stem + "た", stem + "った", stem + "いた", stem + "いだ", stem + "んだ", stem + "した", w.Kana + "た"}
	case domain.FormNai:
		candidates = []string{stem + "ない", stem + "らない", w.Kana + "ない", stem + "わない", stem + "かない", stem + "さない"}
	default:
		candidates = rowSwapCandidates(w.Kana, form)
	}
	alsoValid := map[string]bool{}
	if form == domain.FormPotential && class == domain.VerbIchidan {
		alsoValid[stem+"れる"] = true
	}
	if class == domain.VerbIrregular {
		suffixes, base := irregularDistractors(w.Kana, form)
		candidates = make([]string, 0, len(suffixes))
		for _, suffix := range suffixes {
			candidates = append(candidates, base+suffix)
		}
		if form == domain.FormPotential && !strings.HasSuffix(w.Kana, "する") {
			alsoValid[base+"これる"] = true
		}
	}
	wrong := make([]string, 0, len(candidates))
	seen := map[string]bool{answer: true}
	for _, candidate := range candidates {
		if form == domain.FormTe && answer == w.Kana+"て" && candidate == stem+"って" ||
			form == domain.FormTa && answer == w.Kana+"た" && candidate == stem+"った" {
			continue
		}
		if !seen[candidate] && !alsoValid[candidate] {
			wrong = append(wrong, candidate)
			seen[candidate] = true
		}
	}
	practice.ShuffleOptions(wrong)
	options := append([]string{answer}, wrong[:3]...)
	practice.ShuffleOptions(options)
	return options
}

func rowSwapCandidates(kana string, form domain.VerbForm) []string {
	runes := []rune(kana)
	stem := string(runes[:len(runes)-1])
	final := runes[len(runes)-1]
	row := func(table map[rune]rune) string {
		if r, ok := table[final]; ok {
			return stem + string(r)
		}
		return kana
	}
	a, e, o := row(aRow), row(eRow), row(oRow)
	switch form {
	case domain.FormPotential:
		return []string{e + "る", stem + "られる", a + "れる", kana + "れる", e + "れる"}
	case domain.FormVolitional:
		return []string{o + "う", stem + "よう", kana + "よう", a + "う", e + "よう"}
	case domain.FormConditional:
		return []string{e + "ば", stem + "れば", kana + "ば", a + "ば", kana + "れば"}
	case domain.FormPassive:
		return []string{a + "れる", stem + "られる", e + "る", kana + "れる", a + "られる"}
	case domain.FormCausative:
		return []string{a + "せる", stem + "させる", kana + "せる", a + "させる", e + "させる"}
	default:
		return nil
	}
}

var (
	aRow = map[rune]rune{
		'う': 'わ', 'く': 'か', 'ぐ': 'が', 'す': 'さ', 'つ': 'た',
		'ぬ': 'な', 'ぶ': 'ば', 'む': 'ま', 'る': 'ら',
	}
	eRow = map[rune]rune{
		'う': 'え', 'く': 'け', 'ぐ': 'げ', 'す': 'せ', 'つ': 'て',
		'ぬ': 'ね', 'ぶ': 'べ', 'む': 'め', 'る': 'れ',
	}
	oRow = map[rune]rune{
		'う': 'お', 'く': 'こ', 'ぐ': 'ご', 'す': 'そ', 'つ': 'と',
		'ぬ': 'の', 'ぶ': 'ぼ', 'む': 'も', 'る': 'ろ',
	}
)

func irregularDistractors(kana string, form domain.VerbForm) (suffixes []string, base string) {
	if stem, ok := strings.CutSuffix(kana, "する"); ok {
		base = stem
		switch form {
		case domain.FormMasu:
			suffixes = []string{"すます", "すります", "するます"}
		case domain.FormTe:
			suffixes = []string{"すって", "しって", "するて", "すて"}
		case domain.FormTa:
			suffixes = []string{"すった", "しった", "するた", "すた"}
		case domain.FormNai:
			suffixes = []string{"すない", "するない", "すらない"}
		case domain.FormPotential:
			suffixes = []string{"される", "しれる", "すれる", "しられる"}
		case domain.FormVolitional:
			suffixes = []string{"すよう", "するよう", "そう", "さよう"}
		case domain.FormConditional:
			suffixes = []string{"しれば", "するば", "さば", "すらば"}
		case domain.FormPassive:
			suffixes = []string{"しられる", "すられる", "できる", "させる"}
		case domain.FormCausative:
			suffixes = []string{"しさせる", "すらせる", "される", "しせる"}
		}
		return suffixes, base
	}
	base = strings.TrimSuffix(kana, "くる")
	switch form {
	case domain.FormMasu:
		suffixes = []string{"くます", "くります", "くるます"}
	case domain.FormTe:
		suffixes = []string{"くて", "くって", "くるて"}
	case domain.FormTa:
		suffixes = []string{"くた", "くった", "くるた"}
	case domain.FormNai:
		suffixes = []string{"くない", "きない", "くるない"}
	case domain.FormPotential:
		suffixes = []string{"くられる", "きられる", "くれる", "こさせる"}
	case domain.FormVolitional:
		suffixes = []string{"くよう", "きよう", "こう", "くろう"}
	case domain.FormConditional:
		suffixes = []string{"これば", "きれば", "くるば"}
	case domain.FormPassive:
		suffixes = []string{"くられる", "きられる", "くれる", "こさせる"}
	case domain.FormCausative:
		suffixes = []string{"くさせる", "きさせる", "こらせる", "くらせる"}
	}
	return suffixes, base
}
