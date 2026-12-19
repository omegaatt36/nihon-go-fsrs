package webapp

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/app/mcp"
	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// suggestCardTool lets an assistant with cards:suggest put a sentence card in
// the learner's waiting list. The learner adds or dismisses it in the app;
// the tool never adds a card or changes progress itself.
func suggestCardTool(h *Handler) mcp.Tool {
	limit := strconv.Itoa(domain.CorrectionMaxRunes)
	return mcp.Tool{
		Name:  "suggest_sentence_card",
		Title: "Suggest a sentence card",
		Description: "Suggest one " + h.language.Name + " sentence for the learner to practise in the app's sentence drill, such as a more natural version of something they wrote. " +
			"It waits in the learner's mistakes notebook and becomes a card only if they add it there. " +
			"Use it only when the learner asks you to save something to practise.",
		InputSchema: json.RawMessage(`{"type":"object","properties":{` +
			`"ja":{"type":"string","maxLength":` + limit + `,"description":"The ` + h.language.Name + ` sentence to practise."},` +
			`"meaning":{"type":"string","maxLength":` + limit + `,"description":"What the sentence means, in the language the learner talks to you in."},` +
			`"said":{"type":"string","maxLength":` + limit + `,"description":"What the learner wrote, when the sentence corrects it. The drill offers it as a wrong answer."},` +
			`"note":{"type":"string","maxLength":` + limit + `,"description":"One short reason for the correction."}` +
			`},"required":["ja","meaning"],"additionalProperties":false}`),
		Additive: true,
		Scope:    domain.ScopeCardsSuggest,
		Call: func(ctx context.Context, args json.RawMessage) (any, error) {
			userID, ok := mcpUserID(ctx)
			if !ok {
				return nil, errors.New("no learner on the request")
			}
			var in struct {
				JA      string `json:"ja"`
				Meaning string `json:"meaning"`
				Said    string `json:"said"`
				Note    string `json:"note"`
			}
			if err := mcp.DecodeArgs(args, &in); err != nil {
				return nil, err
			}
			s := domain.CardSuggestion{
				Source: mcpSource(ctx), Said: strings.TrimSpace(in.Said), Target: strings.TrimSpace(in.JA),
				Meaning: strings.TrimSpace(in.Meaning), Note: strings.TrimSpace(in.Note), Created: time.Now(),
			}
			if !s.Valid() {
				return nil, &mcp.ToolError{Message: "ja and meaning are required, each text is at most " + limit + " characters, and ja must differ from said."}
			}
			_, added, err := h.cardSuggestions.SuggestCard(ctx, userID, s)
			if err != nil {
				return nil, err
			}
			if !added {
				return nil, &mcp.ToolError{Message: "The learner already has " + strconv.Itoa(domain.MaxCardSuggestions) +
					" suggestions waiting. Ask them to add or dismiss some in the app's mistakes notebook first."}
			}
			return map[string]any{
				"suggested": s.Target,
				"status":    "waiting for the learner to add it in the app's mistakes notebook",
			}, nil
		},
	}
}
