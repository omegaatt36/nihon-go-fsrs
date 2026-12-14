package webapp

import (
	"io/fs"
	"strings"
	"testing"
)

// Clips live on disk (NIHONGO_AUDIO_DIR); embedding them again would bloat the
// binary back past the image-size budget, so the embed FS must stay mp3-free.
func TestEmbeddedAudioContainsNoMP3s(t *testing.T) {
	var clips []string
	err := fs.WalkDir(content, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasSuffix(p, ".mp3") {
			clips = append(clips, p)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk embedded content: %v", err)
	}
	if len(clips) != 0 {
		t.Errorf("embedded FS contains %d mp3 file(s), e.g. %s; audio must come from NIHONGO_AUDIO_DIR", len(clips), clips[0])
	}

	for _, name := range []string{"frontend/index.html", "frontend/_app"} {
		if _, err := fs.Stat(content, name); err != nil {
			t.Errorf("expected %s to remain embedded: %v", name, err)
		}
	}
}
