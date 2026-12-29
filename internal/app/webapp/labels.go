package webapp

import "maps"

func (h *Handler) labels() map[string]any {
	ui := maps.Clone(uiLabels)
	for kind, d := range h.drills {
		ui[string(kind)] = d.Title
	}
	all := map[string]any{"ui": ui}
	maps.Copy(all, h.choiceLabels)
	return all
}

var uiLabels = map[string]string{
	"inputTag":         " · 輸入",
	"questions":        "題",
	"streak":           "連對",
	"sessionEnd":       "結束本回合 →",
	"netError":         "連線發生錯誤，請再試一次。",
	"verdictCorrect":   "答對了",
	"verdictIncorrect": "答錯了",
}
