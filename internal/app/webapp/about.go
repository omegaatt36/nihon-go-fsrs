package webapp

import (
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/webpart"
)

// builtinCredits are the parts every installation ships with.
var builtinCredits = []webpart.Credit{
	{Name: "nihon-go-fsrs", URL: "https://github.com/omegaatt36/nihon-go-fsrs", License: "MIT"},
	{Name: "go-fsrs (FSRS scheduler)", URL: "https://github.com/open-spaced-repetition/go-fsrs", License: "MIT"},
}

type aboutView struct {
	Credits []webpart.Credit
	// Reading lists the remote reading feeds and their licences.
	Reading []webpart.Credit
	Words   int
	Kanji   int
	// Grammar counts the built-in N5 grammar points that have pack sentences.
	Grammar int
	// PackFiles is empty when the app runs on built-in content only.
	PackFiles       []string
	PackAttribution string
	// Audio says whether pronunciation clips are served from an audio folder.
	Audio                bool
	AudioPackFiles       []string
	AudioPackAttribution string
	AudioPackClips       int
}

// handleAbout shows what content this server runs on and whom it credits.
// It needs no session: attribution belongs to anyone who can open the app.
func (h *Handler) handleAbout(w http.ResponseWriter, r *http.Request) {
	view := aboutView{
		Credits:              h.credits,
		Reading:              h.feeds,
		PackFiles:            h.packFiles,
		PackAttribution:      h.packAttribution,
		Audio:                h.audio != nil && h.audio.root != nil,
		AudioPackFiles:       h.audioPackFiles,
		AudioPackAttribution: h.audioPackAttribution,
		AudioPackClips:       h.audioPackClips,
	}
	if _, signedIn := h.sessionUserID(r); !signedIn && !h.access.Unrestricted() {
		view.PackFiles = publicPackFiles(view.PackFiles)
	}
	if view.PackFiles == nil {
		view.PackFiles = []string{}
	}
	if view.AudioPackFiles == nil {
		view.AudioPackFiles = []string{}
	}
	view.Words = len(h.catalog.Words)
	view.Kanji = len(h.catalog.Kanji)
	view.Grammar = len(h.catalog.OpenGrammarDrill(""))
	if view.Reading == nil {
		view.Reading = []webpart.Credit{}
	}
	if err := h.render(w, r, "about", view); err != nil {
		slog.ErrorContext(r.Context(), "failed to render the about page", "error", err)
		renderError(w, r, http.StatusInternalServerError, "failed to load about page")
	}
}

// publicPackFiles folds the pack's grammar files into one entry for visitors
// of a server that is not open to them. Every other file has a fixed name, but
// the operator names those, perhaps after a textbook.
func publicPackFiles(files []string) []string {
	var public []string
	for _, name := range files {
		if strings.HasPrefix(name, "grammar/") {
			name = "grammar/*.json"
		}
		if !slices.Contains(public, name) {
			public = append(public, name)
		}
	}
	return public
}
