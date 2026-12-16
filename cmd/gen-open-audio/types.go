package main

import "github.com/omegaatt36/nihon-go-fsrs/internal/domain"

const (
	schemaVersion    = "1.0.0"
	compatVersion    = ">=0.2.0"
	engineIDNemo     = "voicevox_nemo"
	qcProfileID      = "mp3_24k_mono_48k_lufs-16_tp-1_lim-1.5_pad50-100_v1"
	targetLUFS       = -16.0
	targetTPDB       = -1.0
	limiterCeilingDB = -1.5
	lufsToleranceDB  = 2.0
	audioBitrate     = "48k"
	audioBitrateKbps = 48
	audioSampleRate  = 24000
	audioChannels    = 1
	leadSilenceMS    = 50
	trailSilenceMS   = 100
	minTrimDurSec    = 0.05
	minMP3Bytes      = 128
	minDurationMS    = 50
)

// PlanRecord is one JSONL record emitted by `plan` and consumed by `render`.
type PlanRecord struct {
	SchemaVersion string           `json:"schema_version"`
	ItemID        string           `json:"item_id"`
	Kind          string           `json:"kind"`
	TargetFile    string           `json:"target_file"`
	TTSText       string           `json:"tts_text"`
	DisplayText   string           `json:"display_text"`
	Reading       string           `json:"reading"`
	Pitch         []int            `json:"pitch"`
	PitchVariant  *string          `json:"pitch_variant"`
	TextSHA256    string           `json:"text_sha256"`
	LicenseSource string           `json:"license_source"`
	KanaInput     string           `json:"kana_input,omitempty"`
	Accent        *int             `json:"accent,omitempty"`
	Adjustments   []MoraAdjustment `json:"adjustments,omitempty"`
	ReviewStatus  string           `json:"review_status,omitempty"`
}

// MoraAdjustment overrides acoustic parameters of one mora in VOICEVOX AudioQuery.
type MoraAdjustment struct {
	Index           int      `json:"index"`
	Text            string   `json:"text"`
	ConsonantLength *float64 `json:"consonant_length,omitempty"`
	VowelLength     *float64 `json:"vowel_length,omitempty"`
	Pitch           *float64 `json:"pitch,omitempty"`
}

// PitchDemoOverride defines an auxiliary pitch-accent demonstration clip for a word.
type PitchDemoOverride struct {
	Text         string           `json:"text"`
	Reading      string           `json:"reading"`
	TTSText      string           `json:"tts_text,omitempty"`
	KanaInput    string           `json:"kana_input,omitempty"`
	Accent       *int             `json:"accent,omitempty"`
	Adjustments  []MoraAdjustment `json:"adjustments,omitempty"`
	PitchVariant string           `json:"pitch_variant,omitempty"`
	ReviewStatus string           `json:"review_status,omitempty"`
}

// OverrideRule customizes synthesis or review metadata for one matching plan item.
type OverrideRule struct {
	ItemID       string             `json:"item_id,omitempty"`
	MatchKanji   string             `json:"match_kanji,omitempty"`
	MatchKana    string             `json:"match_kana,omitempty"`
	TTSText      string             `json:"tts_text,omitempty"`
	KanaInput    string             `json:"kana_input,omitempty"`
	Accent       *int               `json:"accent,omitempty"`
	Pitch        []int              `json:"pitch,omitempty"`
	PitchVariant string             `json:"pitch_variant,omitempty"`
	Adjustments  []MoraAdjustment   `json:"adjustments,omitempty"`
	ReviewStatus string             `json:"review_status,omitempty"`
	PitchDemo    *PitchDemoOverride `json:"pitch_demo,omitempty"`
}

// BuildCache stores incremental synthesis and QC telemetry in --cache-dir.
type BuildCache struct {
	SchemaVersion string                     `json:"schema_version"`
	Items         map[string]BuildCacheEntry `json:"items"`
}

// BuildCacheEntry records the cache key and verified MP3 properties for one item.
type BuildCacheEntry struct {
	CacheKey     string  `json:"cache_key"`
	PlanKey      string  `json:"plan_key"`
	File         string  `json:"file"`
	SHA256       string  `json:"sha256"`
	Rev          string  `json:"rev"`
	Bytes        int64   `json:"bytes"`
	DurationMS   int     `json:"duration_ms"`
	LUFS         float64 `json:"lufs"`
	TruePeakDBTP float64 `json:"true_peak_dbtp"`
	VoiceID      string  `json:"voice_id"`
	EngineVer    string  `json:"engine_version"`
	UpdatedAt    string  `json:"updated_at"`
}

// FailedItem records one failed render item so --retry-failed can resume it.
type FailedItem struct {
	ItemID     string `json:"item_id"`
	TargetFile string `json:"target_file"`
	Error      string `json:"error"`
}

// FailedItemsFile is persisted in --cache-dir/failed-items.json whenever render has failures.
type FailedItemsFile struct {
	SchemaVersion string       `json:"schema_version"`
	UpdatedAt     string       `json:"updated_at"`
	Items         []FailedItem `json:"items"`
}

// PlanSummary summarizes the planned items and hit estimates for `plan`.
type PlanSummary struct {
	Total               int            `json:"total"`
	ByKind              map[string]int `json:"by_kind"`
	CourseWords         int            `json:"course_words"`
	CourseExamples      int            `json:"course_examples"`
	ReusedFromCatalog   int            `json:"reused_from_catalog"`
	Deduplicated        int            `json:"deduplicated"`
	OverridesApplied    int            `json:"overrides_applied"`
	PitchDemosAdded     int            `json:"pitch_demos_added"`
	ExistingManifestHit int            `json:"existing_manifest_hits"`
	CacheHits           int            `json:"cache_hits"`
	ToRender            int            `json:"to_render"`
}

// RenderReport captures execution metrics for an optional --report JSON file.
type RenderReport struct {
	SchemaVersion      string       `json:"schema_version"`
	CreatedAt          string       `json:"created_at"`
	PackID             string       `json:"pack_id"`
	PackVersion        string       `json:"pack_version"`
	Endpoint           string       `json:"endpoint"`
	Speaker            int          `json:"speaker"`
	VoiceID            string       `json:"voice_id"`
	EngineVersion      string       `json:"engine_version"`
	DryRun             bool         `json:"dry_run"`
	Planned            int          `json:"planned"`
	Targeted           int          `json:"targeted"`
	CacheHits          int          `json:"cache_hits"`
	Rendered           int          `json:"rendered"`
	Failed             int          `json:"failed"`
	MergedKept         int          `json:"merged_kept"`
	PrunedItems        int          `json:"pruned_items"`
	PrunedFiles        int          `json:"pruned_files"`
	TotalManifestClips int          `json:"total_manifest_clips"`
	TotalBytes         int64        `json:"total_bytes"`
	DurationMSTotal    int64        `json:"duration_ms_total"`
	LUFSMin            *float64     `json:"lufs_min,omitempty"`
	LUFSMax            *float64     `json:"lufs_max,omitempty"`
	TruePeakMaxDBTP    *float64     `json:"true_peak_max_dbtp,omitempty"`
	ElapsedMS          int64        `json:"elapsed_ms"`
	FailedItems        []FailedItem `json:"failed_items,omitempty"`
}

// CoverageKindSummary summarizes manifest clip coverage against a planned corpus.
type CoverageKindSummary struct {
	Planned int `json:"planned"`
	Covered int `json:"covered"`
}

// VerifyReport captures validation results for `verify`.
type VerifyReport struct {
	SchemaVersion string                         `json:"schema_version"`
	AudioDir      string                         `json:"audio_dir"`
	Valid         bool                           `json:"valid"`
	CheckQC       bool                           `json:"check_qc"`
	TotalClips    int                            `json:"total_clips"`
	TotalBytes    int64                          `json:"total_bytes"`
	ByKind        map[string]int                 `json:"by_kind"`
	LUFSMin       *float64                       `json:"lufs_min,omitempty"`
	LUFSMax       *float64                       `json:"lufs_max,omitempty"`
	TruePeakMax   *float64                       `json:"true_peak_max_dbtp,omitempty"`
	Errors        []string                       `json:"errors,omitempty"`
	Warnings      []string                       `json:"warnings,omitempty"`
	Coverage      map[string]CoverageKindSummary `json:"coverage,omitempty"`
}

func defaultAudioProfile() domain.AudioProfile {
	return domain.AudioProfile{
		Format:          "mp3",
		Codec:           "libmp3lame",
		SampleRateHz:    audioSampleRate,
		Channels:        audioChannels,
		BitrateKbps:     audioBitrateKbps,
		TargetLUFS:      targetLUFS,
		TruePeakMaxDBTP: targetTPDB,
		LeadSilenceMS:   leadSilenceMS,
		TrailSilenceMS:  trailSilenceMS,
	}
}
