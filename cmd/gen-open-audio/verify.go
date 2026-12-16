package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/omegaatt36/nihon-go-fsrs/internal/domain"
)

var reHex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

type verifyConfig struct {
	audioDir   string
	checkQC    bool
	workers    int
	dataDir    string
	coursesDir string
	courseFile string
	reportPath string
}

func runVerifyCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	var cfg verifyConfig
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&cfg.audioDir, "audio-dir", "", "audio pack directory to verify (required)")
	fs.BoolVar(&cfg.checkQC, "check-qc", true, "verify MP3 format, sample rate, channels, duration, LUFS, and true peak via ffprobe/ffmpeg")
	fs.IntVar(&cfg.workers, "workers", 4, "parallel worker count for checksum and QC verification")
	fs.StringVar(&cfg.dataDir, "data-dir", "", "optional data pack directory for coverage summary")
	fs.StringVar(&cfg.coursesDir, "courses-dir", "", "optional courses directory for coverage summary")
	fs.StringVar(&cfg.courseFile, "course-file", "", "optional comma-separated course files for coverage summary")
	fs.StringVar(&cfg.reportPath, "report", "", "optional JSON verify report output path")

	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected positional arguments: %v", fs.Args())
	}

	rep, err := executeVerify(ctx, cfg)
	if err != nil {
		return err
	}
	printVerifySummary(stdout, rep)
	if strings.TrimSpace(cfg.reportPath) != "" {
		if err := writeJSONReport(cfg.reportPath, rep); err != nil {
			return err
		}
	}
	if !rep.Valid {
		return fmt.Errorf("verification failed with %d error(s)", len(rep.Errors))
	}
	return nil
}

func executeVerify(ctx context.Context, cfg verifyConfig) (VerifyReport, error) {
	if strings.TrimSpace(cfg.audioDir) == "" {
		return VerifyReport{}, fmt.Errorf("--audio-dir is required")
	}
	if cfg.workers < 1 {
		return VerifyReport{}, fmt.Errorf("--workers must be >= 1")
	}
	info, err := os.Stat(cfg.audioDir)
	if err != nil {
		return VerifyReport{}, fmt.Errorf("stat --audio-dir %s: %w", cfg.audioDir, err)
	}
	if !info.IsDir() {
		return VerifyReport{}, fmt.Errorf("--audio-dir %s is not a directory", cfg.audioDir)
	}

	rep := VerifyReport{
		SchemaVersion: schemaVersion,
		AudioDir:      cfg.audioDir,
		CheckQC:       cfg.checkQC,
		ByKind:        make(map[string]int),
	}

	manifestPath := filepath.Join(cfg.audioDir, "audio-manifest.json")
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("read audio-manifest.json: %v", err))
		return rep, nil
	}
	manifest, err := domain.ParseAudioManifest(raw)
	if err != nil {
		rep.Errors = append(rep.Errors, fmt.Sprintf("parse audio-manifest.json: %v", err))
		return rep, nil
	}

	rep.Errors = append(rep.Errors, validateManifestStructure(manifest)...)

	attrSet := make(map[string]bool, len(manifest.Attributions))
	for _, a := range manifest.Attributions {
		attrSet[a.ID] = true
	}

	sumsMap := make(map[string]string)
	sumsOK := false
	if cleanSums, ok := cleanRelPath(manifest.Checksums.File); !ok {
		rep.Errors = append(rep.Errors, fmt.Sprintf("invalid checksums.file %q", manifest.Checksums.File))
	} else {
		sumsPath := filepath.Join(cfg.audioDir, filepath.FromSlash(cleanSums))
		parsedSums, sumErrs := parseSHA256SUMS(sumsPath)
		rep.Errors = append(rep.Errors, sumErrs...)
		if len(sumErrs) == 0 && len(parsedSums) == 0 && len(manifest.Items) > 0 {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s contains no checksum entries", manifest.Checksums.File))
		}
		sumsOK = len(sumErrs) == 0
		sumsMap = parsedSums
	}

	type itemCheckResult struct {
		errs   []string
		lufs   *float64
		tp     *float64
		bytes  int64
		kind   string
		rel    string
		sha256 string
	}

	ids := make([]string, 0, len(manifest.Items))
	for id := range manifest.Items {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	jobs := make(chan string)
	results := make(chan itemCheckResult, len(ids))
	var wg sync.WaitGroup
	for range cfg.workers {
		wg.Go(func() {
			for id := range jobs {
				it := manifest.Items[id]
				res := itemCheckResult{
					kind:   it.Kind,
					bytes:  it.Bytes,
					sha256: it.SHA256,
				}
				res.errs = append(res.errs, validateManifestItemMeta(id, it, attrSet)...)

				rel, ok := cleanRelPath(it.File)
				if !ok {
					res.errs = append(res.errs, fmt.Sprintf("%s: invalid relative file path %q", id, it.File))
					results <- res
					continue
				}
				res.rel = rel

				fullPath := filepath.Join(cfg.audioDir, filepath.FromSlash(rel))
				st, err := os.Stat(fullPath)
				if err != nil {
					res.errs = append(res.errs, fmt.Sprintf("%s: missing clip %s: %v", id, rel, err))
					results <- res
					continue
				}
				if st.IsDir() {
					res.errs = append(res.errs, fmt.Sprintf("%s: %s is a directory", id, rel))
					results <- res
					continue
				}
				if st.Size() != it.Bytes {
					res.errs = append(res.errs, fmt.Sprintf("%s: byte size mismatch for %s (disk=%d manifest=%d)", id, rel, st.Size(), it.Bytes))
				}

				diskSHA, _, err := sha256File(fullPath)
				if err != nil {
					res.errs = append(res.errs, fmt.Sprintf("%s: sha256 %s: %v", id, rel, err))
					results <- res
					continue
				}
				if diskSHA != it.SHA256 {
					res.errs = append(res.errs, fmt.Sprintf("%s: sha256 mismatch for %s (disk=%s manifest=%s)", id, rel, diskSHA, it.SHA256))
				}
				if len(diskSHA) >= 8 && it.Rev != diskSHA[:8] {
					res.errs = append(res.errs, fmt.Sprintf("%s: rev mismatch (manifest rev=%q, want %q)", id, it.Rev, diskSHA[:8]))
				}

				if sumsOK {
					sumSHA, exists := sumsMap[rel]
					if !exists {
						res.errs = append(res.errs, fmt.Sprintf("%s: %s missing from %s", id, rel, manifest.Checksums.File))
					} else if sumSHA != diskSHA {
						res.errs = append(res.errs, fmt.Sprintf("%s: %s sha256 mismatch in %s", id, rel, manifest.Checksums.File))
					}
				}

				if cfg.checkQC {
					qc, err := checkMP3QC(ctx, fullPath)
					if err != nil {
						res.errs = append(res.errs, fmt.Sprintf("%s (%s): %v", id, rel, err))
					} else {
						lufs := qc.LUFS
						tp := qc.TruePeakDBTP
						res.lufs = &lufs
						res.tp = &tp
					}
				}
				results <- res
			}
		})
	}

	go func() {
		defer close(jobs)
		for _, id := range ids {
			select {
			case <-ctx.Done():
				return
			case jobs <- id:
			}
		}
	}()

	go func() {
		wg.Wait()
		close(results)
	}()

	var sumBytes int64
	manifestFiles := make(map[string]bool, len(manifest.Items))
	for res := range results {
		rep.ByKind[res.kind]++
		sumBytes += res.bytes
		if res.rel != "" {
			manifestFiles[res.rel] = true
		}
		rep.Errors = append(rep.Errors, res.errs...)
		if res.lufs != nil {
			if rep.LUFSMin == nil || *res.lufs < *rep.LUFSMin {
				v := *res.lufs
				rep.LUFSMin = &v
			}
			if rep.LUFSMax == nil || *res.lufs > *rep.LUFSMax {
				v := *res.lufs
				rep.LUFSMax = &v
			}
		}
		if res.tp != nil {
			if rep.TruePeakMax == nil || *res.tp > *rep.TruePeakMax {
				v := *res.tp
				rep.TruePeakMax = &v
			}
		}
	}

	rep.TotalClips = len(manifest.Items)
	rep.TotalBytes = sumBytes
	if manifest.Checksums.TotalClips != len(manifest.Items) {
		rep.Errors = append(rep.Errors, fmt.Sprintf("checksums.total_clips=%d does not match items count %d", manifest.Checksums.TotalClips, len(manifest.Items)))
	}
	if manifest.Checksums.TotalBytes != sumBytes {
		rep.Errors = append(rep.Errors, fmt.Sprintf("checksums.total_bytes=%d does not match sum of item bytes %d", manifest.Checksums.TotalBytes, sumBytes))
	}

	// Verify every entry listed in SHA256SUMS exists on disk with matching hash.
	sumPaths := make([]string, 0, len(sumsMap))
	for rel := range sumsMap {
		sumPaths = append(sumPaths, rel)
	}
	slices.Sort(sumPaths)
	for _, rel := range sumPaths {
		wantSHA := sumsMap[rel]
		if manifestFiles[rel] {
			continue
		}
		if strings.HasSuffix(rel, ".mp3") {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s lists %s which is not in audio-manifest.json", manifest.Checksums.File, rel))
		}
		fullPath := filepath.Join(cfg.audioDir, filepath.FromSlash(rel))
		diskSHA, _, err := sha256File(fullPath)
		if err != nil {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: %s: %v", manifest.Checksums.File, rel, err))
			continue
		}
		if diskSHA != wantSHA {
			rep.Errors = append(rep.Errors, fmt.Sprintf("%s: sha256 mismatch for %s", manifest.Checksums.File, rel))
		}
	}

	if strings.TrimSpace(cfg.dataDir) != "" || strings.TrimSpace(cfg.coursesDir) != "" || strings.TrimSpace(cfg.courseFile) != "" {
		records, _, err := buildPlan(ctx, planConfig{
			dataDir:    cfg.dataDir,
			coursesDir: cfg.coursesDir,
			courseFile: cfg.courseFile,
			levels:     "all",
			kinds:      "all",
		})
		if err != nil {
			return VerifyReport{}, fmt.Errorf("coverage plan: %w", err)
		}
		cov := make(map[string]CoverageKindSummary)
		for _, rec := range records {
			cs := cov[rec.Kind]
			cs.Planned++
			if it, ok := manifest.Items[rec.ItemID]; ok && (it.TextSHA256 == "" || it.TextSHA256 == rec.TextSHA256) {
				cs.Covered++
			}
			cov[rec.Kind] = cs
		}
		rep.Coverage = cov
	}

	slices.Sort(rep.Errors)
	rep.Valid = len(rep.Errors) == 0
	return rep, nil
}

func validateManifestStructure(m *domain.AudioManifest) []string {
	var errs []string
	if m.SchemaVersion != schemaVersion {
		errs = append(errs, fmt.Sprintf("schema_version = %q, want %q", m.SchemaVersion, schemaVersion))
	}
	if !rePackID.MatchString(m.PackID) {
		errs = append(errs, fmt.Sprintf("invalid pack_id %q", m.PackID))
	}
	if !rePackVersion.MatchString(m.PackVersion) {
		errs = append(errs, fmt.Sprintf("invalid pack_version %q", m.PackVersion))
	}
	if _, err := time.Parse(time.RFC3339, m.CreatedAt); err != nil {
		if _, err2 := time.Parse(time.RFC3339Nano, m.CreatedAt); err2 != nil {
			errs = append(errs, fmt.Sprintf("invalid created_at %q", m.CreatedAt))
		}
	}
	if strings.TrimSpace(m.Compat) == "" {
		errs = append(errs, "nihon_go_fsrs_compat must not be empty")
	}
	if m.Profile.Format != "mp3" || m.Profile.Codec != "libmp3lame" || m.Profile.SampleRateHz != audioSampleRate || m.Profile.Channels != audioChannels || m.Profile.BitrateKbps <= 0 {
		errs = append(errs, fmt.Sprintf("unexpected audio profile %+v", m.Profile))
	}
	if len(m.Attributions) == 0 {
		errs = append(errs, "attributions must contain at least one entry")
	}
	for _, a := range m.Attributions {
		if err := validateAttribution(a); err != nil {
			errs = append(errs, err.Error())
		}
	}
	if len(m.Items) == 0 {
		errs = append(errs, "items must contain at least one entry")
	}
	if m.Checksums.Algorithm != "sha256" {
		errs = append(errs, fmt.Sprintf("checksums.algorithm = %q, want sha256", m.Checksums.Algorithm))
	}
	if strings.TrimSpace(m.Checksums.File) == "" {
		errs = append(errs, "checksums.file must not be empty")
	}
	return errs
}

func validateManifestItemMeta(id string, it domain.AudioManifestItem, attrSet map[string]bool) []string {
	var errs []string
	switch it.Kind {
	case "kana", "word", "example", "reading", "counter", "grammar":
	default:
		errs = append(errs, fmt.Sprintf("%s: invalid kind %q", id, it.Kind))
	}
	if strings.TrimSpace(it.Text) == "" || strings.TrimSpace(it.Reading) == "" {
		errs = append(errs, fmt.Sprintf("%s: text and reading must be non-empty", id))
	}
	if !reHex64.MatchString(it.SHA256) {
		errs = append(errs, fmt.Sprintf("%s: invalid sha256 %q", id, it.SHA256))
	} else if it.Rev != it.SHA256[:8] {
		errs = append(errs, fmt.Sprintf("%s: rev %q != sha256[:8] %q", id, it.Rev, it.SHA256[:8]))
	}
	if !reHex64.MatchString(it.TextSHA256) {
		errs = append(errs, fmt.Sprintf("%s: invalid text_sha256 %q", id, it.TextSHA256))
	}
	if it.Bytes < minMP3Bytes {
		errs = append(errs, fmt.Sprintf("%s: bytes %d < %d", id, it.Bytes, minMP3Bytes))
	}
	if it.DurationMS < minDurationMS {
		errs = append(errs, fmt.Sprintf("%s: duration_ms %d < %d", id, it.DurationMS, minDurationMS))
	}
	if strings.TrimSpace(it.VoiceID) == "" {
		errs = append(errs, fmt.Sprintf("%s: voice_id must be non-empty", id))
	}
	if !validReviewStatus(it.ReviewStatus) || it.ReviewStatus == "" {
		errs = append(errs, fmt.Sprintf("%s: invalid review_status %q", id, it.ReviewStatus))
	}
	if len(it.AttributionIDs) == 0 {
		errs = append(errs, fmt.Sprintf("%s: attribution_ids must not be empty", id))
	}
	for _, aid := range it.AttributionIDs {
		if !attrSet[aid] {
			errs = append(errs, fmt.Sprintf("%s: unknown attribution_id %q", id, aid))
		}
	}
	return errs
}

func parseSHA256SUMS(path string) (map[string]string, []string) {
	f, err := os.Open(path)
	if err != nil {
		return nil, []string{fmt.Sprintf("open %s: %v", filepath.Base(path), err)}
	}
	defer f.Close()

	sums := make(map[string]string)
	var errs []string
	scanner := bufio.NewScanner(f)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimRight(scanner.Text(), "\r\n")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if len(line) < 67 {
			errs = append(errs, fmt.Sprintf("%s line %d: malformed entry", filepath.Base(path), lineNo))
			continue
		}
		hash := line[:64]
		sep := line[64:66]
		rawPath := line[66:]
		if !reHex64.MatchString(hash) || (sep != "  " && sep != " *") {
			errs = append(errs, fmt.Sprintf("%s line %d: malformed hash/separator", filepath.Base(path), lineNo))
			continue
		}
		rel, ok := cleanRelPath(rawPath)
		if !ok {
			errs = append(errs, fmt.Sprintf("%s line %d: invalid path %q", filepath.Base(path), lineNo, rawPath))
			continue
		}
		if _, dup := sums[rel]; dup {
			errs = append(errs, fmt.Sprintf("%s line %d: duplicate path %q", filepath.Base(path), lineNo, rel))
			continue
		}
		sums[rel] = hash
	}
	if err := scanner.Err(); err != nil {
		errs = append(errs, fmt.Sprintf("read %s: %v", filepath.Base(path), err))
	}
	return sums, errs
}

func cleanRelPath(p string) (string, bool) {
	p = strings.TrimSpace(p)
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

func printVerifySummary(w io.Writer, rep VerifyReport) {
	status := "PASS"
	if !rep.Valid {
		status = "FAIL"
	}
	fmt.Fprintf(w, "Verify %s: clips=%d bytes=%d check_qc=%t errors=%d\n",
		status, rep.TotalClips, rep.TotalBytes, rep.CheckQC, len(rep.Errors))
	if rep.LUFSMin != nil && rep.LUFSMax != nil && rep.TruePeakMax != nil {
		fmt.Fprintf(w, "  qc_range: lufs=[%.2f, %.2f] true_peak_max=%.2f dBTP\n",
			*rep.LUFSMin, *rep.LUFSMax, *rep.TruePeakMax)
	}
	if len(rep.Coverage) > 0 {
		kinds := make([]string, 0, len(rep.Coverage))
		for k := range rep.Coverage {
			kinds = append(kinds, k)
		}
		slices.Sort(kinds)
		var parts []string
		for _, k := range kinds {
			c := rep.Coverage[k]
			parts = append(parts, fmt.Sprintf("%s=%d/%d", k, c.Covered, c.Planned))
		}
		fmt.Fprintf(w, "  coverage: %s\n", strings.Join(parts, " "))
	}
	for _, e := range rep.Errors {
		fmt.Fprintf(w, "  error: %s\n", e)
	}
}
