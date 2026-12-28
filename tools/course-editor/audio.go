package main

import (
	"context"
	"fmt"
	"strings"
)

func (s *studio) previewActiveWord() error {
	var text string
	if w := s.session.View().Word(); w != nil {
		text = fallback(w.Reading, w.Target)
	}
	return s.previewSpeech("word", text)
}

func (s *studio) previewActiveExample() error {
	var text string
	if e := s.session.View().Example(); e != nil {
		text = e.Target
	}
	return s.previewSpeech("example", text)
}

func (s *studio) previewActiveDialogue() error {
	var text string
	if l := s.session.View().Line(); l != nil {
		text = l.Target
	}
	return s.previewSpeech("dialogue", text)
}

func (s *studio) previewSpeech(label, text string) error {
	if text = strings.TrimSpace(text); text == "" {
		s.statusText.Set("Nothing to preview for " + label + ".")
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Synthesizing %s: %s", label, text))
	wav, err := s.tts.Synthesize(context.Background(), text)
	if err != nil {
		s.statusText.Set("TTS failed: " + err.Error())
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Playing %s: %s", label, text))
	if err := s.player.PlayWAV(context.Background(), wav); err != nil {
		s.statusText.Set("Playback failed: " + err.Error())
		return nil
	}
	s.statusText.Set(fmt.Sprintf("Played %s: %s", label, text))
	return nil
}
