package webapp

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/core/study"
	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// browsePageSize is the server-side page size for the browse list. Filters
// ride in the query string, so pagination links re-encode them verbatim.
const browsePageSize = 50

// browseRowView holds one word entry for the browse list. The summary shows
// the short gloss in the interface language (domain.Word.Gloss) and falls back
// to English when a word has no short gloss.
type browseRowView struct {
	Kanji     string
	Kana      string
	Summary   string
	Level     string
	Practiced bool
	// Percent is the word's best recall probability across directions, floored to a whole percent.
	Percent int
	Mark    string
	// DetailHref points at the detail page; the "Kanji\tKana" key is
	// query-escaped so it survives as one URL-safe parameter.
	DetailHref string
}

// browseBandView is one retention-band option of the filter dropdown.
type browseBandView struct {
	Value string
	Label string
}

// browseBands lists the filter's retention bands, indexed like domain.RetentionBand.
var browseBands = func() []browseBandView {
	bands := make([]browseBandView, study.RetentionBands)
	for i, label := range study.RetentionBandLabels {
		bands[i] = browseBandView{Value: strconv.Itoa(i), Label: label}
	}
	return bands
}()

type browseView struct {
	Rows       []browseRowView
	Query      string
	Set        domain.WordSet
	Band       string
	Bands      []browseBandView
	Page       int
	TotalPages int
	Total      int
	PrevHref   string
	NextHref   string
}

func (h *Handler) handleBrowse(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	params := r.URL.Query()

	set := domain.WordSet(params.Get("set"))
	if !set.Valid() {
		set = domain.SetAllWords
	}
	query := strings.TrimSpace(params.Get("q"))
	band := params.Get("band")
	page := 1
	if p, err := strconv.Atoi(params.Get("page")); err == nil && p > 0 {
		page = p
	}

	now := time.Now()
	retention, err := h.scheduler.RetrievabilityFor(r.Context(), userID, domain.ItemVocab, now)
	if err != nil {
		slog.WarnContext(r.Context(), "failed to load retention for browse", "error", err)
		retention = nil
	}
	marks := h.scheduler.MarksFor(r.Context(), userID)

	matched := make([]domain.Word, 0, len(h.catalog.Words))
	for _, w := range h.catalog.Words {
		if browseMatches(w, set, query, band, retention) {
			matched = append(matched, w)
		}
	}

	totalPages := (len(matched) + browsePageSize - 1) / browsePageSize
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	start := (page - 1) * browsePageSize
	end := min(start+browsePageSize, len(matched))

	english := webpart.RequestLocale(r) == "en"
	rows := make([]browseRowView, 0, end-start)
	for _, w := range matched[start:end] {
		r, practiced := retention[w.ItemKey()]
		rows = append(rows, browseRowView{
			Kanji:      w.Kanji,
			Kana:       w.Kana,
			Summary:    browseSummary(w, english),
			Level:      string(w.Level),
			Practiced:  practiced,
			Percent:    int(r * 100),
			Mark:       shownMark(marks[w.ItemKey()], practiced),
			DetailHref: "/ui/browse/item?key=" + url.QueryEscape(w.ItemKey()),
		})
	}

	view := browseView{
		Rows:       rows,
		Query:      query,
		Set:        set,
		Band:       band,
		Bands:      browseBands,
		Page:       page,
		TotalPages: totalPages,
		Total:      len(matched),
	}
	if page > 1 {
		view.PrevHref = browseHref(set, query, band, page-1)
	}
	if page < totalPages {
		view.NextHref = browseHref(set, query, band, page+1)
	}

	if err := h.render(w, r, "browse", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render browse", "error", err)
		renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
	}
}

// browseMatches applies every supplied filter; an unset filter matches all.
func browseMatches(w domain.Word, set domain.WordSet, query, band string, retention map[string]float64) bool {
	if !set.Matches(w.Level) {
		return false
	}
	if query != "" {
		q := strings.ToLower(query)
		if !strings.Contains(strings.ToLower(w.Kanji), q) &&
			!strings.Contains(strings.ToLower(w.Kana), q) &&
			!strings.Contains(strings.ToLower(w.Simple), q) &&
			!strings.Contains(strings.ToLower(w.English), q) {
			return false
		}
	}
	r, practiced := retention[w.ItemKey()]
	if band == "none" {
		return !practiced
	}
	if n, err := strconv.Atoi(band); err == nil && n >= 0 && n < study.RetentionBands {
		return practiced && study.RetentionBand(r) == n
	}
	return true
}

func browseSummary(w domain.Word, english bool) string {
	if gloss := w.Gloss(english); gloss != "" {
		return gloss
	}
	return w.English
}

// browseHref re-encodes the filter set plus a page number, so pagination
// links carry the learner's filters across pages.
func browseHref(set domain.WordSet, query, band string, page int) string {
	v := url.Values{}
	v.Set("set", string(set))
	if query != "" {
		v.Set("q", query)
	}
	if band != "" {
		v.Set("band", band)
	}
	v.Set("page", strconv.Itoa(page))
	return "/ui/browse?" + v.Encode()
}
