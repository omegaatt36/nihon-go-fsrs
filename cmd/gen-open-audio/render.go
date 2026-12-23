package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var (
	rePackID      = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{2,63}$`)
	rePackVersion = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?$`)
	reAttrID      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,47}$`)
	reHTTPS       = regexp.MustCompile(`^https://`)
)

type renderConfig struct {
	planPath        string
	audioDir        string
	cacheDir        string
	endpoint        string
	speaker         int
	voiceID         string
	packID          string
	packVersion     string
	attributionID   string
	attributionFile string
	mergeManifest   bool
	prune           bool
	force           bool
	forceIDs        string
	retryFailed     bool
	retries         int
	qcWorkers       int
	ttsWorkers      int
	checkpointEvery int
	dryRun          bool
	reportPath      string
}

func runRenderCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var cfg renderConfig
	fs := flag.NewFlagSet("render", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.planPath, "plan", "", "path to audio-plan.jsonl (required)")
	fs.StringVar(&cfg.audioDir, "audio-dir", "", "output audio root directory (required)")
	fs.StringVar(&cfg.cacheDir, "cache-dir", filepath.Join("tmp", "audio-cache"), "external cache directory (must be outside --audio-dir)")
	fs.StringVar(&cfg.endpoint, "endpoint", "http://127.0.0.1:50121", "VOICEVOX Nemo base URL")
	fs.IntVar(&cfg.speaker, "speaker", 10005, "VOICEVOX Nemo style ID")
	fs.StringVar(&cfg.voiceID, "voice-id", "", "optional voice_id override recorded in audio-manifest.json")
	fs.StringVar(&cfg.packID, "pack-id", "nihon-go-open-audio", "pack_id written to audio-manifest.json")
	fs.StringVar(&cfg.packVersion, "pack-version", "0.1.0", "SemVer pack_version written to audio-manifest.json")
	fs.StringVar(&cfg.attributionID, "attribution-id", "voicevox_nemo", "primary attribution id for rendered clips")
	fs.StringVar(&cfg.attributionFile, "attribution-file", "", "optional JSON file defining AudioAttribution object(s)")
	fs.BoolVar(&cfg.mergeManifest, "merge-manifest", true, "merge with existing audio-manifest.json items not in plan")
	fs.BoolVar(&cfg.prune, "prune", false, "remove manifest items and orphaned MP3s not present in --plan")
	fs.BoolVar(&cfg.force, "force", false, "re-synthesize all targeted items even when cached")
	fs.StringVar(&cfg.forceIDs, "force-ids", "", "comma-separated item_ids to force re-synthesis")
	fs.BoolVar(&cfg.retryFailed, "retry-failed", false, "retry only items recorded in <cache-dir>/failed-items.json")
	fs.IntVar(&cfg.retries, "retries", 3, "retry attempts for transient synthesis errors")
	fs.IntVar(&cfg.qcWorkers, "qc-workers", 4, "parallel FFmpeg QC worker count")
	fs.IntVar(&cfg.ttsWorkers, "tts-workers", 1, "parallel TTS synthesis worker count")
	fs.IntVar(&cfg.checkpointEvery, "checkpoint-every", 25, "save cache and manifest every N completed clips")
	fs.BoolVar(&cfg.dryRun, "dry-run", false, "estimate cache hits and work without synthesizing or writing audio")
	fs.StringVar(&cfg.reportPath, "report", "", "optional JSON render report output path")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	return executeRender(ctx, cfg, stdout, stderr)
}

func validateRenderConfig(cfg renderConfig) error {
	if strings.TrimSpace(cfg.planPath) == "" {
		return fmt.Errorf("--plan is required")
	}
	if strings.TrimSpace(cfg.audioDir) == "" {
		return fmt.Errorf("--audio-dir is required")
	}
	if strings.TrimSpace(cfg.cacheDir) == "" {
		return fmt.Errorf("--cache-dir must not be empty")
	}
	if err := validateCacheOutsideAudioDir(cfg.audioDir, cfg.cacheDir); err != nil {
		return err
	}
	if !rePackID.MatchString(cfg.packID) {
		return fmt.Errorf("invalid --pack-id %q", cfg.packID)
	}
	if !rePackVersion.MatchString(cfg.packVersion) {
		return fmt.Errorf("invalid --pack-version %q", cfg.packVersion)
	}
	if !reAttrID.MatchString(cfg.attributionID) {
		return fmt.Errorf("invalid --attribution-id %q", cfg.attributionID)
	}
	if cfg.retries < 0 {
		return fmt.Errorf("--retries must be >= 0")
	}
	if cfg.qcWorkers < 1 {
		return fmt.Errorf("--qc-workers must be >= 1")
	}
	if cfg.ttsWorkers < 1 {
		return fmt.Errorf("--tts-workers must be >= 1")
	}
	if cfg.checkpointEvery < 1 {
		return fmt.Errorf("--checkpoint-every must be >= 1")
	}
	return nil
}

func validateCacheOutsideAudioDir(audioDir, cacheDir string) error {
	audioReal, err := resolveRealPath(audioDir)
	if err != nil {
		return fmt.Errorf("resolve --audio-dir: %w", err)
	}
	cacheReal, err := resolveRealPath(cacheDir)
	if err != nil {
		return fmt.Errorf("resolve --cache-dir: %w", err)
	}
	rel, err := filepath.Rel(audioReal, cacheReal)
	if err != nil {
		return fmt.Errorf("compare --audio-dir and --cache-dir: %w", err)
	}
	if rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return fmt.Errorf("--cache-dir (%s) must not be inside or equal to --audio-dir (%s)", cacheDir, audioDir)
	}
	return nil
}

func resolveRealPath(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	var tail []string
	cur := abs
	for {
		parent := filepath.Dir(cur)
		base := filepath.Base(cur)
		if parent == cur {
			return abs, nil
		}
		tail = append(tail, base)
		if resolved, err := filepath.EvalSymlinks(parent); err == nil {
			for _, name := range slices.Backward(tail) {
				resolved = filepath.Join(resolved, name)
			}
			return resolved, nil
		}
		cur = parent
	}
}

func executeRender(ctx context.Context, cfg renderConfig, stdout, stderr io.Writer) error {
	started := time.Now()
	if err := validateRenderConfig(cfg); err != nil {
		return err
	}

	planRecords, err := readPlanJSONL(cfg.planPath)
	if err != nil {
		return err
	}
	for i := range planRecords {
		rel, ok := cleanRelPath(planRecords[i].TargetFile)
		if !ok {
			return fmt.Errorf("plan record %q has unsafe target_file %q", planRecords[i].ItemID, planRecords[i].TargetFile)
		}
		planRecords[i].TargetFile = rel
	}

	cachePath := filepath.Join(cfg.cacheDir, "build-cache.json")
	cache, err := loadOptionalBuildCache(cachePath)
	if err != nil {
		return err
	}
	failedPath := filepath.Join(cfg.cacheDir, "failed-items.json")

	var existingManifest *domain.AudioManifest
	manifestPath := filepath.Join(cfg.audioDir, "audio-manifest.json")
	if cfg.mergeManifest {
		if raw, err := os.ReadFile(manifestPath); err == nil {
			existingManifest, err = domain.ParseAudioManifest(raw)
			if err != nil {
				return fmt.Errorf("parse existing %s: %w", manifestPath, err)
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read existing %s: %w", manifestPath, err)
		}
	}

	attrCatalog, err := buildAttributionCatalog(cfg.attributionID, cfg.attributionFile, existingManifest)
	if err != nil {
		return err
	}

	client := newNemoClient(cfg.endpoint, cfg.speaker)
	var serverInfo nemoServerInfo
	endpointReachable := true
	serverInfo, err = client.checkHealthAndResolveVoice(ctx)
	if err != nil {
		if !cfg.dryRun {
			return err
		}
		endpointReachable = false
		fmt.Fprintf(stderr, "warning: dry-run could not query VOICEVOX Nemo at %s (%v); estimating hits from plan inputs\n", cfg.endpoint, err)
	}

	resolvedVoiceID := strings.TrimSpace(cfg.voiceID)
	if resolvedVoiceID == "" {
		if serverInfo.DefaultVoiceID != "" {
			resolvedVoiceID = serverInfo.DefaultVoiceID
		} else {
			resolvedVoiceID = fmt.Sprintf("nemo-speaker-%d", cfg.speaker)
		}
	}

	planIDSet := make(map[string]bool, len(planRecords))
	for _, rec := range planRecords {
		planIDSet[rec.ItemID] = true
	}

	var targetRecords []PlanRecord
	retrySet := make(map[string]bool)
	if cfg.retryFailed {
		failedDoc, found, err := loadFailedItems(failedPath)
		if err != nil {
			return err
		}
		if !found || len(failedDoc.Items) == 0 {
			fmt.Fprintln(stdout, "No failed items recorded; nothing to retry.")
			return nil
		}
		for _, f := range failedDoc.Items {
			retrySet[f.ItemID] = true
		}
		for _, rec := range planRecords {
			if retrySet[rec.ItemID] {
				targetRecords = append(targetRecords, rec)
			}
		}
	} else {
		targetRecords = planRecords
	}

	forceIDSet := make(map[string]bool)
	for _, id := range splitCSV(cfg.forceIDs) {
		forceIDSet[id] = true
	}

	manifestItems := make(map[string]domain.AudioManifestItem)
	targetIDSet := make(map[string]bool, len(targetRecords))
	for _, rec := range targetRecords {
		targetIDSet[rec.ItemID] = true
	}
	mergedKept := 0
	prunedItems := 0
	if existingManifest != nil {
		for id, item := range existingManifest.Items {
			rel, ok := cleanRelPath(item.File)
			if !ok {
				return fmt.Errorf("existing manifest item %q has unsafe file path %q", id, item.File)
			}
			item.File = rel
			if cfg.prune && !planIDSet[id] {
				prunedItems++
				continue
			}
			manifestItems[id] = item
			if !targetIDSet[id] {
				mergedKept++
			}
		}
	}

	var toRender []PlanRecord
	cacheHits := 0
	for _, rec := range targetRecords {
		cacheKey := ""
		if endpointReachable {
			cacheKey = computeCacheKey(rec, engineIDNemo, serverInfo.Version, cfg.speaker, resolvedVoiceID, qcProfileID)
		}
		planKey := computePlanKey(rec)
		forceThis := cfg.force || forceIDSet[rec.ItemID] || retrySet[rec.ItemID]

		if !forceThis {
			if entry, ok := cache.Items[rec.ItemID]; ok && entry.File == rec.TargetFile {
				keyMatches := entry.PlanKey == planKey
				if endpointReachable {
					keyMatches = entry.CacheKey == cacheKey
				}
				if keyMatches && cachedFileMatches(cfg.audioDir, entry) {
					cacheHits++
					vID := resolvedVoiceID
					if !endpointReachable && entry.VoiceID != "" {
						vID = entry.VoiceID
					}
					manifestItems[rec.ItemID] = manifestItemFromEntry(rec, entry, vID, itemAttributionIDs(rec, cfg.attributionID, attrCatalog))
					continue
				}
			}
		}
		toRender = append(toRender, rec)
	}

	if cfg.dryRun {
		newClips := 0
		for _, rec := range toRender {
			if _, exists := manifestItems[rec.ItemID]; !exists {
				newClips++
			}
		}
		rep := RenderReport{
			SchemaVersion:      schemaVersion,
			CreatedAt:          time.Now().UTC().Format(time.RFC3339),
			PackID:             cfg.packID,
			PackVersion:        cfg.packVersion,
			Endpoint:           cfg.endpoint,
			Speaker:            cfg.speaker,
			VoiceID:            resolvedVoiceID,
			EngineVersion:      serverInfo.Version,
			DryRun:             true,
			Planned:            len(planRecords),
			Targeted:           len(targetRecords),
			CacheHits:          cacheHits,
			Rendered:           len(toRender),
			MergedKept:         mergedKept,
			PrunedItems:        prunedItems,
			TotalManifestClips: len(manifestItems) + newClips,
			ElapsedMS:          time.Since(started).Milliseconds(),
		}
		fmt.Fprintf(stdout, "Render dry-run: targeted=%d cache_hits=%d to_render=%d merged_kept=%d pruned=%d voice=%s\n",
			rep.Targeted, rep.CacheHits, rep.Rendered, rep.MergedKept, rep.PrunedItems, rep.VoiceID)
		if strings.TrimSpace(cfg.reportPath) != "" {
			if err := writeJSONReport(cfg.reportPath, rep); err != nil {
				return err
			}
		}
		return nil
	}

	runTmpDir, err := os.MkdirTemp("", "gen-open-audio-wav-")
	if err != nil {
		return fmt.Errorf("create temp wav dir: %w", err)
	}
	defer os.RemoveAll(runTmpDir)

	type synthJob struct {
		rec PlanRecord
	}
	type qcJob struct {
		rec        PlanRecord
		rawWAVPath string
	}
	type renderOutcome struct {
		rec     PlanRecord
		metrics qcMetrics
		err     error
	}

	ttsJobs := make(chan synthJob)
	qcJobs := make(chan qcJob, cfg.qcWorkers*2)
	results := make(chan renderOutcome, cfg.qcWorkers*2)

	var wavSeq atomic.Int64
	var ttsWG sync.WaitGroup
	for range cfg.ttsWorkers {
		ttsWG.Go(func() {
			for job := range ttsJobs {
				if ctx.Err() != nil {
					results <- renderOutcome{rec: job.rec, err: ctx.Err()}
					continue
				}
				wavBytes, err := client.synthesizeWithRetry(ctx, job.rec, cfg.retries)
				if err != nil {
					results <- renderOutcome{rec: job.rec, err: err}
					continue
				}
				wavPath := filepath.Join(runTmpDir, fmt.Sprintf("clip-%d.wav", wavSeq.Add(1)))
				if err := os.WriteFile(wavPath, wavBytes, 0o600); err != nil {
					results <- renderOutcome{rec: job.rec, err: fmt.Errorf("write temp wav: %w", err)}
					continue
				}
				qcJobs <- qcJob{rec: job.rec, rawWAVPath: wavPath}
			}
		})
	}

	var qcWG sync.WaitGroup
	for range cfg.qcWorkers {
		qcWG.Go(func() {
			for job := range qcJobs {
				rel, ok := cleanRelPath(job.rec.TargetFile)
				if !ok {
					_ = os.Remove(job.rawWAVPath)
					results <- renderOutcome{rec: job.rec, err: fmt.Errorf("invalid target_file %q", job.rec.TargetFile)}
					continue
				}
				dstMP3 := filepath.Join(cfg.audioDir, filepath.FromSlash(rel))
				metrics, err := normalizeAndQC(ctx, job.rawWAVPath, dstMP3)
				_ = os.Remove(job.rawWAVPath)
				results <- renderOutcome{rec: job.rec, metrics: metrics, err: err}
			}
		})
	}

	go func() {
		defer close(ttsJobs)
		for _, rec := range toRender {
			select {
			case <-ctx.Done():
				return
			case ttsJobs <- synthJob{rec: rec}:
			}
		}
	}()

	go func() {
		ttsWG.Wait()
		close(qcJobs)
		qcWG.Wait()
		close(results)
	}()

	rendered := 0
	sinceCheckpoint := 0
	var failed []FailedItem
	for out := range results {
		if out.err != nil {
			failed = append(failed, FailedItem{
				ItemID:     out.rec.ItemID,
				TargetFile: out.rec.TargetFile,
				Error:      out.err.Error(),
			})
			fmt.Fprintf(stderr, "render failed [%s]: %v\n", out.rec.ItemID, out.err)
			continue
		}

		nowStr := time.Now().UTC().Format(time.RFC3339)
		entry := BuildCacheEntry{
			CacheKey:     computeCacheKey(out.rec, engineIDNemo, serverInfo.Version, cfg.speaker, resolvedVoiceID, qcProfileID),
			PlanKey:      computePlanKey(out.rec),
			File:         out.rec.TargetFile,
			SHA256:       out.metrics.SHA256,
			Rev:          out.metrics.Rev,
			Bytes:        out.metrics.Bytes,
			DurationMS:   out.metrics.DurationMS,
			LUFS:         out.metrics.LUFS,
			TruePeakDBTP: out.metrics.TruePeakDBTP,
			VoiceID:      resolvedVoiceID,
			EngineVer:    serverInfo.Version,
			UpdatedAt:    nowStr,
		}
		cache.Items[out.rec.ItemID] = entry
		manifestItems[out.rec.ItemID] = manifestItemFromEntry(out.rec, entry, resolvedVoiceID, itemAttributionIDs(out.rec, cfg.attributionID, attrCatalog))
		rendered++
		sinceCheckpoint++

		if sinceCheckpoint >= cfg.checkpointEvery {
			if err := saveCheckpoint(cachePath, cache, cfg, manifestItems, attrCatalog); err != nil {
				return err
			}
			sinceCheckpoint = 0
		}
	}

	slices.SortFunc(failed, func(a, b FailedItem) int {
		return cmp.Compare(a.ItemID, b.ItemID)
	})

	prunedFiles := 0
	if cfg.prune {
		failedFiles := make(map[string]bool, len(failed))
		for _, f := range failed {
			failedFiles[f.TargetFile] = true
		}
		prunedFiles, err = pruneOrphanedAudioFiles(cfg.audioDir, manifestItems, failedFiles)
		if err != nil {
			return err
		}
	}

	if err := saveBuildCache(cachePath, cache); err != nil {
		return err
	}

	var totalBytes int64
	if len(manifestItems) > 0 {
		manifest, sumBytes, err := writeAudioManifestBundle(cfg, manifestItems, attrCatalog)
		if err != nil {
			return err
		}
		totalBytes = sumBytes
		_ = manifest
	}

	if len(failed) > 0 {
		doc := FailedItemsFile{
			SchemaVersion: schemaVersion,
			UpdatedAt:     time.Now().UTC().Format(time.RFC3339),
			Items:         failed,
		}
		data, err := marshalJSONIndent(doc)
		if err != nil {
			return err
		}
		if err := atomicWriteFile(failedPath, data, 0o644); err != nil {
			return err
		}
	} else {
		if err := os.Remove(failedPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", failedPath, err)
		}
	}

	rep := buildRenderReport(cfg, serverInfo, resolvedVoiceID, planRecords, targetRecords, cacheHits, rendered, failed, mergedKept, prunedItems, prunedFiles, manifestItems, totalBytes, started)
	if strings.TrimSpace(cfg.reportPath) != "" {
		if err := writeJSONReport(cfg.reportPath, rep); err != nil {
			return err
		}
	}

	fmt.Fprintf(stdout, "Render summary: targeted=%d cache_hits=%d rendered=%d failed=%d total_manifest_clips=%d total_bytes=%d\n",
		rep.Targeted, rep.CacheHits, rep.Rendered, rep.Failed, rep.TotalManifestClips, rep.TotalBytes)

	if len(failed) > 0 {
		return fmt.Errorf("%d item(s) failed; recorded in %s (re-run with --retry-failed)", len(failed), failedPath)
	}
	return nil
}

func cachedFileMatches(audioDir string, entry BuildCacheEntry) bool {
	if entry.File == "" || entry.SHA256 == "" || entry.Bytes < minMP3Bytes {
		return false
	}
	rel, ok := cleanRelPath(entry.File)
	if !ok {
		return false
	}
	p := filepath.Join(audioDir, filepath.FromSlash(rel))
	info, err := os.Stat(p)
	if err != nil || info.IsDir() || info.Size() != entry.Bytes {
		return false
	}
	sum, size, err := sha256File(p)
	return err == nil && size == entry.Bytes && sum == entry.SHA256
}

func manifestItemFromEntry(rec PlanRecord, entry BuildCacheEntry, voiceID string, attrIDs []string) domain.AudioManifestItem {
	var pv string
	if rec.PitchVariant != nil {
		pv = *rec.PitchVariant
	}
	review := rec.ReviewStatus
	if review == "" {
		review = "auto_qc"
	}
	return domain.AudioManifestItem{
		Kind:           rec.Kind,
		Text:           rec.DisplayText,
		Reading:        rec.Reading,
		Pitch:          slices.Clone(rec.Pitch),
		PitchVariant:   pv,
		File:           entry.File,
		Rev:            entry.Rev,
		SHA256:         entry.SHA256,
		Bytes:          entry.Bytes,
		DurationMS:     entry.DurationMS,
		LUFS:           entry.LUFS,
		TruePeakDBTP:   entry.TruePeakDBTP,
		TextSHA256:     rec.TextSHA256,
		AttributionIDs: attrIDs,
		VoiceID:        voiceID,
		ReviewStatus:   review,
	}
}

func computeCacheKey(rec PlanRecord, engineID, engineVersion string, speaker int, voiceID, qcProfile string) string {
	payload := struct {
		ItemID        string           `json:"item_id"`
		TTSText       string           `json:"tts_text"`
		KanaInput     string           `json:"kana_input"`
		Pitch         []int            `json:"pitch"`
		Accent        *int             `json:"accent"`
		Adjustments   []MoraAdjustment `json:"adjustments"`
		EngineID      string           `json:"engine_id"`
		EngineVersion string           `json:"engine_version"`
		Speaker       int              `json:"speaker"`
		VoiceID       string           `json:"voice_id"`
		QCProfile     string           `json:"qc_profile"`
	}{
		ItemID:        rec.ItemID,
		TTSText:       rec.TTSText,
		KanaInput:     rec.KanaInput,
		Pitch:         rec.Pitch,
		Accent:        rec.Accent,
		Adjustments:   rec.Adjustments,
		EngineID:      engineID,
		EngineVersion: engineVersion,
		Speaker:       speaker,
		VoiceID:       voiceID,
		QCProfile:     qcProfile,
	}
	b, _ := json.Marshal(payload)
	return domain.SHA256Hex(string(b))
}

func buildAttributionCatalog(primaryID, attrFile string, existing *domain.AudioManifest) (map[string]domain.AudioAttribution, error) {
	catalog := map[string]domain.AudioAttribution{
		"voicevox_nemo": {
			ID:                   "voicevox_nemo",
			Component:            "voice_model",
			Name:                 "VOICEVOX Nemo",
			License:              "VOICEVOX Nemo Terms of Use",
			LicenseURL:           "https://voicevox.hiroshiba.jp/nemo/term/",
			SourceURL:            "https://voicevox.hiroshiba.jp/nemo/",
			CreditText:           "VOICEVOX Nemo (self-generated audio; ML training prohibited; non-open-source terms)",
			Redistributable:      false,
			CommercialOK:         true,
			AIDisclosureRequired: true,
			MLTrainingProhibited: true,
		},
		"user_course": {
			ID:                   "user_course",
			Component:            "text_corpus",
			Name:                 "User-Supplied Course Material",
			License:              "Private / Non-Redistributable",
			LicenseURL:           "https://github.com/omegaatt36/nihon-go-fsrs",
			SourceURL:            "https://github.com/omegaatt36/nihon-go-fsrs",
			CreditText:           "User-supplied course material for private local use only; do not redistribute.",
			Redistributable:      false,
			CommercialOK:         false,
			AIDisclosureRequired: false,
			MLTrainingProhibited: true,
		},
		"tatoeba_cc_by": {
			ID:                   "tatoeba_cc_by",
			Component:            "text_corpus",
			Name:                 "Tatoeba Sentences (filtered CC BY 2.0 FR / CC BY 4.0)",
			License:              "CC-BY-2.0-FR",
			LicenseURL:           "https://creativecommons.org/licenses/by/2.0/fr/",
			SourceURL:            "https://tatoeba.org/en/downloads",
			CreditText:           "Example sentences from Tatoeba contributors under CC BY 2.0 FR / CC BY 4.0.",
			Redistributable:      true,
			CommercialOK:         true,
			AIDisclosureRequired: false,
			MLTrainingProhibited: false,
		},
		"jmdict_cc_by_sa": {
			ID:                   "jmdict_cc_by_sa",
			Component:            "text_corpus",
			Name:                 "EDRDG JMdict",
			License:              "CC-BY-SA-4.0",
			LicenseURL:           "https://creativecommons.org/licenses/by-sa/4.0/",
			SourceURL:            "https://www.edrdg.org/jmdict/j_jmdict.html",
			CreditText:           "Vocabulary entries derived from Electronic Dictionary Research and Development Group JMdict (CC BY-SA 4.0).",
			Redistributable:      true,
			CommercialOK:         true,
			AIDisclosureRequired: false,
			MLTrainingProhibited: false,
		},
	}

	if existing != nil {
		for _, a := range existing.Attributions {
			if a.ID != "" {
				catalog[a.ID] = a
			}
		}
	}

	if strings.TrimSpace(attrFile) != "" {
		raw, err := os.ReadFile(attrFile)
		if err != nil {
			return nil, fmt.Errorf("read --attribution-file %s: %w", attrFile, err)
		}
		trimmed := bytes.TrimSpace(raw)
		var list []domain.AudioAttribution
		if bytes.HasPrefix(trimmed, []byte("[")) {
			if err := json.Unmarshal(trimmed, &list); err != nil {
				return nil, fmt.Errorf("parse --attribution-file %s: %w", attrFile, err)
			}
		} else {
			var single domain.AudioAttribution
			if err := json.Unmarshal(trimmed, &single); err != nil {
				return nil, fmt.Errorf("parse --attribution-file %s: %w", attrFile, err)
			}
			list = []domain.AudioAttribution{single}
		}
		for _, a := range list {
			if err := validateAttribution(a); err != nil {
				return nil, fmt.Errorf("--attribution-file %s: %w", attrFile, err)
			}
			catalog[a.ID] = a
		}
	}

	if _, ok := catalog[primaryID]; !ok {
		return nil, fmt.Errorf("attribution id %q not found; supply --attribution-file", primaryID)
	}
	return catalog, nil
}

func validateAttribution(a domain.AudioAttribution) error {
	if !reAttrID.MatchString(a.ID) {
		return fmt.Errorf("invalid attribution id %q", a.ID)
	}
	switch a.Component {
	case "tts_engine", "voice_model", "human_recording", "text_corpus", "accent_lexicon":
	default:
		return fmt.Errorf("attribution %q has invalid component %q", a.ID, a.Component)
	}
	if strings.TrimSpace(a.Name) == "" || strings.TrimSpace(a.License) == "" || strings.TrimSpace(a.CreditText) == "" {
		return fmt.Errorf("attribution %q requires non-empty name, license, and credit_text", a.ID)
	}
	if !reHTTPS.MatchString(a.LicenseURL) || !reHTTPS.MatchString(a.SourceURL) {
		return fmt.Errorf("attribution %q requires https:// license_url and source_url", a.ID)
	}
	return nil
}

func itemAttributionIDs(rec PlanRecord, primaryID string, catalog map[string]domain.AudioAttribution) []string {
	ids := []string{primaryID}
	if rec.LicenseSource == "tatoeba_cc_by" || rec.LicenseSource == "jmdict_cc_by_sa" || rec.LicenseSource == "user_course" {
		if rec.LicenseSource != primaryID {
			if _, ok := catalog[rec.LicenseSource]; ok {
				ids = append(ids, rec.LicenseSource)
			}
		}
	}
	return ids
}

func saveCheckpoint(cachePath string, cache *BuildCache, cfg renderConfig, manifestItems map[string]domain.AudioManifestItem, attrCatalog map[string]domain.AudioAttribution) error {
	if err := saveBuildCache(cachePath, cache); err != nil {
		return err
	}
	if len(manifestItems) > 0 {
		if _, _, err := writeAudioManifestBundle(cfg, manifestItems, attrCatalog); err != nil {
			return err
		}
	}
	return nil
}

func saveBuildCache(path string, cache *BuildCache) error {
	data, err := marshalJSONIndent(cache)
	if err != nil {
		return fmt.Errorf("marshal build cache: %w", err)
	}
	return atomicWriteFile(path, data, 0o644)
}

func writeAudioManifestBundle(cfg renderConfig, items map[string]domain.AudioManifestItem, attrCatalog map[string]domain.AudioAttribution) (domain.AudioManifest, int64, error) {
	usedAttrs := map[string]bool{cfg.attributionID: true}
	var totalBytes int64
	type fileSum struct {
		file   string
		sha256 string
	}
	byFile := make(map[string]string, len(items))
	for _, it := range items {
		totalBytes += it.Bytes
		for _, aid := range it.AttributionIDs {
			usedAttrs[aid] = true
		}
		if _, exists := byFile[it.File]; !exists {
			byFile[it.File] = it.SHA256
		}
	}

	var attrs []domain.AudioAttribution
	if primary, ok := attrCatalog[cfg.attributionID]; ok {
		attrs = append(attrs, primary)
	}
	otherIDs := make([]string, 0, len(usedAttrs))
	for aid := range usedAttrs {
		if aid != cfg.attributionID {
			otherIDs = append(otherIDs, aid)
		}
	}
	slices.Sort(otherIDs)
	for _, aid := range otherIDs {
		if a, ok := attrCatalog[aid]; ok {
			attrs = append(attrs, a)
		}
	}

	manifest := domain.AudioManifest{
		SchemaVersion: schemaVersion,
		PackID:        cfg.packID,
		PackVersion:   cfg.packVersion,
		CreatedAt:     time.Now().UTC().Format(time.RFC3339),
		Compat:        compatVersion,
		Profile:       defaultAudioProfile(),
		Attributions:  attrs,
		Items:         items,
		Checksums: domain.AudioChecksums{
			Algorithm:  "sha256",
			File:       "SHA256SUMS",
			TotalClips: len(items),
			TotalBytes: totalBytes,
		},
	}

	manifestBytes, err := marshalJSONIndent(manifest)
	if err != nil {
		return domain.AudioManifest{}, 0, fmt.Errorf("marshal audio-manifest.json: %w", err)
	}
	if err := atomicWriteFile(filepath.Join(cfg.audioDir, "audio-manifest.json"), manifestBytes, 0o644); err != nil {
		return domain.AudioManifest{}, 0, err
	}

	files := make([]fileSum, 0, len(byFile))
	for f, sum := range byFile {
		files = append(files, fileSum{file: f, sha256: sum})
	}
	slices.SortFunc(files, func(a, b fileSum) int {
		return cmp.Compare(a.file, b.file)
	})
	var sumsBuf bytes.Buffer
	for _, fs := range files {
		fmt.Fprintf(&sumsBuf, "%s  %s\n", fs.sha256, fs.file)
	}
	if err := atomicWriteFile(filepath.Join(cfg.audioDir, "SHA256SUMS"), sumsBuf.Bytes(), 0o644); err != nil {
		return domain.AudioManifest{}, 0, err
	}

	attrMD := renderAttributionMarkdown(manifest)
	if err := atomicWriteFile(filepath.Join(cfg.audioDir, "ATTRIBUTION.audio.md"), []byte(attrMD), 0o644); err != nil {
		return domain.AudioManifest{}, 0, err
	}

	return manifest, totalBytes, nil
}

func renderAttributionMarkdown(m domain.AudioManifest) string {
	var b strings.Builder
	b.WriteString("# Audio Pack Attribution\n\n")
	fmt.Fprintf(&b, "- Pack: `%s` (`v%s`)\n", m.PackID, m.PackVersion)
	fmt.Fprintf(&b, "- Clips: **%d** (`%d` bytes)\n", m.Checksums.TotalClips, m.Checksums.TotalBytes)
	fmt.Fprintf(&b, "- Format: `MP3 (%s)`, `%d Hz`, Mono, `%d kbps`, target `%.1f LUFS`, max true peak `<= %.1f dBTP`\n",
		m.Profile.Codec, m.Profile.SampleRateHz, m.Profile.BitrateKbps, m.Profile.TargetLUFS, m.Profile.TruePeakMaxDBTP)
	allRedistributable := true
	for _, a := range m.Attributions {
		if !a.Redistributable {
			allRedistributable = false
			break
		}
	}
	if allRedistributable {
		b.WriteString("- Distribution: Redistributable per source licenses\n")
	} else {
		b.WriteString("- Distribution: **Private / Do not redistribute**\n")
	}
	b.WriteString("\n## Sources & Licenses\n\n")
	for _, a := range m.Attributions {
		fmt.Fprintf(&b, "### %s (`%s`)\n", a.Name, a.ID)
		fmt.Fprintf(&b, "- **Component**: `%s`\n", a.Component)
		fmt.Fprintf(&b, "- **License**: [%s](%s)\n", a.License, a.LicenseURL)
		fmt.Fprintf(&b, "- **Source**: %s\n", a.SourceURL)
		fmt.Fprintf(&b, "- **Credit**: %s\n", a.CreditText)
		if !a.Redistributable {
			b.WriteString("- **Redistribution**: Private / do not redistribute.\n")
		}
		if a.MLTrainingProhibited {
			b.WriteString("- **Restriction**: ML/AI model training is strictly prohibited.\n")
		}
		b.WriteByte('\n')
	}
	b.WriteString("## Verification\n\nRun `sha256sum -c SHA256SUMS` or `gen-open-audio verify --audio-dir=...` to verify integrity.\n")
	return b.String()
}

func pruneOrphanedAudioFiles(audioDir string, manifestItems map[string]domain.AudioManifestItem, skipFiles map[string]bool) (int, error) {
	referenced := make(map[string]bool, len(manifestItems))
	for _, it := range manifestItems {
		referenced[filepath.ToSlash(it.File)] = true
	}
	managedDirs := []string{"kana", "words", "examples", "reading", "counters", "grammar"}
	removed := 0
	for _, sub := range managedDirs {
		dirPath := filepath.Join(audioDir, sub)
		if _, err := os.Stat(dirPath); errors.Is(err, os.ErrNotExist) {
			continue
		}
		err := filepath.WalkDir(dirPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if d.IsDir() || !strings.EqualFold(filepath.Ext(p), ".mp3") {
				return nil
			}
			rel, err := filepath.Rel(audioDir, p)
			if err != nil {
				return err
			}
			slashRel := filepath.ToSlash(rel)
			if referenced[slashRel] || skipFiles[slashRel] {
				return nil
			}
			if err := os.Remove(p); err != nil {
				return fmt.Errorf("prune %s: %w", p, err)
			}
			removed++
			return nil
		})
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

func loadFailedItems(path string) (FailedItemsFile, bool, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return FailedItemsFile{}, false, nil
		}
		return FailedItemsFile{}, false, fmt.Errorf("read %s: %w", path, err)
	}
	var doc FailedItemsFile
	if err := json.Unmarshal(raw, &doc); err != nil {
		return FailedItemsFile{}, true, fmt.Errorf("parse %s: %w", path, err)
	}
	return doc, true, nil
}

func buildRenderReport(
	cfg renderConfig,
	serverInfo nemoServerInfo,
	voiceID string,
	planRecords, targetRecords []PlanRecord,
	cacheHits, rendered int,
	failed []FailedItem,
	mergedKept, prunedItems, prunedFiles int,
	manifestItems map[string]domain.AudioManifestItem,
	totalBytes int64,
	started time.Time,
) RenderReport {
	var durTotal int64
	var lufsMin, lufsMax, tpMax *float64
	for _, it := range manifestItems {
		durTotal += int64(it.DurationMS)
		lufs := it.LUFS
		tp := it.TruePeakDBTP
		if lufsMin == nil || lufs < *lufsMin {
			v := lufs
			lufsMin = &v
		}
		if lufsMax == nil || lufs > *lufsMax {
			v := lufs
			lufsMax = &v
		}
		if tpMax == nil || tp > *tpMax {
			v := tp
			tpMax = &v
		}
	}
	return RenderReport{
		SchemaVersion:      schemaVersion,
		CreatedAt:          time.Now().UTC().Format(time.RFC3339),
		PackID:             cfg.packID,
		PackVersion:        cfg.packVersion,
		Endpoint:           cfg.endpoint,
		Speaker:            cfg.speaker,
		VoiceID:            voiceID,
		EngineVersion:      serverInfo.Version,
		Planned:            len(planRecords),
		Targeted:           len(targetRecords),
		CacheHits:          cacheHits,
		Rendered:           rendered,
		Failed:             len(failed),
		MergedKept:         mergedKept,
		PrunedItems:        prunedItems,
		PrunedFiles:        prunedFiles,
		TotalManifestClips: len(manifestItems),
		TotalBytes:         totalBytes,
		DurationMSTotal:    durTotal,
		LUFSMin:            lufsMin,
		LUFSMax:            lufsMax,
		TruePeakMaxDBTP:    tpMax,
		ElapsedMS:          time.Since(started).Milliseconds(),
		FailedItems:        failed,
	}
}

func writeJSONReport(path string, v any) error {
	data, err := marshalJSONIndent(v)
	if err != nil {
		return fmt.Errorf("marshal report: %w", err)
	}
	return atomicWriteFile(path, data, 0o644)
}
