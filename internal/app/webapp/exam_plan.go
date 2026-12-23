package webapp

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

type examPlanView struct {
	Set          string
	Date         string
	Minutes      int
	Calculated   bool
	Total        int
	Learned      int
	Remaining    int
	Days         int
	StudyDays    int
	NeededPerDay int
	Capacity     int
	Fits         bool
	Error        string
}

// examPlan estimates a workload; it does not predict future FSRS intervals.
func examPlan(total, learned, days, minutes int) examPlanView {
	if learned > total {
		learned = total
	}
	remaining := total - learned
	reserve := (days + 4) / 5
	studyDays := days - reserve
	if studyDays < 1 {
		studyDays = 1
	}
	needed := (remaining + studyDays - 1) / studyDays
	// Estimate every remaining word as one minute of study and two 30-second reviews.
	capacity := studyDays * minutes / 2
	return examPlanView{Calculated: true, Total: total, Learned: learned, Remaining: remaining, Days: days, StudyDays: studyDays, NeededPerDay: needed, Capacity: capacity, Fits: remaining <= capacity}
}

func (h *Handler) handleExamPlan(w http.ResponseWriter, r *http.Request) {
	userID, ok := h.requireAuth(w, r)
	if !ok {
		return
	}
	v := examPlanView{Set: "n5", Minutes: 15}
	if r.URL.Query().Has("date") {
		v.Set, v.Date = r.URL.Query().Get("set"), r.URL.Query().Get("date")
		minutes, err := strconv.Atoi(r.URL.Query().Get("minutes"))
		v.Minutes = minutes
		set := domain.WordSet(v.Set)
		date, dateErr := time.Parse("2006-01-02", v.Date)
		now := h.learnerNow(r, userID, time.Now())
		today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
		days := int(date.Sub(today).Hours() / 24)
		if err != nil || minutes < 1 || minutes > 1440 || !set.Valid() || set == domain.SetAllWords || dateErr != nil || days < 1 || days > 3650 {
			v.Error = localeText(r, "Choose N5–N1, an exam date within the next 10 years, and 1–1440 minutes per day.", "請選擇 N5–N1、未來十年內的考試日期及每天 1–1440 分鐘。")
		} else {
			learned, err := h.scheduler.LearnedKeys(r.Context(), userID, domain.ItemVocab)
			if err != nil {
				slog.ErrorContext(r.Context(), "failed to load learned words for exam plan", "error", err)
				renderError(w, r, http.StatusInternalServerError, "Internal Server Error")
				return
			}
			keys := h.vocabPoolKeys[set]
			if len(keys) == 0 {
				v.Error = localeText(r, "No vocabulary is loaded for this JLPT level yet.", "目前尚未載入這個 JLPT 等級的單字資料。")
			} else {
				marks := h.scheduler.MarksFor(r.Context(), userID)
				count := 0
				for _, key := range keys {
					if _, ok := learned[key]; ok || marks[key] == domain.MarkKnown {
						count++
					}
				}
				v = examPlan(len(keys), count, days, minutes)
				v.Set, v.Date, v.Minutes = string(set), r.URL.Query().Get("date"), minutes
			}
		}
	}
	if err := h.render(w, r, "exam_plan", v); err != nil {
		slog.ErrorContext(r.Context(), "failed to render exam plan", "error", err)
	}
}
