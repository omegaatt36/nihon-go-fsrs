package webapp

import "embed"

// Audio clips are served from disk (NIHONGO_AUDIO_DIR), never embedded.
//
//go:embed all:frontend
var content embed.FS
