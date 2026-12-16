package datapack

import (
	"io/fs"
	"log/slog"
	"os"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

// AudioAudit summarizes how many audio clips referenced by a Catalog exist
// inside an audio directory on disk.
type AudioAudit struct {
	AudioDir     string
	Referenced   int
	WordRefs     int
	KanaRefs     int
	ManifestRefs int
	Found        int
	Missing      []string
	Invalid      []string
	DirMissing   bool
}

// AuditAudio checks whether clips referenced by cat's words and kana audio map
// exist under audioDir. Invalid relative paths are separated into Invalid.
func AuditAudio(cat *domain.Catalog, audioDir string) AudioAudit {
	audit := AudioAudit{AudioDir: strings.TrimSpace(audioDir)}
	if cat == nil {
		return audit
	}

	wordRefs := make(map[string]struct{})
	allRefs := make(map[string]struct{})
	for _, w := range cat.Words {
		if ref := stripAudioQuery(w.Audio); ref != "" {
			wordRefs[ref] = struct{}{}
			allRefs[ref] = struct{}{}
		}
		if ref := stripAudioQuery(w.ExampleAudio); ref != "" {
			allRefs[ref] = struct{}{}
		}
		if ref := stripAudioQuery(w.PitchDemoAudio); ref != "" {
			allRefs[ref] = struct{}{}
		}
	}

	kanaRefs := make(map[string]struct{})
	for k := range cat.KanaAudio {
		if ref := stripAudioQuery(cat.KanaAudioFile(k)); ref != "" {
			kanaRefs[ref] = struct{}{}
			allRefs[ref] = struct{}{}
		}
	}

	manifestRefs := make(map[string]struct{})
	if cat.AudioManifest != nil {
		for _, item := range cat.AudioManifest.Items {
			if ref := stripAudioQuery(item.File); ref != "" {
				manifestRefs[ref] = struct{}{}
				allRefs[ref] = struct{}{}
			}
		}
	}

	audit.WordRefs = len(wordRefs)
	audit.KanaRefs = len(kanaRefs)
	audit.ManifestRefs = len(manifestRefs)
	audit.Referenced = len(allRefs)
	if audit.Referenced == 0 {
		return audit
	}

	valid := make([]string, 0, len(allRefs))
	for ref := range allRefs {
		cleaned, ok := cleanAudioRelPath(ref)
		if !ok {
			audit.Invalid = append(audit.Invalid, ref)
			continue
		}
		valid = append(valid, cleaned)
	}
	sort.Strings(audit.Invalid)
	sort.Strings(valid)

	if audit.AudioDir == "" {
		audit.DirMissing = true
		return audit
	}
	info, err := os.Stat(audit.AudioDir)
	if err != nil || !info.IsDir() {
		audit.DirMissing = true
		return audit
	}

	root := os.DirFS(audit.AudioDir)
	for _, rel := range valid {
		stat, err := fs.Stat(root, rel)
		if err != nil || stat.IsDir() {
			audit.Missing = append(audit.Missing, rel)
			continue
		}
		audit.Found++
	}
	sort.Strings(audit.Missing)
	return audit
}

func stripAudioQuery(p string) string {
	p = strings.TrimSpace(p)
	p, _, _ = strings.Cut(p, "?")
	return p
}

func cleanAudioRelPath(p string) (string, bool) {
	p = stripAudioQuery(p)
	if p == "" || strings.Contains(p, "\\") || strings.HasPrefix(p, "/") {
		return "", false
	}
	if slices.Contains(strings.Split(p, "/"), "..") {
		return "", false
	}
	cleaned := path.Clean(p)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") || !fs.ValidPath(cleaned) {
		return "", false
	}
	return cleaned, true
}

// LogAudioAudit logs a startup summary when the catalog references audio clips.
func LogAudioAudit(audit AudioAudit) {
	if audit.Referenced == 0 {
		return
	}
	if audit.DirMissing {
		slog.Warn("audio clips referenced by data pack but audio directory is unavailable",
			"referenced", audit.Referenced,
			"word_clips", audit.WordRefs,
			"kana_clips", audit.KanaRefs,
			"audio_dir", audit.AudioDir,
		)
		return
	}
	if len(audit.Missing) > 0 || len(audit.Invalid) > 0 {
		combined := make([]string, 0, len(audit.Invalid)+len(audit.Missing))
		combined = append(combined, audit.Invalid...)
		combined = append(combined, audit.Missing...)
		if len(combined) > 5 {
			combined = combined[:5]
		}
		slog.Warn("audio directory is missing clips referenced by data pack",
			"referenced", audit.Referenced,
			"found", audit.Found,
			"missing", len(audit.Missing),
			"invalid", len(audit.Invalid),
			"samples", combined,
		)
		return
	}
	slog.Info("verified audio clips for data pack",
		"referenced", audit.Referenced,
		"audio_dir", audit.AudioDir,
	)
}
