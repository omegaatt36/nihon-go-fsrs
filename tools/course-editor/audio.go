package main

import (
	"context"
	"fmt"
	"strings"
)

func (s *studio) previewActiveWord() error {
	s.mu.Lock()
	var text string
	if w := s.activeWordLocked(); w != nil {
		text = strings.TrimSpace(w.Reading)
		if text == "" {
			text = strings.TrimSpace(w.Target)
		}
	}
	s.mu.Unlock()
	return s.previewSpeech("word", text)
}

func (s *studio) previewActiveExample() error {
	s.mu.Lock()
	var text string
	if e := s.activeExampleLocked(); e != nil {
		text = strings.TrimSpace(e.Target)
	}
	s.mu.Unlock()
	return s.previewSpeech("example", text)
}

func (s *studio) previewActiveDialogue() error {
	s.mu.Lock()
	var text string
	if d := s.activeDialogueLocked(); d != nil {
		text = strings.TrimSpace(d.Target)
	}
	s.mu.Unlock()
	return s.previewSpeech("dialogue", text)
}

func (s *studio) previewSpeech(label, text string) error {
	if text == "" {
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
